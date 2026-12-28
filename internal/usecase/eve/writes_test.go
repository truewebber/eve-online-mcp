package eve

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/domain/mutation"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	keyWillDo       = "will_do"
	keyConfirmToken = "confirm_token"
	postFittings    = "POST /characters/2112000001/fittings"
	postWaypoint    = "POST /ui/autopilot/waypoint"
	postInformation = "POST /ui/openwindow/information"
	postMarket      = "POST /ui/openwindow/marketdetails"
	postContract    = "POST /ui/openwindow/contract"
	postNewMail     = "POST /ui/openwindow/newmail"
	searchPath      = "GET /characters/2112000001/search"
	autocannon      = "200mm AutoCannon I"
)

// writePreview is the first answer of a write: what it would do, and the token that confirms it.
type writePreview struct {
	willDo map[string]any
	token  string
}

func previewOf(t *testing.T, got any, err error) writePreview {
	t.Helper()
	answer := answered(t, got, err)
	token := j.Str(answer[keyConfirmToken])
	if answer[fStatus] != "confirmation_required" || token == "" {
		t.Fatalf("no preview with a token: %+v", answer)
	}

	return writePreview{willDo: asMap(t, answer[keyWillDo]), token: token}
}

// wroteOnce fails unless ESI got exactly this one write and the audit log one row saying it went through.
func wroteOnce(t *testing.T, world *pilotESI, tools pilotTools, want esiWrite, tool, capability string) {
	t.Helper()
	if sent := world.written(); len(sent) != 1 || !reflect.DeepEqual(sent[0], want) {
		t.Fatalf("ESI got %+v, want %+v", sent, want)
	}
	rows := tools.box.rows
	if len(rows) != 1 || rows[0].Tool != tool || rows[0].Capability != capability || rows[0].Outcome != mutation.OutcomeOK {
		t.Fatalf("audit rows %+v", rows)
	}
}

// jsonOf is a JSON document as a client reads it.
func jsonOf(t *testing.T, document string) any {
	t.Helper()
	var read any
	if err := json.Unmarshal([]byte(document), &read); err != nil {
		t.Fatalf("not JSON: %v", err)
	}

	return read
}

func brawlerFit() FittingSaveIn {
	return FittingSaveIn{
		Name: "Scram Rifter", Ship: rifter, Description: "Brawl under the guns.",
		Modules: []fittingModule{
			{Name: autocannon, Flag: "HiSlot0"}, {Name: autocannon, Flag: "HiSlot1"},
			{Name: "1MN Afterburner I", Flag: "MedSlot0"}, {Name: "Damage Control I", Flag: "LoSlot0"},
			{Name: "Tritanium", Quantity: 500},
		},
	}
}

func TestAFittingIsPreviewedByNameThenSavedToESIByTypeID(t *testing.T) {
	t.Parallel()
	world := &pilotESI{told: map[string]any{postFittings: map[string]any{fFittingID: 9001}}}
	tools, ctx := world.signIn(t)
	fit := brawlerFit()
	got, err := tools.FittingSave(ctx, fit)
	preview := previewOf(t, got, err)
	wantJSON(t, preview.willDo, `{
		"action": "Save a new fitting to the in-game fitting list", "character": "Fixture Pilot",
		"fitting_name": "Scram Rifter", "hull": "Rifter",
		"modules": ["200mm AutoCannon I x1 [HiSlot0]", "200mm AutoCannon I x1 [HiSlot1]", "1MN Afterburner I x1 [MedSlot0]",
			"Damage Control I x1 [LoSlot0]", "Tritanium x500 [Cargo]"]
	}`)
	if sent := world.written(); len(sent) != 0 {
		t.Fatalf("a preview wrote to ESI: %+v", sent)
	}
	fit.ConfirmToken = preview.token
	got, err = tools.FittingSave(ctx, fit)
	wantJSON(t, answered(t, got, err), `{"status": "done", "fitting_id": 9001, "name": "Scram Rifter"}`)
	wroteOnce(t, world, tools, esiWrite{call: postFittings, body: jsonOf(t, `{
		"name": "Scram Rifter", "description": "Brawl under the guns.", "ship_type_id": 587,
		"items": [
			{"type_id": 486, "flag": "HiSlot0", "quantity": 1}, {"type_id": 486, "flag": "HiSlot1", "quantity": 1},
			{"type_id": 439, "flag": "MedSlot0", "quantity": 1}, {"type_id": 2046, "flag": "LoSlot0", "quantity": 1},
			{"type_id": 34, "flag": "Cargo", "quantity": 500}
		]
	}`)}, write.ToolFittingSave, write.CapFittings)
}

// refusedUnresolved fails unless the call named these names as unknown and neither ESI nor the audit log saw a write.
func refusedUnresolved(t *testing.T, world *pilotESI, tools pilotTools, err error, names ...string) {
	t.Helper()
	unresolved, named := errors.AsType[UnresolvedError](err)
	if !named || !slices.Equal(unresolved.Names, names) {
		t.Fatalf("unresolved %v from %v, want %v", unresolved.Names, err, names)
	}
	if len(world.written()) != 0 || len(tools.box.rows) != 0 || len(tools.box.tokens) != 0 {
		t.Fatalf("a refused write left a trace: %+v %+v %+v", world.written(), tools.box.rows, tools.box.tokens)
	}
}

func TestAFittingWithAHullOrAModuleThatIsNoItemSavesNothing(t *testing.T) {
	t.Parallel()
	world := &pilotESI{told: map[string]any{postFittings: map[string]any{fFittingID: 9001}}}
	tools, ctx := world.signIn(t)
	fit := brawlerFit()
	fit.Ship = shortJita44
	_, err := tools.FittingSave(ctx, fit)
	refusedUnresolved(t, world, tools, err, shortJita44)
	fit = brawlerFit()
	fit.Modules = append(fit.Modules, fittingModule{Name: "Amarr 8"}, fittingModule{Name: overviewSystemName})
	_, err = tools.FittingSave(ctx, fit)
	refusedUnresolved(t, world, tools, err, "Amarr 8", overviewSystemName)
}

func TestAMailWindowForAGroupCarriesTheCorporationBesideTheCharacters(t *testing.T) {
	t.Parallel()
	world := &pilotESI{told: map[string]any{postNewMail: nil}, people: pilotPeople()}
	tools, ctx := world.signIn(t)
	mail := MailComposeIn{To: []string{oldRival}, ToGroup: " fixture industries", Subject: "Roam tonight", Body: "Undock at 19:00."}
	got, err := tools.MailCompose(ctx, mail)
	preview := previewOf(t, got, err)
	wantJSON(t, preview.willDo, `{
		"action": "Open a pre-filled mail compose window in the game client", "character": "Fixture Pilot",
		"to": ["Old Rival"], "to_group": "Fixture Industries (corporation)",
		"subject": "Roam tonight", "body": "Undock at 19:00.",
		"note": "The player still has to press Send. This does not send a mail."
	}`)
	mail.ConfirmToken = preview.token
	got, err = tools.MailCompose(ctx, mail)
	if answer := answered(t, got, err); answer[fStatus] != vDone || answer["opened"] != "compose window" {
		t.Fatalf("%+v", answer)
	}
	wroteOnce(t, world, tools, esiWrite{call: postNewMail, body: jsonOf(t, `{
		"recipients": [2112000002], "to_corp_or_alliance_id": 98000001, "subject": "Roam tonight", "body": "Undock at 19:00."
	}`)}, write.ToolMailCompose, write.CapOpenWindow)
}

func TestAMailGroupThatIsACharacterOrNobodyOpensNoWindow(t *testing.T) {
	t.Parallel()
	world := &pilotESI{told: map[string]any{postNewMail: nil}, people: pilotPeople()}
	tools, ctx := world.signIn(t)
	for _, group := range []string{oldRival, "Nobody Home Inc."} {
		_, err := tools.MailCompose(ctx, MailComposeIn{To: []string{oldRival}, ToGroup: group, Subject: "s", Body: "b"})
		refusedUnresolved(t, world, tools, err, group)
	}
}

type waypointCase struct {
	in      UISetWaypointIn
	willDo  string
	query   string
	setTo   string
	scripts map[string]any
}

func waypointCases() map[string]waypointCase {
	yes, no := true, false

	return map[string]waypointCase{
		"a system replaces the route and is the final stop": {
			in: UISetWaypointIn{Destination: amarrSystem},
			willDo: `{"action": "Set an autopilot waypoint in the game client", "character": "Fixture Pilot",
				"destination": "Amarr (solar system)", "clears_existing_route": true, "position": "final stop"}`,
			query: "add_to_beginning=false&clear_other_waypoints=true&destination_id=30002187", setTo: amarrSystem,
		},
		"a hub's short name is its station, put first on the route that is kept": {
			in: UISetWaypointIn{Destination: shortJita44, AddToBeginning: &yes, ClearOtherWaypoints: &no},
			willDo: `{"action": "Set an autopilot waypoint in the game client", "character": "Fixture Pilot",
				"destination": "Jita IV - Moon 4 - Caldari Navy Assembly Plant (station)", "clears_existing_route": false, "position": "next hop"}`,
			query: "add_to_beginning=true&clear_other_waypoints=false&destination_id=60003760", setTo: jita44Name,
		},
		"a player structure is found by the character's own search": {
			in:      UISetWaypointIn{Destination: "Fixture Citadel"},
			scripts: map[string]any{searchPath: map[string]any{fStructure: []int{1_030_000_000_001}}},
			willDo: `{"action": "Set an autopilot waypoint in the game client", "character": "Fixture Pilot",
				"destination": "Jita - Fixture Citadel (structure)", "clears_existing_route": true, "position": "final stop"}`,
			query: "add_to_beginning=false&clear_other_waypoints=true&destination_id=1030000000001", setTo: citadelName,
		},
	}
}

func TestAWaypointIsPreviewedThenSetWithItsPlaceOnTheRoute(t *testing.T) {
	t.Parallel()
	for name, tc := range waypointCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := &pilotESI{told: map[string]any{postWaypoint: nil}}
			maps.Copy(world.told, tc.scripts)
			tools, ctx := world.signIn(t)
			got, err := tools.UISetWaypoint(ctx, tc.in)
			preview := previewOf(t, got, err)
			wantJSON(t, preview.willDo, tc.willDo)
			tc.in.ConfirmToken = preview.token
			got, err = tools.UISetWaypoint(ctx, tc.in)
			if answer := answered(t, got, err); answer[fStatus] != vDone || answer["waypoint_set_to"] != tc.setTo {
				t.Fatalf("%+v", answer)
			}
			wroteOnce(t, world, tools, esiWrite{call: postWaypoint, query: tc.query}, write.ToolUISetWaypoint, write.CapWaypoint)
		})
	}
}

func TestAWaypointToAPlaceNobodyKnowsSetsNothing(t *testing.T) {
	t.Parallel()
	world := &pilotESI{told: map[string]any{postWaypoint: nil, searchPath: map[string]any{}}}
	tools, ctx := world.signIn(t)
	_, err := tools.UISetWaypoint(ctx, UISetWaypointIn{Destination: "Nowhere"})
	refusedUnresolved(t, world, tools, err, "Nowhere")
}

type windowCase struct {
	in     UIOpenWindowIn
	willDo string
	call   string
	query  string
	opened string
}

func windowCases() map[string]windowCase {
	return map[string]windowCase{
		"the market of an item": {
			in:     UIOpenWindowIn{Window: windowMarket, Target: "tritanium"},
			willDo: `{"action": "Open the market window in the game client", "character": "Fixture Pilot", "target": "Tritanium (item type)"}`,
			call:   postMarket, query: "type_id=34", opened: "Tritanium (item type)",
		},
		"the info of a hub by its short name, though a character carries it too": {
			in: UIOpenWindowIn{Window: windowInfo, Target: shortJita44},
			willDo: `{"action": "Open the info window in the game client", "character": "Fixture Pilot",
				"target": "Jita IV - Moon 4 - Caldari Navy Assembly Plant (station)",
				"ambiguous_name": "\"Jita 4-4\" is the station Jita IV - Moon 4 - Caldari Navy Assembly Plant (#60003760) and also a character (#91064360) — this opens the first. Cancel and use eve_universe_search if the other one was meant."}`,
			call: postInformation, query: "target_id=60003760", opened: "Jita IV - Moon 4 - Caldari Navy Assembly Plant (station)",
		},
		"the info of a numeric id, named": {
			in:     UIOpenWindowIn{Window: windowInfo, Target: " 587 "},
			willDo: `{"action": "Open the info window in the game client", "character": "Fixture Pilot", "target": "Rifter"}`,
			call:   postInformation, query: "target_id=587", opened: rifter,
		},
		"a contract by its number": {
			in:     UIOpenWindowIn{Window: windowContract, Target: "12345"},
			willDo: `{"action": "Open the contract window in the game client", "character": "Fixture Pilot", "target": "contract #12345"}`,
			call:   postContract, query: "contract_id=12345", opened: "contract #12345",
		},
	}
}

func TestAGameWindowIsPreviewedThenOpenedOnItsTarget(t *testing.T) {
	t.Parallel()
	for name, tc := range windowCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := &pilotESI{told: map[string]any{tc.call: nil}}
			tools, ctx := world.signIn(t)
			got, err := tools.UIOpenWindow(ctx, tc.in)
			preview := previewOf(t, got, err)
			wantJSON(t, preview.willDo, tc.willDo)
			tc.in.ConfirmToken = preview.token
			got, err = tools.UIOpenWindow(ctx, tc.in)
			if answer := answered(t, got, err); answer[fStatus] != vDone || answer["opened"] != tc.opened {
				t.Fatalf("%+v", answer)
			}
			wroteOnce(t, world, tools, esiWrite{call: tc.call, query: tc.query}, write.ToolUIOpenWindow, write.CapOpenWindow)
		})
	}
}

func TestAWindowOnATargetThatFitsItNotOpensNothing(t *testing.T) {
	t.Parallel()
	world := &pilotESI{told: map[string]any{postMarket: nil, postInformation: nil, postContract: nil}}
	tools, ctx := world.signIn(t)
	_, err := tools.UIOpenWindow(ctx, UIOpenWindowIn{Window: windowMarket, Target: overviewSystemName})
	refusedUnresolved(t, world, tools, err, overviewSystemName)
	_, err = tools.UIOpenWindow(ctx, UIOpenWindowIn{Window: windowInfo, Target: "Nobody Home"})
	refusedUnresolved(t, world, tools, err, "Nobody Home")
	_, err = tools.UIOpenWindow(ctx, UIOpenWindowIn{Window: windowContract, Target: "the big one"})
	if _, invalid := errors.AsType[ValidationError](err); !invalid || len(world.written()) != 0 {
		t.Fatalf("a contract without a number: %v, wrote %+v", err, world.written())
	}
}
