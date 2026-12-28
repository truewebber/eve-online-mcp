package eve

import (
	"encoding/json"
	"testing"
	"testing/synctest"
)

// synctest starts the clock at 2000-01-01T00:00:00Z. Three Rifters are built at Jita 4-4 until 06:00 of 2 January;
// the research of the amplifier blueprint in the citadel ended at noon of 31 December and waits to be collected.
func pilotJobs() json.RawMessage {
	return json.RawMessage(`[
		{"job_id": 1, "activity_id": 1, "blueprint_type_id": 691, "cost": 150000, "end_date": "2000-01-02T06:00:00Z", "installer_id": 2112000001, "product_type_id": 587, "runs": 3, "start_date": "1999-12-31T06:00:00Z", "station_id": 60003760, "status": "active"},
		{"job_id": 2, "activity_id": 4, "blueprint_type_id": 11562, "cost": 42000, "end_date": "1999-12-31T12:00:00Z", "installer_id": 2112000001, "runs": 1, "start_date": "1999-12-24T12:00:00Z", "station_id": 1030000000001, "status": "active"}
	]`)
}

func TestIndustryJobsComeByEndTimeAndTheFinishedOnesWaitToBeDelivered(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := (&pilotESI{told: map[string]any{pilotGets("industry", "jobs"): pilotJobs()}}).signIn(t)
		got, err := tools.IndustryJobs(ctx, IndustryJobsIn{})
		wantJSON(t, answered(t, got, err), `{
			"character": "Fixture Pilot", "active_jobs": 1, "ready_to_deliver": 1,
			"jobs": [
				{"activity": "Researching Material Efficiency", "product": "Shield Boost Amplifier I Blueprint", "runs": 1,
					"ends_in": "ready to deliver", "location": "Jita - Fixture Citadel"},
				{"activity": "Manufacturing", "product": "Rifter", "runs": 3,
					"ends_in": "1d 6h", "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant"}
			],
			"returned": 2, "truncated": false,
			"data_age": "0s old"
		}`)
	})
}

func TestAJobInDetailNamesItsBlueprintAndItsCost(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := (&pilotESI{told: map[string]any{pilotGets("industry", "jobs"): pilotJobs()}}).signIn(t)
		got, err := tools.IndustryJobs(ctx, IndustryJobsIn{ResponseFormat: formatDetailed, Limit: 1})
		answer := answered(t, got, err)
		wantJSON(t, map[string]any{fJobs: answer[fJobs]}, `{"jobs": [{
			"activity": "Researching Material Efficiency", "product": "Shield Boost Amplifier I Blueprint", "runs": 1,
			"ends_in": "ready to deliver", "location": "Jita - Fixture Citadel",
			"blueprint": "Shield Boost Amplifier I Blueprint", "ready": true, "status": "active",
			"install_cost": "42.00k", "end_date": "1999-12-31T12:00:00Z"
		}]}`)
		if answer["active_jobs"] != 1.0 || answer["ready_to_deliver"] != 1.0 || answer["total_available"] != 2.0 {
			t.Fatalf("the counts are of every job, not of the rows shown: %+v", answer)
		}
	})
}

func TestACharacterWithoutJobsIsPointedAtTheCompletedOnes(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("industry", "jobs"): []any{}}}).signIn(t)
	got, err := tools.IndustryJobs(ctx, IndustryJobsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "jobs": [], "data_age": "0s old",
		"note": "No industry jobs. Pass include_completed=true to see finished ones."
	}`)
}
