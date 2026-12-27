package eve

import (
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

func TestSkillSubscriptionAlphaWhenAnySkillCapped(t *testing.T) {
	t.Parallel()
	sub, ok := skillSubscription([]map[string]any{
		{esiTrainedLevel: 5, esiActiveLevel: 5},
		{esiTrainedLevel: 4, esiActiveLevel: 2},
	})
	if !ok || sub.kind != vAlpha || sub.capped != 1 {
		t.Fatalf("subscription %+v ok %v", sub, ok)
	}
}

func TestSkillSubscriptionOmegaWhenLevelsMatch(t *testing.T) {
	t.Parallel()
	sub, ok := skillSubscription([]map[string]any{
		{esiTrainedLevel: 5, esiActiveLevel: 5},
		{esiTrainedLevel: 1},
	})
	if !ok || sub.kind != vOmega || sub.capped != 0 {
		t.Fatalf("subscription %+v ok %v", sub, ok)
	}
}

func TestSkillSubscriptionEmptyIsUnknown(t *testing.T) {
	t.Parallel()
	sub, ok := skillSubscription(nil)
	if ok || sub.kind != "" || sub.capped != 0 {
		t.Fatalf("subscription %+v ok %v", sub, ok)
	}
}

func TestSkillQueueCarriesOmegaSubscription(t *testing.T) {
	t.Parallel()
	body := asMap(t, mustCall(t, func() (any, error) {
		return eveCharacterSkillQueue(t.Context(), toolSession(t, newOverviewESI(sampleOverviewData()), false), NoArgs{})
	}))
	if body[fSubscription] != vOmega {
		t.Fatalf("subscription %v", body[fSubscription])
	}
	if body["training_now"] != overviewTrainingNow {
		t.Fatalf("training_now %v", body["training_now"])
	}
}

func TestSkillQueueCarriesAlphaSubscription(t *testing.T) {
	t.Parallel()
	data := sampleOverviewData()
	data.skills = overviewSkillsPayload(5, 1)
	body := asMap(t, mustCall(t, func() (any, error) {
		return eveCharacterSkillQueue(t.Context(), toolSession(t, newOverviewESI(data), false), NoArgs{})
	}))
	if body[fSubscription] != vAlpha {
		t.Fatalf("subscription %v", body[fSubscription])
	}
}

func TestSkillQueueKeepsQueueWhenSkillsFail(t *testing.T) {
	t.Parallel()
	client := newOverviewESI(sampleOverviewData())
	paths := fixtureOverviewPaths()
	client.byPath[paths.skills] = overviewBox{err: errInner}
	body := asMap(t, mustCall(t, func() (any, error) {
		return eveCharacterSkillQueue(t.Context(), toolSession(t, client, false), NoArgs{})
	}))
	if body[fSubscription] != nil {
		t.Fatalf("subscription after skills error: %+v", body)
	}
	if j.Int(body["queued_skills"]) != 2 {
		t.Fatalf("queue lost after skills error: %+v", body)
	}
}

func TestCharacterSkillsReportsSubscription(t *testing.T) {
	t.Parallel()
	body := asMap(t, mustCall(t, func() (any, error) {
		return eveCharacterSkills(t.Context(), toolSession(t, newOverviewESI(sampleOverviewData()), false), CharacterSkillsIn{})
	}))
	if body[fSubscription] != vOmega {
		t.Fatalf("subscription %v", body[fSubscription])
	}
	if j.Int(body["skills_known"]) != 1 {
		t.Fatalf("skills_known %v", body["skills_known"])
	}
}
