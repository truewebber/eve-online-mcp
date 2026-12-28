package eve

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

type CharacterSkillsIn struct {
	Search         string `json:"search,omitempty"          jsonschema:"Case-insensitive substring of the skill name, e.g. 'Gunnery' or 'Caldari'. Strongly recommended — a full skill list is hundreds of rows."`
	TrainedOnly    *bool  `json:"trained_only,omitempty"    jsonschema:"Hide skills that are injected but sitting at level 0. Default true."`
	Limit          int    `json:"limit,omitempty"           jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
	ResponseFormat string `json:"response_format,omitempty" jsonschema:"'concise' (default) returns only the high-signal fields and costs far fewer tokens. Use 'detailed' when you need secondary fields and raw ids."`
}

type CharacterStandingsIn struct {
	Limit int `json:"limit,omitempty" jsonschema:"Maximum rows to return. Keep it small — every row costs context. Results say truncated when more exist."`
}

func eveCharacterSkills(ctx context.Context, a *actor, in CharacterSkillsIn) (any, error) {
	if err := rejectUnknownFormat(in.ResponseFormat); err != nil {
		return nil, err
	}
	token, err := a.scopedCharacter(ctx, "esi-skills.read_skills.v1", esiSkills)
	if err != nil {
		return nil, wrap("eveCharacterSkills", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), esiSkills), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveCharacterSkills", err)
	}
	payload := j.Map(result.Data)
	skills := j.Maps(payload[esiSkills])
	names, err := a.Resolver.Names(ctx, skillIDsOf(skills), nil)
	if err != nil {
		return nil, wrap("eveCharacterSkills", err)
	}
	out := characterSkillsAnswer(in, skills, names)
	out[fCharacter], out[fDataAge] = token.CharacterName, result.StaleNote()
	out["total_sp"], out["unallocated_sp"] = payload["total_sp"], payload["unallocated_sp"]
	applySkillSubscription(out, payload)

	return out, nil
}

func skillIDsOf(entries []map[string]any) []int {
	ids := make([]int, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, j.Int(entry["skill_id"]))
	}

	return ids
}

func characterSkillsAnswer(in CharacterSkillsIn, skills []map[string]any, names map[int]string) map[string]any {
	view := filterCharacterSkills(skills, names, in.Search, boolDef(in.TrainedOnly, true))
	sort.Slice(view.rows, func(i, k int) bool { return j.Str(view.rows[i][fSkill]) < j.Str(view.rows[k][fSkill]) })
	paged := applyLimit(view.rows, limitOr(in.Limit, limitMedium), "Narrow with `search`, or raise `limit`.")
	at5 := 0
	for _, s := range skills {
		if j.Int(s[esiTrainedLevel]) == skillLevelV {
			at5++
		}
	}
	out := merge(map[string]any{
		"skills_known": len(skills), "at_level_5": at5, "matching": len(view.rows),
		esiSkills: project(paged.Rows, []string{fSkill, "level"}, concise(in.ResponseFormat)),
	}, paged.fields)
	if view.capped > 0 {
		out["alpha_clone_warning"] = fmt.Sprintf("%d skills have active_level below trained level — this account looks like it is on an Alpha clone, so trained levels are capped.", view.capped)
	}

	return out
}

type characterSkillsView struct {
	rows   []map[string]any
	capped int
}

func filterCharacterSkills(skills []map[string]any, names map[int]string, search string, trainedOnly bool) characterSkillsView {
	needle := strings.ToLower(strings.TrimSpace(search))
	var rows []map[string]any
	capped := 0
	for _, skill := range skills {
		name := names[j.Int(skill["skill_id"])]
		if name == "" {
			name = fmt.Sprintf("#%d", j.Int(skill["skill_id"]))
		}
		levels := skillLevelsOf(skill)
		level := levels.trained
		if levels.active < level {
			capped++
		}
		if !keepCharacterSkill(name, level, needle, trainedOnly) {
			continue
		}
		rows = append(rows, map[string]any{
			fSkill: name, "level": roman(level),
			"skillpoints": skill["skillpoints_in_skill"], "active_level": roman(levels.active),
		})
	}

	return characterSkillsView{rows: rows, capped: capped}
}

func keepCharacterSkill(name string, level int, needle string, trainedOnly bool) bool {
	if trainedOnly && level == 0 {
		return false
	}
	if needle != "" && !strings.Contains(strings.ToLower(name), needle) {
		return false
	}

	return true
}

func eveCharacterSkillQueue(ctx context.Context, a *actor, _ NoArgs) (any, error) {
	token, err := a.scopedCharacter(ctx, "esi-skills.read_skillqueue.v1", "the skill queue")
	if err != nil {
		return nil, wrap("eveCharacterSkillQueue", err)
	}
	cid := token.CharacterID
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "skillqueue"), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveCharacterSkillQueue", err)
	}
	entries := j.Maps(result.Data)
	out := map[string]any{
		fCharacter: token.CharacterName, fDataAge: result.StaleNote(),
	}
	attachSkillSubscription(ctx, a, cid, a.HasScope(token, "esi-skills.read_skills.v1"), out)
	if len(entries) == 0 {
		out[fQueue] = []any{}
		out["warning"] = "The skill queue is empty. This character is accruing no skill points at all until something is queued."

		return out, nil
	}
	names, err := a.Resolver.Names(ctx, skillIDsOf(entries), nil)
	if err != nil {
		return nil, wrap("eveCharacterSkillQueue", err)
	}

	return merge(out, skillQueueAnswer(entries, names, time.Now().UTC())), nil
}

func skillQueueAnswer(entries []map[string]any, names map[int]string, now time.Time) map[string]any {
	sort.Slice(entries, func(i, k int) bool { return j.Int(entries[i]["queue_position"]) < j.Int(entries[k]["queue_position"]) })
	rows := formatSkillQueue(entries, names, now)
	emptyIn := vUnknown
	if last := parseTime(j.Str(rows[len(rows)-1]["finish_date"])); last != nil {
		emptyIn = humanDelta(last.Sub(now))
	}

	return map[string]any{
		"queued_skills":  len(rows),
		"training_now":   strings.TrimSpace(j.Str(rows[0][fSkill]) + " " + j.Str(rows[0]["to_level"])),
		"queue_empty_in": emptyIn,
		"queue_ends":     rows[len(rows)-1]["finish_date"],
		fQueue:           rows,
	}
}

type skillLevels struct {
	trained int
	active  int
}

func skillLevelsOf(skill map[string]any) skillLevels {
	trained := j.Int(skill[esiTrainedLevel])
	if skill[esiActiveLevel] == nil {
		return skillLevels{trained: trained, active: trained}
	}

	return skillLevels{trained: trained, active: j.Int(skill[esiActiveLevel])}
}

type subscription struct {
	kind   string
	capped int
}

func skillSubscription(skills []map[string]any) (subscription, bool) {
	if len(skills) == 0 {
		return subscription{}, false
	}
	capped := 0
	for _, skill := range skills {
		if levels := skillLevelsOf(skill); levels.active < levels.trained {
			capped++
		}
	}
	if capped > 0 {
		return subscription{kind: vAlpha, capped: capped}, true
	}

	return subscription{kind: vOmega, capped: 0}, true
}

func applySkillSubscription(out map[string]any, data any) {
	if sub, ok := skillSubscription(j.Maps(j.Map(data)[esiSkills])); ok {
		out[fSubscription] = sub.kind
	}
}

func attachSkillSubscription(ctx context.Context, a *actor, cid int, granted bool, out map[string]any) {
	if !granted {
		return
	}
	result, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), esiSkills), &cid, nil, nil)
	if err != nil {
		return
	}
	applySkillSubscription(out, result.Data)
}

func formatSkillQueue(entries []map[string]any, names map[int]string, now time.Time) []map[string]any {
	rows := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		finish := parseTime(j.Str(e["finish_date"]))
		finishes := "paused"
		if finish != nil {
			finishes = humanDelta(finish.Sub(now))
		}
		name := names[j.Int(e["skill_id"])]
		if name == "" {
			name = fmt.Sprintf("#%d", j.Int(e["skill_id"]))
		}
		rows = append(rows, map[string]any{
			"position": e["queue_position"], fSkill: name,
			"to_level": roman(j.Int(e["finished_level"])), "finishes_in": finishes,
			"finish_date": e["finish_date"],
		})
	}

	return rows
}

func eveCharacterClones(ctx context.Context, a *actor, _ NoArgs) (any, error) {
	token, err := a.scopedCharacter(ctx, "esi-clones.read_clones.v1", "clones")
	if err != nil {
		return nil, wrap("eveCharacterClones", err)
	}
	if err := a.RequireScope(token, "esi-clones.read_implants.v1", "the active clone's implants"); err != nil {
		return nil, wrap("eveCharacterClones", err)
	}
	cid := token.CharacterID
	clonesRes, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "clones"), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveCharacterClones", err)
	}
	implantsRes, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "implants"), &cid, nil, nil)
	if err != nil {
		return nil, wrap("eveCharacterClones", err)
	}
	clones := j.Map(clonesRes.Data)
	implants := j.Slice(implantsRes.Data)
	jump := j.Maps(clones["jump_clones"])
	home := j.Map(clones["home_location"])
	names, err := a.Resolver.Names(ctx, collectCloneIDs(implants, jump, home), &cid)
	if err != nil {
		return nil, wrap("eveCharacterClones", err)
	}

	return map[string]any{
		fCharacter:        token.CharacterName,
		"home_station":    names[j.Int(home["location_id"])],
		"last_clone_jump": clones["last_clone_jump_date"],
		"active_implants": formatActiveImplants(implants, names), "jump_clones": formatJumpClones(jump, names),
		fDataAge: staleNote(clonesRes.AgeSeconds, implantsRes.AgeSeconds),
	}, nil
}

func collectCloneIDs(implants []any, jump []map[string]any, home map[string]any) []int {
	idSet := map[int]struct{}{}
	for _, v := range implants {
		idSet[j.Int(v)] = struct{}{}
	}
	for _, clone := range jump {
		for _, v := range j.Slice(clone["implants"]) {
			idSet[j.Int(v)] = struct{}{}
		}
		idSet[j.Int(clone["location_id"])] = struct{}{}
	}
	if j.Int(home["location_id"]) != 0 {
		idSet[j.Int(home["location_id"])] = struct{}{}
	}

	return setToList(idSet)
}

func formatActiveImplants(implants []any, names map[int]string) []string {
	active := make([]string, 0, len(implants))
	for _, v := range implants {
		active = append(active, names[j.Int(v)])
	}

	return active
}

func formatJumpClones(jump []map[string]any, names map[int]string) []map[string]any {
	jumps := make([]map[string]any, 0, len(jump))
	for _, clone := range jump {
		listed := j.Slice(clone["implants"])
		imps := make([]string, 0, len(listed))
		for _, v := range listed {
			imps = append(imps, names[j.Int(v)])
		}
		name := j.Str(clone[fName])
		if name == "" {
			name = fmt.Sprintf("Clone %v", clone["jump_clone_id"])
		}
		loc := names[j.Int(clone["location_id"])]
		if loc == "" {
			loc = vUnknown
		}
		jumps = append(jumps, map[string]any{fName: name, fLocation: loc, "implants": imps})
	}

	return jumps
}

func eveCharacterStandings(ctx context.Context, a *actor, in CharacterStandingsIn) (any, error) {
	token, err := a.scopedCharacter(ctx, "esi-characters.read_standings.v1", "standings")
	if err != nil {
		return nil, wrap("eveCharacterStandings", err)
	}
	cid := token.CharacterID
	standingsRes, standingsErr := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "standings"), &cid, nil, nil)
	lpScope := "esi-characters.read_loyalty.v1"
	lpGranted := a.HasScope(token, lpScope)
	lpRes, lpErr := fetchCharacterLP(ctx, a, cid, lpGranted)
	lpData := j.Maps(lpRes.Data)
	var standings []map[string]any
	if standingsErr == nil {
		standings = j.Maps(standingsRes.Data)
	}
	names, err := a.Resolver.Names(ctx, standingsNameIDs(standings, lpData), nil)
	if err != nil {
		return nil, wrap("eveCharacterStandings", err)
	}
	rows := formatCharacterStandings(standings, names)
	paged := applyLimit(rows, limitOr(in.Limit, limitMedium), "")
	out := merge(map[string]any{
		fCharacter: token.CharacterName, "loyalty_points": formatLoyaltyPoints(lpData, names), "standings": paged.Rows,
	}, paged.fields)
	fetched := standingsFetch{
		standings: standingsRes, standingsErr: standingsErr,
		lp: lpRes, lpErr: lpErr, lpGranted: lpGranted,
	}
	applyStandingsNotes(standingsNotes{out: out, fetched: fetched, character: token.CharacterName, lpScope: lpScope})
	if age := standingsAge(fetched); age != "" {
		out[fDataAge] = age
	}

	return out, nil
}

type standingsFetch struct {
	standings    esi.Result
	standingsErr error
	lp           esi.Result
	lpErr        error
	lpGranted    bool
}

func standingsAge(in standingsFetch) string {
	var ages []float64
	if in.standingsErr == nil {
		ages = append(ages, in.standings.AgeSeconds)
	}
	if in.lpGranted && in.lpErr == nil {
		ages = append(ages, in.lp.AgeSeconds)
	}
	if len(ages) == 0 {
		return ""
	}

	return staleNote(ages...)
}

func fetchCharacterLP(ctx context.Context, a *actor, cid int, granted bool) (esi.Result, error) {
	if !granted {
		return esi.Result{}, nil
	}
	lpRes, err := a.ESI.Get(ctx, esiPath("characters", esiID(cid), "loyalty", "points"), &cid, nil, nil)
	if err != nil {
		return esi.Result{}, wrap("fetchCharacterLP", err)
	}

	return lpRes, nil
}

func standingsNameIDs(standings, lpData []map[string]any) []int {
	idSet := map[int]struct{}{}
	for _, s := range standings {
		idSet[j.Int(s["from_id"])] = struct{}{}
	}
	for _, l := range lpData {
		idSet[j.Int(l["corporation_id"])] = struct{}{}
	}

	return setToList(idSet)
}

func formatCharacterStandings(standings []map[string]any, names map[int]string) []map[string]any {
	rows := make([]map[string]any, 0, len(standings))
	for _, s := range standings {
		rows = append(rows, map[string]any{
			"entity": names[j.Int(s["from_id"])], fType: s["from_type"],
			fStanding: mathRound(j.Float(s[fStanding]), decimalPlaces),
		})
	}
	sort.Slice(rows, func(i, k int) bool { return j.Float(rows[i][fStanding]) > j.Float(rows[k][fStanding]) })

	return rows
}

func formatLoyaltyPoints(lpData []map[string]any, names map[int]string) []map[string]any {
	sort.Slice(lpData, func(i, k int) bool {
		return j.Float(lpData[i]["loyalty_points"]) > j.Float(lpData[k]["loyalty_points"])
	})
	lpRows := make([]map[string]any, 0, len(lpData))
	for _, l := range lpData {
		lpRows = append(lpRows, map[string]any{fCorporation: names[j.Int(l["corporation_id"])], "lp": l["loyalty_points"]})
	}

	return lpRows
}

type standingsNotes struct {
	out       map[string]any
	fetched   standingsFetch
	character string
	lpScope   string
}

func applyStandingsNotes(in standingsNotes) {
	if in.fetched.standingsErr != nil {
		in.out["standings_note"] = fmt.Sprintf("Standings could not be read: %v. The list above is empty because the call failed, not because there are none.", in.fetched.standingsErr)
	}
	if in.fetched.lpErr != nil {
		in.out["loyalty_points_note"] = fmt.Sprintf("Loyalty points could not be read: %v.", in.fetched.lpErr)
	} else if !in.fetched.lpGranted {
		in.out["loyalty_points_note"] = fmt.Sprintf("%s was not authorized with '%s', so loyalty point balances are not available. Re-run the login for this character to include them.", in.character, in.lpScope)
	}
}
