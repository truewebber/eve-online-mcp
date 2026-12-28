package tests

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	jita44Short   = "Jita 4-4"
	jita44Full    = "Jita IV - Moon 4 - Caldari Navy Assembly Plant"
	amarr8Full    = "Amarr VIII (Oris) - Emperor Family Academy"
	waypointPath  = "/ui/autopilot/waypoint"
	showInfoPath  = "/ui/openwindow/information"
	newMailPath   = "/ui/openwindow/newmail"
	contactsPath  = "/characters/2112000001/contacts"
	searchPath    = "/characters/2112000001/search"
	argHub        = "hub"
	argTarget     = "target"
	argWindow     = "window"
	argRegion     = "region"
	tritanium     = "Tritanium"
	needsConfirm  = "confirmation_required"
	kindCharacter = "character"
	keyWillDo     = "will_do"
	keyPricedAt   = "priced_at"
	keyResults    = "results"
	keyLocations  = "locations"
	keyLocationID = "location_id"
	// Characters that carry the short names of two hub stations, as recorded from /universe/ids.
	characterJita44 = 91064360
	characterAmarr8 = 2123761320
)

func call(t *testing.T, e *env, tool string, args map[string]any) map[string]any {
	t.Helper()
	res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}

	return parseTool(t, res)
}

func sentTo(e *env, path string) []sentRequest {
	var out []sentRequest
	for _, req := range e.sent.requests() {
		if req.Method == methodPOST && req.Path == path {
			out = append(out, req)
		}
	}

	return out
}

type confirmedWrite struct {
	willDo map[string]any
	sent   sentRequest
}

// confirm walks the cycle of a changing tool: the preview sends nothing to path, the confirmed call sends one request.
func confirm(t *testing.T, e *env, tool string, args map[string]any, path string) confirmedWrite {
	t.Helper()
	before := len(sentTo(e, path))
	preview := call(t, e, tool, args)
	token := j.Str(preview["confirm_token"])
	if j.Str(preview["status"]) != needsConfirm || token == "" {
		t.Fatalf("no preview: %+v", preview)
	}
	if len(sentTo(e, path)) != before {
		t.Fatalf("the preview already sent a request to %s", path)
	}
	confirmed := map[string]any{"confirm_token": token}
	maps.Copy(confirmed, args)
	if done := call(t, e, tool, confirmed); j.Str(done["status"]) != "done" {
		t.Fatalf("not done: %+v", done)
	}
	sent := sentTo(e, path)
	if len(sent) != before+1 {
		t.Fatalf("%d requests to %s after confirming, want %d", len(sent), path, before+1)
	}

	return confirmedWrite{willDo: j.Map(preview[keyWillDo]), sent: sent[before]}
}

type waypointCase struct {
	destination string
	preview     string
	id          int
}

func TestWaypointTakesAHubStationByTheNamePlayersUse(t *testing.T) {
	t.Parallel()
	e := openEnvTold(t, map[string]any{"POST " + waypointPath: nil})
	for _, c := range []waypointCase{
		{destination: jita44Short, preview: jita44Full + " (station)", id: esitest.JitaStation},
		{destination: "jita 4-4", preview: jita44Full + " (station)", id: esitest.JitaStation},
		{destination: "  JITA 4-4 ", preview: jita44Full + " (station)", id: esitest.JitaStation},
		{destination: "Amarr 8", preview: amarr8Full + " (station)", id: esitest.AmarrStation},
		{destination: amarr8Full, preview: amarr8Full + " (station)", id: esitest.AmarrStation},
		{destination: strings.ToLower(amarr8Full), preview: amarr8Full + " (station)", id: esitest.AmarrStation},
		{destination: "Hek 8-12", preview: "Hek VIII - Moon 12 - Boundless Creation Factory (station)", id: esitest.HekStation},
		// A bare system name is still the system.
		{destination: "Amarr", preview: "Amarr (solar system)", id: esitest.AmarrSystem},
		{destination: "Jita", preview: "Jita (solar system)", id: esitest.JitaSystem},
	} {
		got := confirm(t, e, "eve_ui_set_waypoint", map[string]any{"destination": c.destination}, waypointPath)
		if j.Str(got.willDo["destination"]) != c.preview {
			t.Fatalf("%q previews as %v, want %q", c.destination, got.willDo["destination"], c.preview)
		}
		if _, ambiguous := got.willDo["ambiguous_name"]; ambiguous {
			t.Fatalf("%q: %v", c.destination, got.willDo["ambiguous_name"])
		}
		if got.sent.Query.Get("destination_id") != strconv.Itoa(c.id) {
			t.Fatalf("%q routes to %q, want %d", c.destination, got.sent.Query.Get("destination_id"), c.id)
		}
	}
}

func TestWaypointDoesNotGuessAStationFromALookAlikeName(t *testing.T) {
	t.Parallel()
	e := openEnvTold(t, map[string]any{"GET " + searchPath: json.RawMessage(`{}`)})
	for _, name := range []string{"Jita 4-5", "Jita 4 4", "Amarr 9", "Perimeter 4-4"} {
		res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: "eve_ui_set_waypoint", Arguments: map[string]any{"destination": name}})
		if err != nil {
			t.Fatal(err)
		}
		if text := toolText(res); strings.Contains(text, "confirm_token") || !strings.Contains(text, name) {
			t.Fatalf("%q: %s", name, text)
		}
	}
	if sent := sentTo(e, waypointPath); len(sent) != 0 {
		t.Fatalf("%+v", sent)
	}
}

func TestShowInfoOpensTheHubStationAndSaysACharacterSharesTheName(t *testing.T) {
	t.Parallel()
	e := openEnvTold(t, map[string]any{"POST " + showInfoPath: nil})
	got := confirm(t, e, "eve_ui_open_window", map[string]any{argWindow: "info", argTarget: jita44Short}, showInfoPath)
	if j.Str(got.willDo[argTarget]) != jita44Full+" (station)" {
		t.Fatalf("target %v", got.willDo["target"])
	}
	ambiguous := j.Str(got.willDo["ambiguous_name"])
	if !strings.Contains(ambiguous, "a character") || !strings.Contains(ambiguous, strconv.Itoa(characterJita44)) {
		t.Fatalf("ambiguous_name %q", ambiguous)
	}
	if got.sent.Query.Get("target_id") != strconv.Itoa(esitest.JitaStation) {
		t.Fatalf("opened %q", got.sent.Query.Get("target_id"))
	}
	// A hub nobody is named after has nothing to warn about.
	hek := confirm(t, e, "eve_ui_open_window", map[string]any{argWindow: "info", argTarget: "hek 8-12"}, showInfoPath)
	if _, has := hek.willDo["ambiguous_name"]; has || hek.sent.Query.Get("target_id") != strconv.Itoa(esitest.HekStation) {
		t.Fatalf("%+v sent %v", hek.willDo, hek.sent.Query)
	}
}

// The market window shows an item type; a station's short name is not one.
func TestMarketWindowDoesNotTakeAStationName(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "eve_ui_open_window", Arguments: map[string]any{argWindow: "market", argTarget: jita44Short},
	})
	if err != nil {
		t.Fatal(err)
	}
	if text := toolText(res); strings.Contains(text, "confirm_token") || strings.Contains(text, jita44Full) {
		t.Fatalf("%s", text)
	}
}

func TestSearchPutsTheHubStationFirst(t *testing.T) {
	t.Parallel()
	e := openEnvTold(t, map[string]any{"GET " + searchPath: json.RawMessage(`{}`)})
	got := call(t, e, "eve_universe_search", map[string]any{"query": jita44Short})
	stations := j.Maps(j.Map(got["station"])[keyResults])
	if len(stations) == 0 || j.Int(stations[0]["id"]) != esitest.JitaStation || j.Str(stations[0]["name"]) != jita44Full {
		t.Fatalf("stations %+v", got["station"])
	}
	if !strings.Contains(j.Str(got["note"]), jita44Full) {
		t.Fatalf("note %v", got["note"])
	}
	// Asked for characters only, the name is the character's business.
	people := call(t, e, "eve_universe_search", map[string]any{"query": jita44Short, "categories": kindCharacter})
	if _, has := people["station"]; has {
		t.Fatalf("a station among characters: %+v", people)
	}
}

// The fixture character keeps stock at Jita 4-4, at the station next door, at the Amarr hub
// and in a citadel in Jita.
func TestAssetsAtAHubStationByItsShortName(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	got := call(t, e, "eve_assets_list", map[string]any{"location": jita44Short, "response_format": "detailed"})
	places := j.Maps(got[keyLocations])
	if len(places) != 1 || j.Int(places[0][keyLocationID]) != esitest.JitaStation || j.Str(places[0]["location"]) != jita44Full {
		t.Fatalf("locations %+v", got[keyLocations])
	}
	if j.Int(got["total_locations"]) != 4 || j.Int(got["matching_locations"]) != 1 {
		t.Fatalf("total %v matching %v", got["total_locations"], got["matching_locations"])
	}
}

func TestMailAndContactsTakeTheShortNamesAsCharacters(t *testing.T) {
	t.Parallel()
	e := openEnvTold(t, map[string]any{"GET " + contactsPath: json.RawMessage(`[]`), "POST " + contactsPath: json.RawMessage(`[2123761320]`)})
	mail := confirm(t, e, "eve_mail_compose", map[string]any{"to": []string{jita44Short}, "subject": "hello", "body": "o7"}, newMailPath)
	if to := j.Slice(mail.willDo["to"]); len(to) != 1 || !strings.Contains(j.Str(to[0]), jita44Short) || strings.Contains(j.Str(to[0]), jita44Full) {
		t.Fatalf("to %+v", mail.willDo["to"])
	}
	if !strings.Contains(mail.sent.Body, strconv.Itoa(characterJita44)) || strings.Contains(mail.sent.Body, strconv.Itoa(esitest.JitaStation)) {
		t.Fatalf("recipients %s", mail.sent.Body)
	}
	contact := confirm(t, e, "eve_contacts_set", map[string]any{"names": []string{"Amarr 8"}, "standing": 5}, contactsPath)
	if !strings.Contains(contact.sent.Body, strconv.Itoa(characterAmarr8)) || strings.Contains(contact.sent.Body, strconv.Itoa(esitest.AmarrStation)) {
		t.Fatalf("contact %s", contact.sent.Body)
	}
}

func TestMarketPriceAtAHubThroughTheServer(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	amarr := marketPrice(t, e, map[string]any{argItem: tritanium, argHub: "Amarr"})
	if j.Float(amarr["best_sell_isk"]) != 3.26 || j.Float(amarr["best_buy_isk"]) != 3.11 || j.Str(amarr[keyPricedAt]) != amarr8Full {
		t.Fatalf("%+v", amarr)
	}
	delve := marketPrice(t, e, map[string]any{argItem: tritanium, argRegion: "Delve"})
	if j.Str(delve[keyPricedAt]) != "all of Delve" || !strings.Contains(j.Str(delve["note"]), "no known trade hub") {
		t.Fatalf("%+v", delve)
	}
	for _, refused := range []refusedCall{
		{args: map[string]any{argItem: tritanium, argHub: "perimeter"}, says: "hub must be one of jita, amarr, dodixie, rens, hek"},
		{args: map[string]any{argItem: tritanium, argHub: "amarr", argRegion: "The Forge"}, says: "hub contradicts region: Amarr 8 is not in The Forge"},
	} {
		res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: toolMarket, Arguments: refused.args})
		if err != nil {
			t.Fatal(err)
		}
		if text := toolText(res); !strings.Contains(text, refused.says) || strings.Contains(text, keyPricedAt) {
			t.Fatalf("%v: %s", refused.args, text)
		}
	}
}

type refusedCall struct {
	args map[string]any
	says string
}
