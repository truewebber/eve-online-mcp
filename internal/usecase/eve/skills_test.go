package eve

import (
	"encoding/json"
	"fmt"
	"testing"
	"testing/synctest"
)

// The pilot flies Minmatar frigates: Spaceship Command is at V, Minmatar Frigate and Gunnery at IV,
// and Industry is injected and never trained. 256,000 + 90,510 + 45,255 skill points.
func pilotSkills(gunneryActive int) json.RawMessage {
	return fmt.Appendf(nil, `{
		"skills": [
			{"skill_id": 3327, "active_skill_level": 5, "skillpoints_in_skill": 256000, "trained_skill_level": 5},
			{"skill_id": 3380, "active_skill_level": 0, "skillpoints_in_skill": 0, "trained_skill_level": 0},
			{"skill_id": 3329, "active_skill_level": 4, "skillpoints_in_skill": 90510, "trained_skill_level": 4},
			{"skill_id": 3300, "active_skill_level": %d, "skillpoints_in_skill": 45255, "trained_skill_level": 4}
		],
		"total_sp": 391765,
		"unallocated_sp": 50000
	}`, gunneryActive)
}

func TestSkillsListTheTrainedOnesByNameWithTheSkillPointTotals(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets(esiSkills): pilotSkills(4)}}).signIn(t)
	got, err := tools.CharacterSkills(ctx, CharacterSkillsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "total_sp": 391765, "unallocated_sp": 50000,
		"skills_known": 4, "at_level_5": 1, "matching": 3, "subscription": "omega",
		"skills": [
			{"skill": "Gunnery", "level": "IV"},
			{"skill": "Minmatar Frigate", "level": "IV"},
			{"skill": "Spaceship Command", "level": "V"}
		],
		"returned": 3, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestSkillsAreNarrowedByNameAndShowTheUntrainedOnRequest(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets(esiSkills): pilotSkills(4)}}).signIn(t)
	untrainedToo := false
	for name, tc := range map[string]struct {
		in   CharacterSkillsIn
		want string
	}{
		"a part of the name": {
			in:   CharacterSkillsIn{Search: " FRIGATE"},
			want: `[{"skill": "Minmatar Frigate", "level": "IV"}]`,
		},
		"injected and never trained": {
			in:   CharacterSkillsIn{Search: "industry", TrainedOnly: &untrainedToo},
			want: `[{"skill": "Industry", "level": "0"}]`,
		},
		"hidden while untrained": {in: CharacterSkillsIn{Search: "industry"}, want: `[]`},
		"the first of the list in detail": {
			in:   CharacterSkillsIn{ResponseFormat: formatDetailed, Limit: 1},
			want: `[{"skill": "Gunnery", "level": "IV", "active_level": "IV", "skillpoints": 45255}]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := tools.CharacterSkills(ctx, tc.in)
			answer := answered(t, got, err)
			wantJSON(t, map[string]any{esiSkills: answer[esiSkills]}, `{"skills": `+tc.want+`}`)
			if answer["skills_known"] != 4.0 || answer["at_level_5"] != 1.0 || answer["total_sp"] != 391_765.0 {
				t.Fatalf("the totals are of every skill: %+v", answer)
			}
		})
	}
}

func TestASkillCappedBelowItsTrainedLevelMarksAnAlphaClone(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets(esiSkills): pilotSkills(3)}}).signIn(t)
	got, err := tools.CharacterSkills(ctx, CharacterSkillsIn{Search: "gunnery", ResponseFormat: formatDetailed})
	answer := answered(t, got, err)
	wantJSON(t, map[string]any{esiSkills: answer[esiSkills]}, `{"skills": [
		{"skill": "Gunnery", "level": "IV", "active_level": "III", "skillpoints": 45255}
	]}`)
	const warning = "1 skills have active_level below trained level — this account looks like it is on an Alpha clone, so trained levels are capped."
	if answer[fSubscription] != vAlpha || answer["alpha_clone_warning"] != warning {
		t.Fatalf("an alpha clone went unsaid: %+v", answer)
	}
}

// synctest starts the clock at 2000-01-01T00:00:00Z. Gunnery V finishes 3 days and 12 hours later,
// Industry I 14 hours after that. ESI lists the queue in no order.
func pilotQueue() json.RawMessage {
	return json.RawMessage(`[
		{"skill_id": 3380, "finish_date": "2000-01-05T02:00:00Z", "finished_level": 1, "queue_position": 1},
		{"skill_id": 3300, "finish_date": "2000-01-04T12:00:00Z", "finished_level": 5, "queue_position": 0}
	]`)
}

func TestTheSkillQueueSaysWhatTrainsNowAndWhenItRunsDry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := (&pilotESI{told: map[string]any{
			pilotGets("skillqueue"): pilotQueue(), pilotGets(esiSkills): pilotSkills(4),
		}}).signIn(t)
		got, err := tools.CharacterSkillQueue(ctx, NoArgs{})
		wantJSON(t, answered(t, got, err), `{
			"character": "Fixture Pilot", "subscription": "omega",
			"queued_skills": 2, "training_now": "Gunnery V",
			"queue_empty_in": "4d 2h", "queue_ends": "2000-01-05T02:00:00Z",
			"queue": [
				{"position": 0, "skill": "Gunnery", "to_level": "V", "finishes_in": "3d 12h", "finish_date": "2000-01-04T12:00:00Z"},
				{"position": 1, "skill": "Industry", "to_level": "I", "finishes_in": "4d 2h", "finish_date": "2000-01-05T02:00:00Z"}
			],
			"data_age": "0s old"
		}`)
	})
}

func TestAnEmptySkillQueueWarnsThatNothingTrains(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{
		pilotGets("skillqueue"): []any{}, pilotGets(esiSkills): pilotSkills(4),
	}}).signIn(t)
	got, err := tools.CharacterSkillQueue(ctx, NoArgs{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "subscription": "omega", "queue": [], "data_age": "0s old",
		"warning": "The skill queue is empty. This character is accruing no skill points at all until something is queued."
	}`)
}
