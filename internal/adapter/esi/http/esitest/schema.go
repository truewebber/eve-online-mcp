package esitest

import (
	"encoding/json"
	"fmt"
	nhttp "net/http"
)

const (
	schemaWalletISK  = 1_000_000.0
	schemaItemID1    = 1_000_000_000_001
	schemaItemID2    = 1_000_000_000_002
	schemaItemID3    = 1_000_000_000_003
	schemaItemID4    = 1_000_000_000_004
	schemaItemID5    = 1_000_000_000_005
	schemaItemID6    = 1_000_000_000_006
	schemaRifterType = 587
	schemaStackSmall = 50
	schemaOrderPrice = 4.5
	schemaOrderDays  = 90

	schemaStructureOwner = 109299958
	schemaStackLarge     = 100

	FixtureStructureName = "Jita - Fixture Citadel"
)

func SchemaFixture(spec Spec) (Fixture, error) {
	body, err := schemaBody(spec)
	if err != nil {
		return Fixture{}, err
	}
	status := spec.Status
	if status == 0 {
		status = nhttp.StatusOK
	}

	return Fixture{
		Method:     spec.Method,
		Path:       spec.Path,
		Query:      spec.Query,
		Source:     SourceOpenAPI,
		CompatDate: CompatDate,
		Status:     status,
		Headers:    schemaHeaders(spec, status),
		Body:       body,
	}, nil
}

func schemaHeaders(spec Spec, status int) map[string]string {
	h := map[string]string{
		"Content-Type":             "application/json",
		"X-Compatibility-Date":     CompatDate,
		"X-Esi-Error-Limit-Remain": "100",
		"X-Esi-Error-Limit-Reset":  "60",
		"ETag":                     `"openapi"`,
		"Cache-Control":            "public",
		"Expires":                  "Wed, 19 Aug 2026 00:00:00 GMT",
	}
	if spec.Query["page"] != "" || spec.Path == Path("characters", id(FixtureCharacterID), "assets") {
		h["X-Pages"] = "2"
	}
	if status == statusErrorLimited {
		h["X-Esi-Error-Limit-Remain"] = "0"
		h["X-Esi-Error-Limit-Reset"] = "15"
		h["Retry-After"] = "15"
	}

	return h
}

func schemaBody(spec Spec) (json.RawMessage, error) {
	switch {
	case spec.Status == statusForbidden:
		return marshalBody(map[string]any{fieldError: "Forbidden"})
	case spec.Status == statusErrorLimited:
		return marshalBody(map[string]any{fieldError: "This software has exceeded the error limit for ESI."})
	case spec.Path == Path("characters", id(FixtureCharacterID), "wallet"):
		return marshalBody(schemaWalletISK)
	case spec.Path == Path("characters", id(FixtureCharacterID), "assets"):
		return marshalBody(schemaAssets(spec.Query["page"]))
	case spec.Path == Path("characters", id(FixtureCharacterID), "mail"):
		return marshalBody(schemaMail())
	case spec.Path == Path("characters", id(FixtureCharacterID), "orders"):
		return marshalBody(schemaOrders())
	case spec.Path == Path("universe", "structures", id(FixtureStructureID)):
		return marshalBody(schemaStructure())
	default:
		return nil, errNoSchema(spec)
	}
}

// Hangars at Jita 4-4, at the station next door, at the Amarr hub and in a player structure in Jita.
func schemaAssets(page string) []map[string]any {
	item := func(itemID, typeID, locationID, qty int) map[string]any {
		locationType := "station"
		if locationID == FixtureStructureID {
			locationType = "item"
		}

		return map[string]any{
			"item_id":       itemID,
			"type_id":       typeID,
			"location_id":   locationID,
			"location_type": locationType,
			"location_flag": "Hangar",
			"quantity":      qty,
			"is_singleton":  false,
		}
	}
	if page == "2" {
		return []map[string]any{
			item(schemaItemID3, TritaniumType, JitaStation, schemaStackSmall),
			item(schemaItemID4, TritaniumType, JitaMoon5Station, schemaStackSmall),
			item(schemaItemID5, TritaniumType, AmarrStation, schemaStackSmall),
			item(schemaItemID6, TritaniumType, FixtureStructureID, schemaStackSmall),
		}
	}

	return []map[string]any{
		item(schemaItemID1, TritaniumType, JitaStation, schemaStackLarge),
		item(schemaItemID2, schemaRifterType, JitaStation, 1),
	}
}

// One sell order of Tritanium, standing in a player structure.
func schemaOrders() []map[string]any {
	return []map[string]any{
		{
			"order_id":       1,
			"type_id":        TritaniumType,
			"region_id":      ForgeRegion,
			"location_id":    FixtureStructureID,
			"is_buy_order":   false,
			"price":          schemaOrderPrice,
			"volume_total":   schemaStackLarge,
			"volume_remain":  schemaStackSmall,
			"issued":         "2026-08-18T00:00:00Z",
			"duration":       schemaOrderDays,
			"range":          "region",
			"is_corporation": false,
		},
	}
}

func schemaStructure() map[string]any {
	return map[string]any{
		fieldName:         FixtureStructureName,
		"owner_id":        schemaStructureOwner,
		"solar_system_id": JitaSystem,
	}
}

func schemaMail() []map[string]any {
	return []map[string]any{
		{
			"mail_id":   1,
			"subject":   "example",
			"from":      PublicCharacterID,
			"timestamp": "2026-08-18T00:00:00Z",
			"is_read":   false,
			"labels":    []int{1},
			"recipients": []map[string]any{
				{"recipient_id": FixtureCharacterID, "recipient_type": "character"},
			},
		},
	}
}

func marshalBody(v any) (json.RawMessage, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("esitest: schema: %w", err)
	}

	return raw, nil
}

type schemaError struct {
	method, path string
}

func errNoSchema(spec Spec) error {
	return schemaError{method: spec.Method, path: spec.Path}
}

func (e schemaError) Error() string {
	return "esitest: no openapi fixture for " + e.method + " " + e.path
}
