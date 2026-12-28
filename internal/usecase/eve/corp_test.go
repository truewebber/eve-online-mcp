package eve

import (
	"encoding/json"
	"maps"
	"testing"
	"testing/synctest"
)

const (
	corpGets        = "GET /corporations/98000001"
	jitaOffice      = 1_040_000_000_001
	amarrOffice     = 1_040_000_000_002
	corpRifterItem  = 1_040_000_000_050
	hangarOne       = "CorpSAG1"
	hangarTwo       = "CorpSAG2"
	hangarThree     = "CorpSAG3"
	foremanID       = 2112000003
	foreman         = "Shop Foreman"
	whoIsTheCorp    = `"character": "Fixture Pilot", "corporation": "Fixture Industries", "ticker": "FIXI"`
	valuedByAverage = `"valuation_basis": "CCP global average price per type, not a hub quote"`
)

// Fixture Industries rents an office at Jita 4-4 and one at the Amarr hub. ESI lists an office as an item
// at the station and the hangar contents as items inside it. In Jita: 100,000 Tritanium (379,000 ISK) in the
// first hangar, a Rifter (313,559.15) with 500 Tritanium (1,895) in its hold in the second, and 5,000 Pyerite
// (90,550) in the deliveries, which sit at the station itself: 785,004.15 ISK. In Amarr: a Drake, 51,066,629.14.
func corpAssets() json.RawMessage {
	return json.RawMessage(`[
		{"item_id": 1040000000001, "type_id": 27, "is_singleton": true, "location_flag": "OfficeFolder", "location_id": 60003760, "location_type": "station", "quantity": 1},
		{"item_id": 1040000000006, "type_id": 34, "is_singleton": false, "location_flag": "CorpSAG1", "location_id": 1040000000001, "location_type": "item", "quantity": 100000},
		{"item_id": 1040000000050, "type_id": 587, "is_singleton": true, "location_flag": "CorpSAG2", "location_id": 1040000000001, "location_type": "item", "quantity": 1},
		{"item_id": 1040000000051, "type_id": 34, "is_singleton": false, "location_flag": "Cargo", "location_id": 1040000000050, "location_type": "item", "quantity": 500},
		{"item_id": 1040000000010, "type_id": 35, "is_singleton": false, "location_flag": "CorpDeliveries", "location_id": 60003760, "location_type": "station", "quantity": 5000},
		{"item_id": 1040000000002, "type_id": 27, "is_singleton": true, "location_flag": "OfficeFolder", "location_id": 60008494, "location_type": "station", "quantity": 1},
		{"item_id": 1040000000102, "type_id": 24698, "is_singleton": false, "location_flag": "CorpSAG1", "location_id": 1040000000002, "location_type": "item", "quantity": 1}
	]`)
}

// The pilot is a director of Fixture Industries, which named its first hangar and its third and left the second as it came.
func directorOf(told map[string]any) *pilotESI {
	world := &pilotESI{people: append(pilotPeople(), person{id: foremanID, name: foreman, category: fCharacters}), told: map[string]any{
		pilotGets():          json.RawMessage(`{"name": "Fixture Pilot", "corporation_id": 98000001}`),
		corpGets:             json.RawMessage(`{"name": "Fixture Industries", "ceo_id": 2112000001, "member_count": 3, "ticker": "FIXI"}`),
		pilotGets("roles"):   json.RawMessage(`{"roles": ["Director"]}`),
		corpGets + "/assets": corpAssets(),
		corpGets + "/divisions": json.RawMessage(`{
			"hangar": [
				{"division": 1, "name": "Minerals"},
				{"division": 2},
				{"division": 3, "name": "Blueprints"}
			],
			"wallet": [
				{"division": 1, "name": "Master Wallet"}
			]
		}`),
	}}
	maps.Copy(world.told, told)

	return world
}

func TestCorporationAssetsAreValuedByStationWithTheOfficeLeftOutOfTheCount(t *testing.T) {
	t.Parallel()
	tools, ctx := directorOf(nil).signIn(t)
	got, err := tools.CorpAssetsList(ctx, CorpAssetsListIn{})
	wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
		"total_estimated_value": "51.85m", "total_locations": 2, "matching_locations": 2, `+valuedByAverage+`,
		"locations": [
			{"location": "Amarr VIII (Oris) - Emperor Family Academy", "value": "51.07m", "distinct_types": 1, "units": 1},
			{"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "value": "785.00k", "distinct_types": 3, "units": 105501}
		],
		"total": 2, "returned": 2, "truncated": false, "data_age": "0s old",
		"hangar_names": {"1": "Minerals", "3": "Blueprints"}
	}`)
}

func TestCorporationAssetsKeptToAHubCountTheStationsThatMatchNotAllOfThem(t *testing.T) {
	t.Parallel()
	tools, ctx := directorOf(nil).signIn(t)
	got, err := tools.CorpAssetsList(ctx, CorpAssetsListIn{Location: shortJita44, ResponseFormat: formatDetailed, Items: 2})
	answer := answered(t, got, err)
	wantJSON(t, map[string]any{
		"total_locations": answer["total_locations"], "matching_locations": answer["matching_locations"],
		fTotalEstimatedValue: answer[fTotalEstimatedValue], fLocations: answer[fLocations],
	}, `{"total_estimated_value": "51.85m", "total_locations": 2, "matching_locations": 1, "locations": [{
		"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "location_id": 60003760,
		"value": "785.00k", "value_isk": 785004.15, "distinct_types": 3, "units": 105501,
		"top_items": ["Tritanium x100500 (~380.89k)", "Rifter x1 (~313.56k)"]
	}]}`)
}

func TestACorporationItemIsFoundWithTheHangarItLiesIn(t *testing.T) {
	t.Parallel()
	tools, ctx := directorOf(nil).signIn(t)
	got, err := tools.CorpAssetsFind(ctx, CorpAssetsFindIn{Name: "tritan", ResponseFormat: formatDetailed})
	wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
		"query": "tritan", "total_units": 100500, "total_stacks": 2,
		"matches": [
			{"item": "Tritanium", "quantity": 100000, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant",
				"hangar": "Minerals", "estimated_value": "379.00k", "slot": "CorpSAG1", "packaged": true, "item_id": 1040000000006},
			{"item": "Tritanium", "quantity": 500, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant",
				"hangar": "Cargo", "estimated_value": "1.90k", "inside": "Rifter", "slot": "Cargo", "packaged": true, "item_id": 1040000000051}
		],
		"total": 2, "returned": 2, "truncated": false, "data_age": "0s old"
	}`)
}

func TestACorporationHangarWithoutANameGoesByItsNumber(t *testing.T) {
	t.Parallel()
	tools, ctx := directorOf(nil).signIn(t)
	for name, hangar := range map[string]string{rifter: "Hangar 2", "Pyerite": "Corp Deliveries", itemDrake: "Minerals"} {
		got, err := tools.CorpAssetsFind(ctx, CorpAssetsFindIn{Name: name})
		if hangars := column(answered(t, got, err), fMatches, fHangar); len(hangars) != 1 || hangars[0] != hangar {
			t.Fatalf("%s lies in %v, want %s", name, hangars, hangar)
		}
	}
}

func corpBlueprints() json.RawMessage {
	return json.RawMessage(`[
		{"item_id": 1040000000021, "type_id": 691, "location_flag": "CorpSAG3", "location_id": 60003760, "material_efficiency": 10, "quantity": -1, "runs": -1, "time_efficiency": 20},
		{"item_id": 1040000000022, "type_id": 11562, "location_flag": "CorpSAG2", "location_id": 60003760, "material_efficiency": 2, "quantity": -2, "runs": 20, "time_efficiency": 4},
		{"item_id": 1040000000023, "type_id": 691, "location_flag": "CorpSAG3", "location_id": 60003760, "material_efficiency": 8, "quantity": -2, "runs": 5, "time_efficiency": 16}
	]`)
}

func TestCorporationBlueprintsListOriginalsFirstWithTheHangarOfEach(t *testing.T) {
	t.Parallel()
	tools, ctx := directorOf(map[string]any{corpGets + "/blueprints": corpBlueprints()}).signIn(t)
	got, err := tools.CorpBlueprints(ctx, CorpBlueprintsIn{})
	wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
		"originals": 1, "copies": 2,
		"blueprints": [
			{"blueprint": "Rifter Blueprint", "kind": "original", "material_efficiency": 10, "time_efficiency": 20, "hangar": "Blueprints"},
			{"blueprint": "Rifter Blueprint", "kind": "copy", "material_efficiency": 8, "time_efficiency": 16, "runs_left": 5, "hangar": "Blueprints"},
			{"blueprint": "Shield Boost Amplifier I Blueprint", "kind": "copy", "material_efficiency": 2, "time_efficiency": 4, "runs_left": 20, "hangar": "Hangar 2"}
		],
		"page": 1, "total_pages": 1, "returned": 3, "truncated": false, "data_age": "0s old"
	}`)
}

// synctest starts the clock at 2000-01-01T00:00:00Z. The foreman builds five Rifters until 18:00 of 1 January;
// the director's copy of the amplifier blueprint was done at 20:00 of 31 December.
func corpJobs() json.RawMessage {
	return json.RawMessage(`[
		{"job_id": 11, "activity_id": 1, "blueprint_type_id": 691, "cost": 250000, "end_date": "2000-01-01T18:00:00Z", "facility_id": 60003760, "installer_id": 2112000003, "location_id": 60003760, "output_location_id": 60003760, "product_type_id": 587, "runs": 5, "start_date": "1999-12-31T18:00:00Z", "status": "active"},
		{"job_id": 12, "activity_id": 5, "blueprint_type_id": 11562, "cost": 9000, "end_date": "1999-12-31T20:00:00Z", "facility_id": 60003760, "installer_id": 2112000001, "location_id": 60003760, "output_location_id": 60003760, "product_type_id": 11562, "runs": 2, "start_date": "1999-12-30T20:00:00Z", "status": "active"}
	]`)
}

func TestCorporationJobsNameWhoInstalledEach(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := directorOf(map[string]any{corpGets + "/industry/jobs": corpJobs()}).signIn(t)
		got, err := tools.CorpIndustryJobs(ctx, CorpIndustryJobsIn{})
		wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
			"active_jobs": 1, "ready_to_deliver": 1,
			"jobs": [
				{"activity": "Copying", "product": "Shield Boost Amplifier I Blueprint", "runs": 2, "ends_in": "ready to deliver",
					"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "installer": "Fixture Pilot"},
				{"activity": "Manufacturing", "product": "Rifter", "runs": 5, "ends_in": "18h 0m",
					"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "installer": "Shop Foreman"}
			],
			"page": 1, "total_pages": 1, "returned": 2, "truncated": false, "data_age": "0s old"
		}`)
	})
}

// Asked for the completed jobs too, ESI adds the twenty Rifters the foreman collected on 29 December.
func TestACorporationWithNoJobsAtAllIsNotPointedAtTheCompletedOnes(t *testing.T) {
	t.Parallel()
	completed := true
	tools, ctx := directorOf(map[string]any{corpGets + "/industry/jobs?include_completed=true&page=1": []any{}}).signIn(t)
	got, err := tools.CorpIndustryJobs(ctx, CorpIndustryJobsIn{IncludeCompleted: &completed})
	if note := answered(t, got, err)[fNote]; note != "No industry jobs, finished ones included." {
		t.Fatalf("note %q", note)
	}
}

func TestACorporationJobThatWasDeliveredIsNotWaitingToBeDelivered(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		completed := true
		tools, ctx := directorOf(map[string]any{
			corpGets + "/industry/jobs": corpJobs(),
			corpGets + "/industry/jobs?include_completed=true&page=1": json.RawMessage(`[
				{"job_id": 11, "activity_id": 1, "blueprint_type_id": 691, "cost": 250000, "end_date": "2000-01-01T18:00:00Z", "facility_id": 60003760, "installer_id": 2112000003, "location_id": 60003760, "output_location_id": 60003760, "product_type_id": 587, "runs": 5, "start_date": "1999-12-31T18:00:00Z", "status": "active"},
				{"job_id": 10, "activity_id": 1, "blueprint_type_id": 691, "cost": 990000, "end_date": "1999-12-29T00:00:00Z", "facility_id": 60003760, "installer_id": 2112000003, "location_id": 60003760, "output_location_id": 60003760, "product_type_id": 587, "runs": 20, "successful_runs": 20, "start_date": "1999-12-25T00:00:00Z", "completed_date": "1999-12-29T08:00:00Z", "completed_character_id": 2112000003, "status": "delivered"}
			]`),
		}).signIn(t)
		got, err := tools.CorpIndustryJobs(ctx, CorpIndustryJobsIn{IncludeCompleted: &completed})
		wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
			"active_jobs": 1, "ready_to_deliver": 0,
			"jobs": [
				{"activity": "Manufacturing", "product": "Rifter", "runs": 20, "ends_in": "delivered",
					"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "installer": "Shop Foreman"},
				{"activity": "Manufacturing", "product": "Rifter", "runs": 5, "ends_in": "18h 0m",
					"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "installer": "Shop Foreman"}
			],
			"page": 1, "total_pages": 1, "returned": 2, "truncated": false, "data_age": "0s old"
		}`)
	})
}

// A member of Fixture Industries who is no director. ESI tells him what his roles open and nothing else:
// a tool that asks for the hangars or the division names of such a member asks a question no test answers.
func memberWith(roles string, told map[string]any) *pilotESI {
	world := directorOf(told)
	world.told[pilotGets("roles")] = json.RawMessage(roles)
	world.told[corpGets] = json.RawMessage(`{"name": "Fixture Industries", "ceo_id": 2112000003, "member_count": 3, "ticker": "FIXI", "tax_rates": {"isk": 7.5}}`)
	delete(world.told, corpGets+"/assets")
	delete(world.told, corpGets+"/divisions")

	return world
}

func TestAnAccountantGetsTheWalletsAndTheToolsThatRoleOpens(t *testing.T) {
	t.Parallel()
	tools, ctx := memberWith(`{"roles": ["Accountant"], "roles_at_hq": ["Factory_Manager"]}`, map[string]any{
		corpGets + "/wallets": json.RawMessage(`[{"division": 1, "balance": 1500000.5}, {"division": 2, "balance": 250000}]`),
	}).signIn(t)
	got, err := tools.CorpOverview(ctx, NoArgs{})
	wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
		"corporation_id": 98000001, "corporation_kind": "player", "member_count": 3, "ceo": "Shop Foreman", "tax_pct": 7.5,
		"roles": ["Accountant"], "roles_at_hq": ["Factory_Manager"],
		"role_note": "Only roles granted everywhere unlock ESI. HQ/base/other grants do not.",
		"wallets": [
			{"division": 1, "name": "Division 1", "balance": "1.50m", "balance_isk": 1500000.5},
			{"division": 2, "name": "Division 2", "balance": "250.00k", "balance_isk": 250000}
		],
		"wallet_total": "1.75m", "wallet_age": "0s old", "data_age": "0s old",
		"available_tools": ["eve_corp_overview", "eve_corp_wallet", "eve_corp_orders", "eve_corp_contracts", "eve_corp_members", "eve_corp_mining"]
	}`)
	// The hangars are a director's; the factory role held at the headquarters alone opens nothing.
	_, err = tools.CorpAssetsList(ctx, CorpAssetsListIn{})
	checkRefused(t, err, KindError, ReasonCorpRole)
	_, err = tools.CorpIndustryJobs(ctx, CorpIndustryJobsIn{})
	checkRefused(t, err, KindError, ReasonCorpRole)
}

func TestAMemberWithoutRolesGetsTheToolsEveryMemberHas(t *testing.T) {
	t.Parallel()
	tools, ctx := memberWith(`{"roles": []}`, nil).signIn(t)
	got, err := tools.CorpOverview(ctx, NoArgs{})
	wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`,
		"corporation_id": 98000001, "corporation_kind": "player", "member_count": 3, "ceo": "Shop Foreman", "tax_pct": 7.5,
		"roles": null,
		"role_note": "Only roles granted everywhere unlock ESI. HQ/base/other grants do not.",
		"roles_note": "No ESI-relevant roles granted everywhere (Director, Accountant, Factory_Manager, Station_Manager, Trader). Raw role count: 0.",
		"available_tools": ["eve_corp_overview", "eve_corp_contracts", "eve_corp_members"]
	}`)
	_, err = tools.CorpWallet(ctx, CorpWalletIn{})
	checkRefused(t, err, KindError, ReasonCorpRole)
	_, err = tools.CorpMining(ctx, CorpMiningIn{})
	checkRefused(t, err, KindError, ReasonCorpRole)
}

// synctest starts the clock at 2000-01-01T00:00:00Z; the chunk arrives at noon of 3 January and decays three hours
// later. A moon, like a planet, is named at its own endpoint and not by /universe/names. No refinery stands in a
// system as safe as Jita; Jita IV - Moon 4 is the moon the recordings name.
func TestAStationManagerSeesWhenTheMoonChunkArrives(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := memberWith(`{"roles": ["Station_Manager"]}`, map[string]any{
			"GET /corporation/98000001/mining/extractions": json.RawMessage(`[
				{"structure_id": 1030000000001, "moon_id": 40009087, "extraction_start_time": "1999-12-20T12:00:00Z",
					"chunk_arrival_time": "2000-01-03T12:00:00Z", "natural_decay_time": "2000-01-03T15:00:00Z"}
			]`),
		}).signIn(t)
		got, err := tools.CorpMining(ctx, CorpMiningIn{})
		wantJSON(t, answered(t, got, err), `{`+whoIsTheCorp+`, "period": "last ~30 days",
			"extractions": [
				{"structure": "Jita - Fixture Citadel", "moon": "Jita IV - Moon 4", "chunk_arrives_in": "2d 12h", "decays_in": "2d 15h",
					"chunk_arrival_time": "2000-01-03T12:00:00Z", "natural_decay_time": "2000-01-03T15:00:00Z"}
			],
			"ledger_note": "The observer ledger needs Accountant (or Director) granted everywhere."
		}`)
	})
}
