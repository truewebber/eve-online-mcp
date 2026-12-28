package esitest

import (
	"encoding/json"
	"fmt"
	nhttp "net/http"
	"strings"
)

const (
	writtenWalletISK  = 1_000_000.0
	writtenItemID1    = 1_000_000_000_001
	writtenItemID2    = 1_000_000_000_002
	writtenItemID3    = 1_000_000_000_003
	writtenItemID4    = 1_000_000_000_004
	writtenItemID5    = 1_000_000_000_005
	writtenItemID6    = 1_000_000_000_006
	writtenStackSmall = 50
	writtenOrderPrice = 4.5
	writtenOrderDays  = 90

	writtenStructureOwner = 109299958
	writtenStackLarge     = 100

	FixtureStructureName = "Jita - Fixture Citadel"
)

func WrittenFixture(spec Spec) (Fixture, error) {
	body, err := writtenBody(spec)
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
		Source:     SourceWritten,
		CompatDate: CompatDate,
		Status:     status,
		Headers:    writtenHeaders(spec, status),
		Body:       body,
	}, nil
}

func writtenHeaders(spec Spec, status int) map[string]string {
	h := map[string]string{
		"Content-Type":             "application/json",
		"X-Compatibility-Date":     CompatDate,
		"X-Esi-Error-Limit-Remain": "100",
		"X-Esi-Error-Limit-Reset":  "60",
		"ETag":                     `"written"`,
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

func writtenBody(spec Spec) (json.RawMessage, error) {
	switch {
	case spec.Status == nhttp.StatusForbidden:
		return marshalBody(map[string]any{fieldError: "Forbidden"})
	case spec.Status == statusErrorLimited:
		return marshalBody(map[string]any{fieldError: "This software has exceeded the error limit for ESI."})
	case spec.Path == Path("characters", id(FixtureCharacterID), "wallet"):
		return marshalBody(writtenWalletISK)
	case spec.Path == Path("characters", id(FixtureCharacterID), "assets"):
		return marshalBody(writtenAssets(spec.Query["page"]))
	case spec.Path == Path("characters", id(FixtureCharacterID), "mail"):
		return marshalBody(writtenMail())
	case spec.Path == Path("characters", id(FixtureCharacterID), "orders"):
		return marshalBody(writtenOrders())
	case spec.Path == Path("universe", "structures", id(FixtureStructureID)):
		return marshalBody(writtenStructure())
	case spec.Method == nhttp.MethodPost:
		return writtenWrite(spec)
	default:
		return writtenPilot(spec)
	}
}

const (
	writtenFirstEvent = 9001
	writtenLastEvent  = 9050
	writtenCSPACharge = 2950.0
	queryFromEvent    = "from_event"
)

// What ESI answers to the two things the pilot's mail does before it is sent: the charge for delivering it,
// and nothing when his client opens the mail window.
func writtenWrite(spec Spec) (json.RawMessage, error) {
	switch spec.Path {
	case Path("characters", id(FixtureCharacterID), "cspa"):
		return marshalBody(writtenCSPACharge)
	case "/ui/openwindow/newmail":
		return json.RawMessage("null"), nil
	default:
		return nil, errNoWritten(spec)
	}
}

// The pilot's calendar holds fifty events, 9001 to 9050, which is one full page: the first is important and
// unanswered, the rest accepted. Behind the last of them lies one older operation. The first event in full
// is a fleet of FC Pilot's, who has accepted it.
func writtenCalendar(spec Spec) (json.RawMessage, bool) {
	calendar := Path("characters", id(FixtureCharacterID), "calendar")
	event := Path("characters", id(FixtureCharacterID), "calendar", id(writtenFirstEvent))
	switch {
	case spec.Path == calendar && spec.Query[queryFromEvent] != "":
		return compactJSON([]byte(`[{"event_date": "2026-08-01T12:00:00Z", "event_id": 8001, "event_response": "accepted",
			"importance": 0, "title": "Older Op"}]`)), true
	case spec.Path == calendar:
		return compactJSON(writtenEvents()), true
	case spec.Path == event:
		return compactJSON([]byte(`{"date": "2026-09-01T18:00:00Z", "duration": 60, "event_id": 9001, "importance": 1,
			"owner_id": 196379789, "owner_name": "FC Pilot", "owner_type": "character", "response": "not_responded",
			"text": "Be on comms.", "title": "Event 9001"}`)), true
	case spec.Path == Path("characters", id(FixtureCharacterID), "calendar", id(writtenFirstEvent), "attendees"):
		return compactJSON([]byte(`[{"character_id": 196379789, "event_response": "accepted"},
			{"character_id": 2112000001, "event_response": "not_responded"}]`)), true
	default:
		return nil, false
	}
}

// writtenEvents are the fifty events, one a day at 18:00 through the first four weeks of September 2026 and round again.
func writtenEvents() []byte {
	const daysRound = 28
	events := make([]string, 0, writtenLastEvent-writtenFirstEvent+1)
	for eventID := writtenFirstEvent; eventID <= writtenLastEvent; eventID++ {
		response, importance := "accepted", 0
		if eventID == writtenFirstEvent {
			response, importance = "not_responded", 1
		}
		events = append(events, fmt.Sprintf(
			`{"event_date": "2026-09-%02dT18:00:00Z", "event_id": %d, "event_response": %q, "importance": %d, "title": "Event %d"}`,
			(eventID-writtenFirstEvent)%daysRound+1, eventID, response, importance, eventID,
		))
	}

	return []byte("[" + strings.Join(events, ",") + "]")
}

// What every sign-in reads of the fixture pilot: a Caldari in Caldari Provisions, docked at Jita 4-4
// in the Rifter of his hangar, offline, with Spaceship Command at V and nothing in training.
func writtenPilot(spec Spec) (json.RawMessage, error) {
	if calendar, written := writtenCalendar(spec); written {
		return calendar, nil
	}
	pilot := map[string]string{
		"": `{"name": "Fixture Pilot", "corporation_id": 1000009, "birthday": "2010-01-01T00:00:00Z",
			"race_id": 1, "bloodline_id": 1, "gender": "male", "security_status": 0.5}`,
		"attributes": `{"charisma": 19, "intelligence": 20, "memory": 20, "perception": 20, "willpower": 20, "bonus_remaps": 1}`,
		"location":   `{"solar_system_id": 30000142, "station_id": 60003760}`,
		"online":     `{"online": false, "last_login": "2026-08-17T18:00:00Z", "last_logout": "2026-08-17T21:00:00Z", "logins": 42}`,
		"ship":       `{"ship_type_id": 587, "ship_item_id": 1000000000002, "ship_name": "Fixture Pilot's Rifter"}`,
		"skillqueue": `[]`,
		"skills": `{"total_sp": 256000, "skills": [
			{"skill_id": 3327, "trained_skill_level": 5, "active_skill_level": 5, "skillpoints_in_skill": 256000}]}`,
	}
	for part, body := range pilot {
		at := Path("characters", id(FixtureCharacterID))
		if part != "" {
			at = Path("characters", id(FixtureCharacterID), part)
		}
		if spec.Path == at {
			return compactJSON([]byte(body)), nil
		}
	}

	return nil, errNoWritten(spec)
}

// Hangars at Jita 4-4, at the station next door, at the Amarr hub and in a player structure in Jita.
func writtenAssets(page string) []map[string]any {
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
			item(writtenItemID3, TritaniumType, JitaStation, writtenStackSmall),
			item(writtenItemID4, TritaniumType, JitaMoon5Station, writtenStackSmall),
			item(writtenItemID5, TritaniumType, AmarrStation, writtenStackSmall),
			item(writtenItemID6, TritaniumType, FixtureStructureID, writtenStackSmall),
		}
	}

	return []map[string]any{
		item(writtenItemID1, TritaniumType, JitaStation, writtenStackLarge),
		item(writtenItemID2, RifterType, JitaStation, 1),
	}
}

// One sell order of Tritanium, standing in a player structure.
func writtenOrders() []map[string]any {
	return []map[string]any{
		{
			"order_id":       1,
			"type_id":        TritaniumType,
			"region_id":      ForgeRegion,
			"location_id":    FixtureStructureID,
			"is_buy_order":   false,
			"price":          writtenOrderPrice,
			"volume_total":   writtenStackLarge,
			"volume_remain":  writtenStackSmall,
			"issued":         "2026-08-18T00:00:00Z",
			"duration":       writtenOrderDays,
			"range":          "region",
			"is_corporation": false,
		},
	}
}

func writtenStructure() map[string]any {
	return map[string]any{
		fieldName:         FixtureStructureName,
		"owner_id":        writtenStructureOwner,
		"solar_system_id": JitaSystem,
	}
}

func writtenMail() []map[string]any {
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
		return nil, fmt.Errorf("esitest: written: %w", err)
	}

	return raw, nil
}

type writtenError struct {
	method, path string
}

func errNoWritten(spec Spec) error {
	return writtenError{method: spec.Method, path: spec.Path}
}

func (e writtenError) Error() string {
	return "esitest: no written fixture for " + e.method + " " + e.path
}
