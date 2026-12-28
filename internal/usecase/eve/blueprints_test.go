package eve

import (
	"encoding/json"
	"testing"
)

// The pilot researched his Rifter original fully and prints from it; the amplifier original is untouched.
// ESI lists them in no order.
func pilotBlueprints() json.RawMessage {
	return json.RawMessage(`[
		{"item_id": 2001, "type_id": 691, "location_flag": "Hangar", "location_id": 60003760, "material_efficiency": 8, "quantity": -2, "runs": 5, "time_efficiency": 16},
		{"item_id": 2002, "type_id": 11562, "location_flag": "Hangar", "location_id": 1030000000001, "material_efficiency": 0, "quantity": -1, "runs": -1, "time_efficiency": 0},
		{"item_id": 2003, "type_id": 11562, "location_flag": "Hangar", "location_id": 60003760, "material_efficiency": 2, "quantity": -2, "runs": 20, "time_efficiency": 4},
		{"item_id": 2004, "type_id": 691, "location_flag": "Hangar", "location_id": 60003760, "material_efficiency": 10, "quantity": -1, "runs": -1, "time_efficiency": 20}
	]`)
}

func TestBlueprintsListOriginalsThenCopiesEachByMaterialEfficiency(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("blueprints"): pilotBlueprints()}}).signIn(t)
	got, err := tools.AssetsBlueprints(ctx, AssetsBlueprintsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "originals": 2, "copies": 2,
		"blueprints": [
			{"blueprint": "Rifter Blueprint", "kind": "original", "material_efficiency": 10, "time_efficiency": 20},
			{"blueprint": "Shield Boost Amplifier I Blueprint", "kind": "original", "material_efficiency": 0, "time_efficiency": 0},
			{"blueprint": "Rifter Blueprint", "kind": "copy", "material_efficiency": 8, "time_efficiency": 16, "runs_left": 5},
			{"blueprint": "Shield Boost Amplifier I Blueprint", "kind": "copy", "material_efficiency": 2, "time_efficiency": 4, "runs_left": 20}
		],
		"page": 1, "total_pages": 1, "returned": 4, "truncated": false,
		"data_age": "0s old"
	}`)
}

func TestBlueprintsInDetailSayWhereEachOneIs(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("blueprints"): pilotBlueprints()}}).signIn(t)
	got, err := tools.AssetsBlueprints(ctx, AssetsBlueprintsIn{ResponseFormat: formatDetailed, Limit: 2})
	answer := answered(t, got, err)
	wantJSON(t, map[string]any{fBlueprints: answer[fBlueprints]}, `{"blueprints": [
		{"blueprint": "Rifter Blueprint", "kind": "original", "material_efficiency": 10, "time_efficiency": 20,
			"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "quantity": -1},
		{"blueprint": "Shield Boost Amplifier I Blueprint", "kind": "original", "material_efficiency": 0, "time_efficiency": 0,
			"location": "Jita - Fixture Citadel", "quantity": -1}
	]}`)
	if answer["originals"] != 2.0 || answer["copies"] != 2.0 || answer[fTruncated] != true || answer["total_available"] != 4.0 {
		t.Fatalf("the counts are of the page ESI gave, not of the rows shown: %+v", answer)
	}
}

func TestACharacterWithoutBlueprintsOwnsNone(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("blueprints"): []any{}}}).signIn(t)
	got, err := tools.AssetsBlueprints(ctx, AssetsBlueprintsIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "blueprints": [], "note": "None owned.", "data_age": "0s old",
		"page": 1, "total_pages": 1, "returned": 0, "truncated": false
	}`)
}
