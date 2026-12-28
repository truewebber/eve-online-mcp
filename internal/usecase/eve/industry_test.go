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

// Asked for the completed jobs too, ESI adds the ten Rifters the pilot collected on 28 December and a copy run
// he cancelled on the 30th. Neither waits for him. Two jobs do: the research that ended at noon of the 31st, which
// ESI still calls active, and the seven Rifters that ended that evening, which it calls ready.
func pilotJobsWithTheCompleted() json.RawMessage {
	return json.RawMessage(`[
		{"job_id": 1, "activity_id": 1, "blueprint_type_id": 691, "cost": 150000, "end_date": "2000-01-02T06:00:00Z", "installer_id": 2112000001, "product_type_id": 587, "runs": 3, "start_date": "1999-12-31T06:00:00Z", "station_id": 60003760, "status": "active"},
		{"job_id": 2, "activity_id": 4, "blueprint_type_id": 11562, "cost": 42000, "end_date": "1999-12-31T12:00:00Z", "installer_id": 2112000001, "runs": 1, "start_date": "1999-12-24T12:00:00Z", "station_id": 1030000000001, "status": "active"},
		{"job_id": 3, "activity_id": 1, "blueprint_type_id": 691, "cost": 500000, "end_date": "1999-12-28T00:00:00Z", "installer_id": 2112000001, "product_type_id": 587, "runs": 10, "successful_runs": 10, "start_date": "1999-12-25T00:00:00Z", "completed_date": "1999-12-28T09:00:00Z", "completed_character_id": 2112000001, "station_id": 60003760, "status": "delivered"},
		{"job_id": 4, "activity_id": 5, "blueprint_type_id": 691, "cost": 9000, "end_date": "1999-12-30T00:00:00Z", "installer_id": 2112000001, "runs": 4, "start_date": "1999-12-29T00:00:00Z", "station_id": 60003760, "status": "cancelled"},
		{"job_id": 5, "activity_id": 1, "blueprint_type_id": 691, "cost": 350000, "end_date": "1999-12-31T18:00:00Z", "installer_id": 2112000001, "product_type_id": 587, "runs": 7, "start_date": "1999-12-30T18:00:00Z", "station_id": 60003760, "status": "ready"}
	]`)
}

func TestADeliveredOrCancelledJobIsNotWaitingToBeDelivered(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		completed := true
		tools, ctx := (&pilotESI{told: map[string]any{
			pilotGets("industry", "jobs"):                             pilotJobs(),
			pilotGets("industry", "jobs") + "?include_completed=true": pilotJobsWithTheCompleted(),
		}}).signIn(t)
		got, err := tools.IndustryJobs(ctx, IndustryJobsIn{IncludeCompleted: &completed})
		wantJSON(t, answered(t, got, err), `{
			"character": "Fixture Pilot", "active_jobs": 1, "ready_to_deliver": 2,
			"jobs": [
				{"activity": "Manufacturing", "product": "Rifter", "runs": 10,
					"ends_in": "delivered", "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant"},
				{"activity": "Copying", "product": "Rifter Blueprint", "runs": 4,
					"ends_in": "cancelled", "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant"},
				{"activity": "Researching Material Efficiency", "product": "Shield Boost Amplifier I Blueprint", "runs": 1,
					"ends_in": "ready to deliver", "location": "Jita - Fixture Citadel"},
				{"activity": "Manufacturing", "product": "Rifter", "runs": 7,
					"ends_in": "ready to deliver", "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant"},
				{"activity": "Manufacturing", "product": "Rifter", "runs": 3,
					"ends_in": "1d 6h", "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant"}
			],
			"returned": 5, "truncated": false,
			"data_age": "0s old"
		}`)
	})
}

func TestACharacterWithoutJobsIsPointedAtTheCompletedOnes(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{
		pilotGets("industry", "jobs"):                             []any{},
		pilotGets("industry", "jobs") + "?include_completed=true": []any{},
	}}).signIn(t)
	got, err := tools.IndustryJobs(ctx, IndustryJobsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "jobs": [], "data_age": "0s old",
		"note": "No industry jobs. Pass include_completed=true to see finished ones."
	}`)
	withCompleted := true
	got, err = tools.IndustryJobs(ctx, IndustryJobsIn{IncludeCompleted: &withCompleted})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "jobs": [], "data_age": "0s old",
		"note": "No industry jobs, finished ones included."
	}`)
}

// The pilot extracts on Jita IV and on Amarr VIII (Oris). ESI names a planet at /universe/planets/{id} and nowhere
// else: /universe/names answers 404 to a request with a planet in it, and names nothing of that request.
func pilotColonies() json.RawMessage {
	return json.RawMessage(`[
		{"planet_id": 40009082, "solar_system_id": 30000142, "planet_type": "gas", "upgrade_level": 4, "num_pins": 12, "owner_id": 2112000001, "last_update": "1999-12-30T00:00:00Z"},
		{"planet_id": 40139403, "solar_system_id": 30002187, "planet_type": "temperate", "upgrade_level": 5, "num_pins": 9, "owner_id": 2112000001, "last_update": "1999-12-31T00:00:00Z"}
	]`)
}

func TestColoniesAreNamedByTheirPlanetAndSystem(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("planets"): pilotColonies()}}).signIn(t)
	got, err := tools.IndustryPlanets(ctx, IndustryPlanetsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "colony_count": 2, "data_age": "0s old",
		"colonies": [
			{"planet": "Jita IV", "system": "Jita", "type": "gas", "upgrade_level": 4, "pins": 12, "planet_id": 40009082},
			{"planet": "Amarr VIII (Oris)", "system": "Amarr", "type": "temperate", "upgrade_level": 5, "pins": 9, "planet_id": 40139403}
		]
	}`)
}

// synctest starts the clock at 2000-01-01T00:00:00Z. Of the two extractors on Jita IV the first to stop runs until
// 06:00 of 2 January; the one on Amarr VIII (Oris) ran out at midnight of 31 December.
func TestColoniesInDetailSayWhenAnExtractorRunsOutAndWhichHasStopped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		detail := true
		tools, ctx := (&pilotESI{told: map[string]any{
			pilotGets("planets"): pilotColonies(),
			pilotGets("planets", 40009082): json.RawMessage(`{"links": [], "routes": [], "pins": [
				{"pin_id": 1, "type_id": 3060, "latitude": 1.1, "longitude": 0.4},
				{"pin_id": 2, "type_id": 3060, "latitude": 1.2, "longitude": 0.5, "install_time": "1999-12-29T00:00:00Z", "expiry_time": "2000-01-05T00:00:00Z"},
				{"pin_id": 3, "type_id": 3060, "latitude": 1.2, "longitude": 0.5, "install_time": "1999-12-30T06:00:00Z", "expiry_time": "2000-01-02T06:00:00Z"},
				{"pin_id": 4, "type_id": 3060, "latitude": 1.3, "longitude": 0.6, "install_time": "1999-12-29T00:00:00Z", "expiry_time": "2000-01-04T00:00:00Z"}
			]}`),
			pilotGets("planets", 40139403): json.RawMessage(`{"links": [], "routes": [], "pins": [
				{"pin_id": 5, "type_id": 3068, "latitude": 0.7, "longitude": 2.1, "install_time": "1999-12-24T00:00:00Z", "expiry_time": "1999-12-31T00:00:00Z"}
			]}`),
		}}).signIn(t)
		got, err := tools.IndustryPlanets(ctx, IndustryPlanetsIn{Detail: &detail})
		wantJSON(t, answered(t, got, err), `{
			"character": "Fixture Pilot", "colony_count": 2, "data_age": "0s old",
			"colonies": [
				{"planet": "Jita IV", "system": "Jita", "type": "gas", "upgrade_level": 4, "pins": 12, "planet_id": 40009082,
					"extractor_expires_in": "1d 6h"},
				{"planet": "Amarr VIII (Oris)", "system": "Amarr", "type": "temperate", "upgrade_level": 5, "pins": 9, "planet_id": 40139403,
					"extractor_expires_in": "EXPIRED — producing nothing"}
			]
		}`)
	})
}

func TestAPilotWithoutColoniesIsToldThereAreNone(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("planets"): json.RawMessage(`[]`)}}).signIn(t)
	got, err := tools.IndustryPlanets(ctx, IndustryPlanetsIn{})
	wantJSON(t, answered(t, got, err), `{"character": "Fixture Pilot", "colonies": [], "note": "No PI colonies.", "data_age": "0s old"}`)
}
