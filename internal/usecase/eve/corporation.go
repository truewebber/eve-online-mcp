package eve

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/j"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const playerCorpIDFloor = 98_000_000

var (
	errNPCCorp         = errors.New("eve: npc corporation")
	errMissingCorpRole = errors.New("eve: missing corp role")
	errNoCorporation   = errors.New("eve: no corporation_id")
)

type corporation struct {
	Character       session.Character
	CorporationID   int
	CorporationName string
	Ticker          string
	Public          map[string]any
	Roles           map[string]struct{}
	RolesAtHQ       map[string]struct{}
	RolesAtBase     map[string]struct{}
	RolesAtOther    map[string]struct{}
}

func (c corporation) IsNPC() bool { return c.CorporationID < playerCorpIDFloor }

func (c corporation) HasRole(needed ...string) bool {
	if _, ok := c.Roles["Director"]; ok {
		return true
	}
	for _, role := range needed {
		if _, ok := c.Roles[role]; ok {
			return true
		}
	}

	return false
}

func (a *actor) ResolveCorporation(ctx context.Context) (*corporation, error) {
	token, err := a.Character(ctx)
	if err != nil {
		return nil, wrap("ResolveCorporation", err)
	}
	sheet, err := a.ESI.Get(ctx, esi.Path("characters", esi.ID(token.CharacterID)), nil, nil, nil)
	if err != nil {
		return nil, wrap("ResolveCorporation", err)
	}
	info := j.Map(sheet.Data)
	corpID := j.Int(info["corporation_id"])
	if corpID == 0 {
		return nil, wrap("ResolveCorporation", fmt.Errorf("%w: %s", errNoCorporation, token.CharacterName))
	}
	publicRes, err := a.ESI.Get(ctx, esi.Path("corporations", esi.ID(corpID)), nil, nil, nil)
	if err != nil {
		return nil, wrap("ResolveCorporation", err)
	}
	public := j.Map(publicRes.Data)
	name := j.Str(public["name"])
	if name == "" {
		name = fmt.Sprintf("Corporation #%d", corpID)
	}
	corp := &corporation{
		Character: *token, CorporationID: corpID, CorporationName: name,
		Ticker: j.Str(public["ticker"]), Public: public,
		Roles: map[string]struct{}{}, RolesAtHQ: map[string]struct{}{},
		RolesAtBase: map[string]struct{}{}, RolesAtOther: map[string]struct{}{},
	}
	a.readCorpRoles(ctx, corp)

	return corp, nil
}

// readCorpRoles fills in the character's roles when the grant lets it read them; without them the corporation has none.
func (a *actor) readCorpRoles(ctx context.Context, corp *corporation) {
	if !a.HasScope(&corp.Character, "esi-characters.read_corporation_roles.v1") {
		return
	}
	cid := corp.Character.CharacterID
	granted, err := a.ESI.Get(ctx, esi.Path("characters", esi.ID(cid), "roles"), &cid, nil, nil)
	if err != nil {
		a.Logger.Error("eve: corporation roles", "character", corp.Character.CharacterName, "err", err)

		return
	}
	payload := j.Map(granted.Data)
	corp.Roles = stringSet(payload["roles"])
	corp.RolesAtHQ = stringSet(payload["roles_at_hq"])
	corp.RolesAtBase = stringSet(payload["roles_at_base"])
	corp.RolesAtOther = stringSet(payload["roles_at_other"])
}

func (a *actor) RequirePlayerCorp(corp *corporation) error {
	if !corp.IsNPC() {
		return nil
	}

	return wrap("RefuseNPCCorp", fmt.Errorf("%w: %s [%s] #%d", errNPCCorp, corp.CorporationName, corp.Ticker, corp.CorporationID))
}

func (a *actor) RequireCorpRole(corp *corporation, needed []string, what string) error {
	if len(needed) == 0 || corp.HasRole(needed...) {
		return nil
	}
	var have []string
	for r := range corp.Roles {
		have = append(have, r)
	}
	if len(have) == 0 {
		have = []string{"none"}
	}

	return wrap("RequireCorpRole", fmt.Errorf("%w: %s in %s for %s have %s", errMissingCorpRole, strings.Join(needed, " or "), corp.CorporationName, what, strings.Join(have, ", ")))
}

func stringSet(v any) map[string]struct{} {
	out := map[string]struct{}{}
	for _, item := range j.Slice(v) {
		if s, ok := item.(string); ok {
			out[s] = struct{}{}
		}
	}

	return out
}
