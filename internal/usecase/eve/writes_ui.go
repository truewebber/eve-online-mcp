package eve

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

type UISetWaypointIn struct {
	Destination         string `json:"destination"                     jsonschema:"Exact system, station or structure name. The five trade hub stations also answer to their short names: 'Jita 4-4', 'Amarr 8', 'Dodixie 9-20', 'Rens 6-8', 'Hek 8-12'."`
	ClearOtherWaypoints *bool  `json:"clear_other_waypoints,omitempty" jsonschema:"True replaces the whole existing route. Default true."`
	AddToBeginning      *bool  `json:"add_to_beginning,omitempty"      jsonschema:"Insert as the very next hop rather than the final stop."`
	ConfirmToken        string `json:"confirm_token,omitempty"         jsonschema:"Leave empty on the first call: the tool returns a preview of exactly what it would do plus a single-use token. Show that preview to the user, get an explicit yes, then call again with identical arguments and the token here."`
}

func waypointPreview(target map[string]any, clearOthers, add bool) map[string]any {
	pos := "final stop"
	if add {
		pos = "next hop"
	}
	preview := map[string]any{
		fAction:                 "Set an autopilot waypoint in the game client",
		"destination":           fmt.Sprintf("%v (%v)", target[fName], target[fKind]),
		"clears_existing_route": clearOthers, "position": pos,
	}
	if amb := j.Str(target["ambiguity"]); amb != "" {
		preview["ambiguous_name"] = amb + " — this routes to the first. Cancel and use eve_universe_search if the other one was meant."
	}

	return preview
}

func eveUISetWaypoint(ctx context.Context, a *actor, in UISetWaypointIn) (any, error) {
	token, err := a.Character(ctx)
	if err != nil {
		return nil, wrap("eveUISetWaypoint", err)
	}
	target, err := resolveDestination(ctx, a, in.Destination, token.CharacterID)
	if err != nil {
		return nil, err
	}
	clearOthers := boolDef(in.ClearOtherWaypoints, true)
	add := boolDef(in.AddToBeginning, false)
	args := map[string]any{
		"destination_id": target["id"], fCharacterID: token.CharacterID,
		"clear_other_waypoints": clearOthers, "add_to_beginning": add,
	}
	preview := waypointPreview(target, clearOthers, add)
	preview[fCharacter] = token.CharacterName
	blocked, err := a.Guard.Authorize(ctx, writeAuthz{
		Tool: write.ToolUISetWaypoint, Capability: write.CapWaypoint,
		Args: args, Preview: preview, Token: in.ConfirmToken, Scopes: token.Scopes,
	})
	if err != nil {
		return nil, wrap("eveUISetWaypoint", err)
	}
	if blocked.Required != nil {
		return blocked.Required, nil
	}
	_, err = a.ESI.Post(ctx, esi.Path("/ui/autopilot/waypoint"), &token.CharacterID, map[string]any{
		"destination_id": target["id"], "clear_other_waypoints": clearOthers, "add_to_beginning": add,
	}, nil)
	recordWrite(ctx, a, writeLog{tool: write.ToolUISetWaypoint, capability: write.CapWaypoint, args: args, err: err})
	if err != nil {
		return nil, wrap("eveUISetWaypoint", err)
	}

	return map[string]any{fStatus: vDone, "waypoint_set_to": target[fName], fNote: clientCaveat}, nil
}

type UIOpenWindowIn struct {
	Window       string `json:"window"                  jsonschema:"'market' opens market details for an item. 'info' opens Show Info. 'contract' opens one contract."`
	Target       string `json:"target"                  jsonschema:"For market, an exact item name. For info, an exact name of any entity; a trade hub's short name such as 'Jita 4-4' means the station. For contract, the numeric contract_id."`
	ConfirmToken string `json:"confirm_token,omitempty" jsonschema:"Leave empty on the first call: the tool returns a preview of exactly what it would do plus a single-use token. Show that preview to the user, get an explicit yes, then call again with identical arguments and the token here."`
}

func eveUIOpenWindow(ctx context.Context, a *actor, in UIOpenWindowIn) (any, error) {
	kind, err := requireEnum(fWindow, in.Window, windowMarket, windowInfo, windowContract)
	if err != nil {
		return nil, err
	}
	token, err := a.Character(ctx)
	if err != nil {
		return nil, wrap("eveUIOpenWindow", err)
	}
	plan, err := planOpenWindow(ctx, a, kind, in.Target, token.CharacterID)
	if err != nil {
		return nil, err
	}
	args := map[string]any{fWindow: kind, "params": plan.params, fCharacterID: token.CharacterID}
	preview := map[string]any{
		fAction:    fmt.Sprintf("Open the %s window in the game client", kind),
		fCharacter: token.CharacterName, "target": plan.label,
	}
	if plan.resolved != nil {
		if amb := j.Str(plan.resolved["ambiguity"]); amb != "" {
			preview["ambiguous_name"] = amb + " — this opens the first. Cancel and use eve_universe_search if the other one was meant."
		}
	}
	blocked, err := a.Guard.Authorize(ctx, writeAuthz{
		Tool: write.ToolUIOpenWindow, Capability: write.CapOpenWindow,
		Args: args, Preview: preview, Token: in.ConfirmToken, Scopes: token.Scopes,
	})
	if err != nil {
		return nil, wrap("eveUIOpenWindow", err)
	}
	if blocked.Required != nil {
		return blocked.Required, nil
	}
	_, err = a.ESI.Post(ctx, plan.path, &token.CharacterID, plan.params, nil)
	recordWrite(ctx, a, writeLog{tool: write.ToolUIOpenWindow, capability: write.CapOpenWindow, args: args, err: err})
	if err != nil {
		return nil, wrap("eveUIOpenWindow", err)
	}

	return map[string]any{fStatus: vDone, "opened": plan.label, fNote: clientCaveat}, nil
}

func resolveDestination(ctx context.Context, a *actor, name string, characterID int) (map[string]any, error) {
	named, err := namedHub(ctx, a, name)
	if err != nil {
		return nil, err
	}
	if named.found {
		return map[string]any{"id": named.station.Hub.StationID, fName: named.station.Name, fKind: kindStation}, nil
	}
	order := []string{fStations, fSystems}
	resolved, err := a.Resolver.ResolveNames(ctx, []string{name}, order, order)
	if err != nil {
		return nil, wrap("resolveDestination", err)
	}
	match := resolved[strings.ToLower(strings.TrimSpace(name))]
	if match.Chosen != nil {
		out := map[string]any{"id": match.Chosen.ID, fName: match.Chosen.Name, fKind: match.Chosen.Kind}
		if match.Ambiguous() {
			out["ambiguity"] = match.Describe()
		}

		return out, nil
	}
	search, err := a.ESI.Get(ctx, esiPath("characters", esiID(characterID), "search"), &characterID, map[string]any{
		fieldCategories: []string{fStructure}, "search": name, fStrict: false,
	}, nil)
	if err != nil {
		return nil, wrap("resolveDestination", err)
	}
	structures := j.Slice(j.Map(search.Data)[fStructure])
	if len(structures) > 0 {
		sid := j.Int(structures[0])
		sname, err := a.Resolver.Name(ctx, sid, &characterID)
		if err != nil {
			return nil, wrap("resolveDestination", err)
		}

		return map[string]any{"id": sid, fName: sname, fKind: fStructure}, nil
	}

	return nil, UnresolvedError{Names: []string{name}}
}

func resolveEntity(ctx context.Context, a *actor, name string, characterID int, kind string) (map[string]any, error) {
	if _, err := strconv.Atoi(strings.TrimSpace(name)); err == nil {
		return entityByID(ctx, a, j.Int(name), characterID)
	}
	var prefer, only []string
	if kind == windowMarket {
		prefer = []string{catInventoryTypes}
		only = prefer
	} else {
		prefer = []string{fCharacters, fCorporations, fAlliances, catInventoryTypes, fSystems, fStations}
	}
	resolved, err := a.Resolver.ResolveNames(ctx, []string{name}, prefer, only)
	if err != nil {
		return nil, wrap("resolveEntity", err)
	}
	match := resolved[strings.ToLower(strings.TrimSpace(name))]
	if kind == windowInfo {
		hub, err := hubEntity(ctx, a, name, match)
		if err != nil || hub != nil {
			return hub, err
		}
	}
	if match.Chosen != nil {
		out := map[string]any{"id": match.Chosen.ID, fName: match.Chosen.Name, fKind: match.Chosen.Kind}
		if match.Ambiguous() {
			out["ambiguity"] = match.Describe()
		}

		return out, nil
	}

	return nil, UnresolvedError{Names: []string{name}}
}

func entityByID(ctx context.Context, a *actor, id, characterID int) (map[string]any, error) {
	n, err := a.Resolver.Name(ctx, id, &characterID)
	if err != nil {
		return nil, wrap("entityByID", err)
	}

	return map[string]any{"id": id, fName: n, fKind: "id"}, nil
}

// hubEntity is the station of the trade hub the name means, or nil when the name is no hub's.
func hubEntity(ctx context.Context, a *actor, name string, match esi.NameResolution) (map[string]any, error) {
	named, err := namedHub(ctx, a, name)
	if err != nil || !named.found {
		return nil, err
	}
	hub := named.station
	out := map[string]any{"id": hub.Hub.StationID, fName: hub.Name, fKind: kindStation}
	if also := hubNameAlsoMeans(name, hub, match); also != "" {
		out["ambiguity"] = also
	}

	return out, nil
}

type windowPlan struct {
	path     esi.Route
	params   map[string]any
	label    string
	resolved map[string]any
}

func planOpenWindow(ctx context.Context, a *actor, kind, target string, characterID int) (windowPlan, error) {
	switch kind {
	case windowContract:
		return planContractWindow(target)
	case windowMarket:
		return planNamedWindow(ctx, a, namedWindowIn{kind: kind, target: target, characterID: characterID, path: esi.Path("/ui/openwindow/marketdetails"), idKey: fTypeID})
	case windowInfo:
		return planNamedWindow(ctx, a, namedWindowIn{kind: kind, target: target, characterID: characterID, path: esi.Path("/ui/openwindow/information"), idKey: "target_id"})
	default:
		return windowPlan{}, ValidationError{Field: fWindow, Invariant: enumInvariant(windowMarket, windowInfo, windowContract)}
	}
}

func planContractWindow(target string) (windowPlan, error) {
	id, ok := parseContractID(target)
	if !ok {
		return windowPlan{}, ValidationError{Field: "target", Invariant: "must be the numeric contract_id from eve_market_contracts"}
	}

	return windowPlan{
		path:   esi.Path("/ui/openwindow/contract"),
		params: map[string]any{"contract_id": id},
		label:  "contract #" + strings.TrimSpace(target),
	}, nil
}

type namedWindowIn struct {
	kind, target, idKey string
	path                esi.Route
	characterID         int
}

func planNamedWindow(ctx context.Context, a *actor, in namedWindowIn) (windowPlan, error) {
	resolved, err := resolveEntity(ctx, a, in.target, in.characterID, in.kind)
	if err != nil {
		return windowPlan{}, err
	}
	label := j.Str(resolved[fName])
	if k := j.Str(resolved[fKind]); k != "" && k != "id" {
		label = fmt.Sprintf("%s (%s)", label, k)
	}

	return windowPlan{
		path: in.path, params: map[string]any{in.idKey: resolved["id"]},
		label: label, resolved: resolved,
	}, nil
}

func parseContractID(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}

	return n, true
}
