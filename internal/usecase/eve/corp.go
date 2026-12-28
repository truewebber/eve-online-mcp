package eve

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

func hangarDivision(flag string) (int, bool) {
	const prefix = "CorpSAG"
	if !strings.HasPrefix(flag, prefix) || len(flag) != len(prefix)+1 {
		return 0, false
	}
	n := int(flag[len(prefix)] - '0')
	if n < 1 || n > corpHangarCount {
		return 0, false
	}

	return n, true
}

func corpRole(key string) []string {
	switch key {
	case fAssets, fBlueprints, fKillmails, "divisions":
		return []string{roleDirector}
	case fWallets:
		return []string{roleAccountant, "Junior_Accountant"}
	case fJobs:
		return []string{"Factory_Manager"}
	case fOrders:
		return []string{roleAccountant, "Trader"}
	case fStructures, "mining_extractions":
		return []string{roleStationManager}
	case "mining_ledger":
		return []string{roleAccountant}
	default:
		return nil
	}
}

func esiRole(name string) bool {
	_, ok := map[string]struct{}{
		roleDirector: {}, roleAccountant: {}, "Junior_Accountant": {},
		"Factory_Manager": {}, roleStationManager: {}, "Trader": {},
	}[name]

	return ok
}

type CorpAssetsListIn struct {
	Location       string  `json:"location,omitempty"        jsonschema:"Case-insensitive substring of a station or structure name. A trade hub's short name such as 'Jita 4-4' means exactly that station."`
	MinValue       float64 `json:"min_value,omitempty"       jsonschema:"Hide locations holding less than this many ISK."`
	Limit          int     `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	Offset         int     `json:"offset,omitempty"          jsonschema:"Skip this many rows of the result before returning any. The result carries the total, so this is how you continue a long list."`
	Items          int     `json:"items,omitempty"           jsonschema:"Maximum items per location in detailed mode."`
	ResponseFormat string  `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpAssetsFindIn struct {
	Name           string `json:"name"                      jsonschema:"Case-insensitive substring of the item type name."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	Offset         int    `json:"offset,omitempty"          jsonschema:"Skip this many rows of the result before returning any. The result carries the total, so this is how you continue a long list."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpBlueprintsIn struct {
	Page           int    `json:"page,omitempty"            jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpWalletIn struct {
	Kind           string `json:"kind,omitempty"            jsonschema:"balances (default), journal, transactions, or both."`
	Division       int    `json:"division,omitempty"        jsonschema:"Corporation wallet division, 1 through 7. Division 1 is the master wallet. Named divisions (if this character is a Director) come back from eve_corp_overview."`
	RefType        string `json:"ref_type,omitempty"        jsonschema:"Journal only: keep just one reason code."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	Offset         int    `json:"offset,omitempty"          jsonschema:"Skip this many rows of the result before returning any. The result carries the total, so this is how you continue a long list."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpIndustryJobsIn struct {
	IncludeCompleted *bool  `json:"include_completed,omitempty" jsonschema:"Also return jobs that already delivered."`
	Page             int    `json:"page,omitempty"              jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit            int    `json:"limit,omitempty"             jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat   string `json:"response_format,omitempty"   jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpMiningIn struct {
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	Offset         int    `json:"offset,omitempty"          jsonschema:"Skip this many rows of the result before returning any. The result carries the total, so this is how you continue a long list."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpOrdersIn struct {
	Page           int    `json:"page,omitempty"            jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpContractsIn struct {
	OutstandingOnly *bool  `json:"outstanding_only,omitempty" jsonschema:"Only contracts still awaiting action. Default true."`
	Page            int    `json:"page,omitempty"             jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit           int    `json:"limit,omitempty"            jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat  string `json:"response_format,omitempty"  jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpKillmailsIn struct {
	Page           int    `json:"page,omitempty"            jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpStructuresIn struct {
	Page           int    `json:"page,omitempty"            jsonschema:"Which page of results to fetch, starting at 1. The result says which page it is and how many exist. Only reach for page 2 if the user asked for more than page 1 showed."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CorpMembersIn struct {
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

func eveCorpOverview(ctx context.Context, a *actor, _ NoArgs) (any, error) {
	corp, err := a.ResolveCorporation(ctx)
	if err != nil {
		return nil, wrap("eveCorpOverview", err)
	}
	out, err := corpOverviewIdentity(ctx, a, corp)
	if err != nil {
		return nil, err
	}
	if corp.IsNPC() {
		out[fNote] = "NPC corporations have no hangars, wallets or jobs on ESI. The other eve_corp_* tools will refuse this character."
		out["available_tools"] = []string{}

		return keepEmpty(out, fRoles, "available_tools"), nil
	}
	divs := corpDivisions(ctx, a, corp)
	corpOverviewAttachDivisions(out, divs)
	corpOverviewAttachWallets(ctx, a, corp, divs, out)
	out["available_tools"] = availableCorpTools(corp)

	return keepEmpty(out, fRoles, "available_tools"), nil
}

func corpOverviewIdentity(ctx context.Context, a *actor, corp *corporation) (map[string]any, error) {
	public := corp.Public
	ids := idsFrom(public["alliance_id"], public["ceo_id"])
	n, err := a.Resolver.Names(ctx, ids, &corp.Character.CharacterID)
	if err != nil {
		return nil, wrap("corpOverviewIdentity", err)
	}

	return merge(map[string]any{
		fCharacter: corp.Character.CharacterName, fCorporation: corp.CorporationName,
		"ticker": corp.Ticker, "corporation_id": corp.CorporationID,
		"corporation_kind": map[bool]string{true: "npc", false: "player"}[corp.IsNPC()],
		"member_count":     public["member_count"], "ceo": n[j.Int(public["ceo_id"])],
		fAlliance: n[j.Int(public["alliance_id"])],
		"tax_pct": mathRound(j.Float(j.Map(public["tax_rates"])["isk"]), decimalPlaces),
	}, rolesForDisplay(corp)), nil
}

func corpOverviewAttachDivisions(out map[string]any, divs map[string]map[int]string) {
	if len(divs[fWallet]) == 0 && len(divs[fHangar]) == 0 {
		return
	}
	var wdiv, hdiv []map[string]any
	for i := 1; i <= 7; i++ {
		wdiv = append(wdiv, map[string]any{fDivision: i, fName: walletLabel(i, divs[fWallet])})
		hn := divs[fHangar][i]
		if hn == "" {
			hn = fmt.Sprintf("Hangar %d", i)
		}
		hdiv = append(hdiv, map[string]any{fDivision: i, fName: hn})
	}
	out["wallet_divisions"] = wdiv
	out["hangar_divisions"] = hdiv
}

func corpOverviewAttachWallets(ctx context.Context, a *actor, corp *corporation, divs map[string]map[int]string, out map[string]any) {
	if !corp.HasRole(corpRole(fWallets)...) {
		return
	}
	wallets, err := a.ESI.Get(ctx, esiPath("corporations", esiID(corp.CorporationID), "wallets"), &corp.Character.CharacterID, nil, nil)
	if err != nil {
		out["wallets_note"] = sectionNote(a, "corp wallets", err)

		return
	}
	bal := corpWalletRows(wallets.Data, divs[fWallet])
	out[fWallets] = bal.rows
	out["wallet_total"] = isk(bal.total)
	out["wallet_age"] = wallets.StaleNote()
	out[fDataAge] = wallets.StaleNote()
}

func openCorp(ctx context.Context, a *actor, roleKey, what string) (*corporation, error) {
	corp, err := a.ResolveCorporation(ctx)
	if err != nil {
		return nil, wrap("openCorp", err)
	}
	if err := a.RequirePlayerCorp(corp); err != nil {
		return nil, wrap("openCorp", err)
	}
	if roleKey != "" {
		err := a.RequireCorpRole(corp, corpRole(roleKey), what)
		if err != nil {
			return nil, wrap("openCorp", err)
		}
	}

	return corp, nil
}

func who(corp *corporation) map[string]any {
	var ticker any
	if corp.Ticker != "" {
		ticker = corp.Ticker
	}

	return map[string]any{fCharacter: corp.Character.CharacterName, fCorporation: corp.CorporationName, "ticker": ticker}
}

func rolesForDisplay(corp *corporation) map[string]any {
	if _, ok := corp.Roles[roleDirector]; ok {
		return map[string]any{
			fRoles:      []string{roleDirector},
			"role_note": "Director unlocks every eve_corp_* endpoint. Only roles granted everywhere count; HQ/base/other grants do not.",
		}
	}
	var esi []string
	for r := range corp.Roles {
		if esiRole(r) {
			esi = append(esi, r)
		}
	}
	sort.Strings(esi)
	out := map[string]any{
		fRoles:      esi,
		"role_note": "Only roles granted everywhere unlock ESI. HQ/base/other grants do not.",
	}
	if len(esi) == 0 {
		out["roles_note"] = fmt.Sprintf("No ESI-relevant roles granted everywhere (Director, Accountant, Factory_Manager, Station_Manager, Trader). Raw role count: %d.", len(corp.Roles))
	}
	addLoc := func(key string, src map[string]struct{}) {
		var extra []string
		for r := range src {
			if !esiRole(r) {
				continue
			}
			if _, everywhere := corp.Roles[r]; !everywhere {
				extra = append(extra, r)
			}
		}
		if len(extra) > 0 {
			sort.Strings(extra)
			out[key] = extra
		}
	}
	addLoc("roles_at_hq", corp.RolesAtHQ)
	addLoc("roles_at_base", corp.RolesAtBase)
	addLoc("roles_at_other", corp.RolesAtOther)

	return out
}

func availableCorpTools(corp *corporation) []string {
	catalog := []struct{ name, role string }{
		{"eve_corp_assets_list", fAssets},
		{"eve_corp_assets_find", fAssets},
		{"eve_corp_blueprints", fBlueprints},
		{"eve_corp_wallet", fWallets},
		{"eve_corp_industry_jobs", fJobs},
		{"eve_corp_orders", fOrders},
		{"eve_corp_contracts", ""},
		{"eve_corp_killmails", fKillmails},
		{"eve_corp_structures", fStructures},
		{"eve_corp_members", ""},
	}
	out := []string{"eve_corp_overview"}
	for _, c := range catalog {
		if c.role != "" && !corp.HasRole(corpRole(c.role)...) {
			continue
		}
		out = append(out, c.name)
	}
	if corp.HasRole(corpRole("mining_ledger")...) || corp.HasRole(corpRole("mining_extractions")...) {
		out = append(out, "eve_corp_mining")
	}

	return out
}

func corpDivisions(ctx context.Context, a *actor, corp *corporation) map[string]map[int]string {
	empty := map[string]map[int]string{fWallet: {}, fHangar: {}}
	if !corp.HasRole(corpRole("divisions")...) {
		return empty
	}
	result, err := a.ESI.Get(ctx, esiPath("corporations", esiID(corp.CorporationID), "divisions"), &corp.Character.CharacterID, nil, nil)
	if err != nil {
		a.Logger.Error("eve: corporation divisions", "err", err)

		return empty
	}
	out := map[string]map[int]string{fWallet: {}, fHangar: {}}
	data := j.Map(result.Data)
	for _, kind := range []string{fWallet, fHangar} {
		for _, row := range j.Maps(data[kind]) {
			if j.Int(row[fDivision]) == 0 {
				continue
			}
			if n := strings.TrimSpace(j.Str(row[fName])); n != "" {
				out[kind][j.Int(row[fDivision])] = n
			}
		}
	}

	return out
}

func hangarLabel(flag string, names map[int]string) any {
	if flag == "" {
		return nil
	}
	if n, ok := hangarDivision(flag); ok {
		if names[n] != "" {
			return names[n]
		}

		return fmt.Sprintf("Hangar %d", n)
	}
	if flag == "CorpDeliveries" {
		return "Corp Deliveries"
	}
	if flag == "Impounded" {
		return "Impounded"
	}

	return flag
}
