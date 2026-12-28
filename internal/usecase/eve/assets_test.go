package eve

import (
	"encoding/json"
	"reflect"
	"testing"
)

// What the fixture pilot keeps, priced by the recorded average prices:
// Tritanium 3.79, Pyerite 18.11, Rifter 313,559.15, 200mm AutoCannon I 23,503.63, Drake 51,066,629.14.
//
// At Jita 4-4 an assembled Rifter with an autocannon fitted and 200 Tritanium in its hold,
// and 10,000 Tritanium beside it: 313,559.15 + 23,503.63 + 10,200 x 3.79 = 375,720.78.
// At Amarr two packaged Drakes: 102,133,258.28. In the citadel 5,000 Pyerite: 90,550.
const (
	slotHangar   = "Hangar"
	kindItem     = "item"
	jita44Name   = "Jita IV - Moon 4 - Caldari Navy Assembly Plant"
	amarrName    = "Amarr VIII (Oris) - Emperor Family Academy"
	everyAsset   = "102.60m"
	allTritanium = 10_200
)

func pilotAssets() json.RawMessage {
	return json.RawMessage(`[
		{"item_id": 1001, "type_id": 587, "is_singleton": true, "location_flag": "Hangar", "location_id": 60003760, "location_type": "station", "quantity": 1},
		{"item_id": 1002, "type_id": 486, "is_singleton": true, "location_flag": "HiSlot0", "location_id": 1001, "location_type": "item", "quantity": 1},
		{"item_id": 1003, "type_id": 34, "is_singleton": false, "location_flag": "Cargo", "location_id": 1001, "location_type": "item", "quantity": 200},
		{"item_id": 1004, "type_id": 34, "is_singleton": false, "location_flag": "Hangar", "location_id": 60003760, "location_type": "station", "quantity": 10000},
		{"item_id": 1005, "type_id": 24698, "is_singleton": false, "location_flag": "Hangar", "location_id": 60008494, "location_type": "station", "quantity": 2},
		{"item_id": 1006, "type_id": 35, "is_singleton": false, "location_flag": "Hangar", "location_id": 1030000000001, "location_type": "item", "quantity": 5000}
	]`)
}

func assetHolder() *pilotESI {
	return &pilotESI{told: map[string]any{
		pilotGets("assets"): pilotAssets(),
		pilotGets("ship"):   json.RawMessage(`{"ship_type_id": 587, "ship_item_id": 1001, "ship_name": "Fixture Pilot's Rifter"}`),
	}}
}

func wantJSON(t *testing.T, got map[string]any, want string) {
	t.Helper()
	var stated map[string]any
	if err := json.Unmarshal([]byte(want), &stated); err != nil {
		t.Fatalf("the expected answer is not JSON: %v", err)
	}
	if reflect.DeepEqual(got, stated) {
		return
	}
	shown, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Fatalf("answered\n%s\nwant\n%s", shown, want)
}

func TestAssetsAreValuedAtTheStationThatHoldsThemTheRichestFirst(t *testing.T) {
	t.Parallel()
	tools, ctx := assetHolder().signIn(t)
	got, err := tools.AssetsList(ctx, AssetsListIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot",
		"total_estimated_value": "102.60m",
		"total_locations": 3,
		"matching_locations": 3,
		"valuation_basis": "CCP global average price per type, not a hub quote",
		"locations": [
			{"location": "Amarr VIII (Oris) - Emperor Family Academy", "value": "102.13m", "distinct_types": 1, "units": 2},
			{"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "value": "375.72k", "distinct_types": 3, "units": 10202},
			{"location": "Jita - Fixture Citadel", "value": "90.55k", "distinct_types": 1, "units": 5000}
		],
		"returned": 3, "total": 3, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestAssetsInDetailNameTheMostValuableItemsOfEachPlace(t *testing.T) {
	t.Parallel()
	tools, ctx := assetHolder().signIn(t)
	for name, tc := range map[string]struct {
		items int
		want  []any
	}{
		"every item":  {want: []any{"Rifter x1 (~313.56k)", "Tritanium x10200 (~38.66k)", "200mm AutoCannon I x1 (~23.50k)"}},
		"the top one": {items: 1, want: []any{"Rifter x1 (~313.56k)"}},
	} {
		got, err := tools.AssetsList(ctx, AssetsListIn{ResponseFormat: formatDetailed, Location: shortJita44, Items: tc.items})
		answer := answered(t, got, err)
		wantJSON(t, map[string]any{fLocations: answer[fLocations]}, `{"locations": [{
			"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "location_id": 60003760,
			"value": "375.72k", "value_isk": 375720.78, "distinct_types": 3, "units": 10202,
			"top_items": `+mustJSONText(t, tc.want)+`
		}]}`)
		if answer["matching_locations"] != 1.0 || answer["total_locations"] != 3.0 || answer[fTotalEstimatedValue] != everyAsset {
			t.Fatalf("%s: the totals follow the filter: %+v", name, answer)
		}
	}
}

func mustJSONText(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

func TestAssetsBelowAValueAreHiddenAndALongListIsContinuedByOffset(t *testing.T) {
	t.Parallel()
	tools, ctx := assetHolder().signIn(t)
	for name, tc := range map[string]struct {
		in             AssetsListIn
		shown          []any
		matching       float64
		truncated      bool
		howToSeeMoreIs bool
	}{
		"the citadel holds less than 100k": {
			in: AssetsListIn{MinValue: 100_000}, shown: []any{amarrName, jita44Name}, matching: 2,
		},
		"the second of three": {
			in: AssetsListIn{Limit: 1, Offset: 1}, shown: []any{jita44Name}, matching: 3, truncated: true, howToSeeMoreIs: true,
		},
		"past the end": {in: AssetsListIn{Offset: 3}, shown: []any{}, matching: 3},
	} {
		got, err := tools.AssetsList(ctx, tc.in)
		answer := answered(t, got, err)
		if !reflect.DeepEqual(column(answer, fLocations, fLocation), tc.shown) {
			t.Fatalf("%s: shows %v, want %v", name, answer[fLocations], tc.shown)
		}
		_, hinted := answer["how_to_see_more"]
		if answer["matching_locations"] != tc.matching || answer[fTruncated] != tc.truncated || hinted != tc.howToSeeMoreIs {
			t.Fatalf("%s: %+v", name, answer)
		}
		if answer["total_locations"] != 3.0 || answer[fTotalEstimatedValue] != everyAsset {
			t.Fatalf("%s: the totals are of everything held: %+v", name, answer)
		}
	}
}

func TestACharacterWithNothingIsToldSoAndPointedAtTheCorporationHangars(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("assets"): []any{}}}).signIn(t)
	got, err := tools.AssetsList(ctx, AssetsListIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "locations": [], "data_age": "0s old",
		"note": "This character holds no personal assets (corp hangars are separate)."
	}`)
	got, err = tools.AssetsFind(ctx, AssetsFindIn{Name: itemTritanium})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "query": "Tritanium", "matches": [], "data_age": "0s old",
		"note": "Nothing matching in personal assets. Check the spelling with eve_universe_search, or the item may be in a corp hangar (eve_corp_assets_find)."
	}`)
}

func TestAnItemIsFoundInEveryHangarAndHoldTheLargestStackFirst(t *testing.T) {
	t.Parallel()
	tools, ctx := assetHolder().signIn(t)
	got, err := tools.AssetsFind(ctx, AssetsFindIn{Name: " tritanium "})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "query": " tritanium ", "total_units": 10200, "total_stacks": 2,
		"matches": [
			{"item": "Tritanium", "quantity": 10000, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "estimated_value": "37.90k"},
			{"item": "Tritanium", "quantity": 200, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "estimated_value": "758.00"}
		],
		"returned": 2, "total": 2, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestAFoundItemSaysWhatItSitsInAndWhere(t *testing.T) {
	t.Parallel()
	tools, ctx := assetHolder().signIn(t)
	for name, tc := range map[string]struct {
		in   AssetsFindIn
		want string
	}{
		"in a ship's hold, after the stack in the hangar": {
			in: AssetsFindIn{Name: itemTritanium, ResponseFormat: formatDetailed, Offset: 1},
			want: `[{"item": "Tritanium", "quantity": 200, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant",
				"estimated_value": "758.00", "inside": "Rifter", "slot": "Cargo", "packaged": true, "item_id": 1003}]`,
		},
		"fitted to a ship": {
			in: AssetsFindIn{Name: "autocannon", ResponseFormat: formatDetailed},
			want: `[{"item": "200mm AutoCannon I", "quantity": 1, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant",
				"estimated_value": "23.50k", "inside": "Rifter", "slot": "HiSlot0", "packaged": false, "item_id": 1002}]`,
		},
		"packaged hulls in another region": {
			in: AssetsFindIn{Name: "DRAKE", ResponseFormat: formatDetailed},
			want: `[{"item": "Drake", "quantity": 2, "location": "Amarr VIII (Oris) - Emperor Family Academy",
				"estimated_value": "102.13m", "slot": "Hangar", "packaged": true, "item_id": 1005}]`,
		},
		"in a player structure, named as the character sees it": {
			in:   AssetsFindIn{Name: "pye"},
			want: `[{"item": "Pyerite", "quantity": 5000, "location": "Jita - Fixture Citadel", "estimated_value": "90.55k"}]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := tools.AssetsFind(ctx, tc.in)
			answer := answered(t, got, err)
			wantJSON(t, map[string]any{fMatches: answer[fMatches]}, `{"matches": `+tc.want+`}`)
		})
	}
}

func TestAnItemTheCharacterDoesNotHoldIsNotFound(t *testing.T) {
	t.Parallel()
	tools, ctx := assetHolder().signIn(t)
	got, err := tools.AssetsFind(ctx, AssetsFindIn{Name: "Thanatos"})
	answer := answered(t, got, err)
	if len(column(answer, fMatches, fItem)) != 0 || answer[fNote] == nil {
		t.Fatalf("found a carrier nobody holds: %+v", answer)
	}
	if _, err := tools.AssetsFind(ctx, AssetsFindIn{Name: "  "}); err == nil {
		t.Fatal("a blank name searched everything")
	}
}

// The pilot logged off in space in Perimeter, in his Rifter with an autocannon fitted and 200 Tritanium in its hold;
// 10,000 Tritanium wait at Jita 4-4. On 2026-12-28 ESI listed what was aboard a ship flown in space with the ship
// as its location, and did not list the ship. The hull is known from the ship the character is in.
//
// In Perimeter: 313,559.15 + 23,503.63 + 200 x 3.79 = 337,820.78. At Jita 4-4: 10,000 x 3.79 = 37,900.
func pilotInSpace() *pilotESI {
	return &pilotESI{told: map[string]any{
		pilotGets("assets"): json.RawMessage(`[
			{"item_id": 1002, "type_id": 486, "is_singleton": true, "location_flag": "HiSlot0", "location_id": 1001, "location_type": "item", "quantity": 1},
			{"item_id": 1003, "type_id": 34, "is_singleton": false, "location_flag": "Cargo", "location_id": 1001, "location_type": "item", "quantity": 200},
			{"item_id": 1004, "type_id": 34, "is_singleton": false, "location_flag": "Hangar", "location_id": 60003760, "location_type": "station", "quantity": 10000}
		]`),
		pilotGets("ship"):     json.RawMessage(`{"ship_type_id": 587, "ship_item_id": 1001, "ship_name": "Fixture Pilot's Rifter"}`),
		pilotGets("location"): json.RawMessage(`{"solar_system_id": 30000144}`),
	}}
}

func TestWhatIsAboardAShipFlownInSpaceIsListedInItsSystemWithTheHull(t *testing.T) {
	t.Parallel()
	tools, ctx := pilotInSpace().signIn(t)
	got, err := tools.AssetsList(ctx, AssetsListIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot",
		"total_estimated_value": "375.72k",
		"total_locations": 2,
		"matching_locations": 2,
		"valuation_basis": "CCP global average price per type, not a hub quote",
		"locations": [
			{"location": "Perimeter", "value": "337.82k", "distinct_types": 3, "units": 202},
			{"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "value": "37.90k", "distinct_types": 1, "units": 10000}
		],
		"returned": 2, "total": 2, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestAnItemAboardAShipFlownInSpaceIsFoundInThatShip(t *testing.T) {
	t.Parallel()
	tools, ctx := pilotInSpace().signIn(t)
	got, err := tools.AssetsFind(ctx, AssetsFindIn{Name: "tritanium", ResponseFormat: formatDetailed})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "query": "tritanium", "total_units": 10200, "total_stacks": 2,
		"matches": [
			{"item": "Tritanium", "quantity": 10000, "location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "estimated_value": "37.90k",
				"slot": "Hangar", "packaged": true, "item_id": 1004},
			{"item": "Tritanium", "quantity": 200, "location": "Perimeter", "estimated_value": "758.00",
				"inside": "Rifter", "slot": "Cargo", "packaged": true, "item_id": 1003}
		],
		"returned": 2, "total": 2, "truncated": false,
		"data_age": "0s old"
	}`)
	hull, err := tools.AssetsFind(ctx, AssetsFindIn{Name: "rifter", ResponseFormat: formatDetailed})
	wantJSON(t, answered(t, hull, err), `{
		"character": "Fixture Pilot", "query": "rifter", "total_units": 1, "total_stacks": 1,
		"matches": [{"item": "Rifter", "quantity": 1, "location": "Perimeter", "estimated_value": "313.56k", "packaged": false, "item_id": 1001}],
		"returned": 1, "total": 1, "truncated": false,
		"data_age": "0s old"
	}`)
}
