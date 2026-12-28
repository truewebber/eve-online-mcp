package eve

import (
	nhttp "net/http"
	"slices"
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	jitaMoon5Name   = "Jita IV - Moon 5 - Caldari Navy Assembly Plant"
	shortJita44     = "Jita 4-4"
	corpOfPlayers   = 98000001
	corpOfficeItem  = 1_040_000_000_001
	corpOfficeAmarr = 1_040_000_000_002
	corpOfficeMoon5 = 1_040_000_000_003
	fResults        = "results"
	carelessly      = "written carelessly"
	keyLocationID   = "location_id"
)

type locationFilter struct {
	name     string
	location string
	want     []string
}

// What the fixture hangars hold: Jita 4-4, the station next door, the Amarr hub and a citadel in Jita.
func locationFilters() []locationFilter {
	return []locationFilter{
		{name: "the short name is that one station", location: shortJita44, want: []string{pricedAtJita}},
		{name: carelessly, location: "  jita 4-4 ", want: []string{pricedAtJita}},
		{name: "the full name in any case is that one station", location: strings.ToUpper(pricedAtJita), want: []string{pricedAtJita}},
		{name: "another hub", location: shortAmarr8, want: []string{pricedAtAmarr}},
		{name: "a hub where nothing is kept is an empty list, not every location", location: "Dodixie 9-20"},
		{name: "a bare system name is still a substring", location: "Jita", want: []string{citadelName, pricedAtJita, jitaMoon5Name}},
		{name: "a part of a station name is still a substring", location: "Jita IV - Moon", want: []string{pricedAtJita, jitaMoon5Name}},
		{name: "a look-alike of a short name matches nothing", location: "Jita 4-5"},
		{name: "no filter", want: []string{pricedAtAmarr, citadelName, pricedAtJita, jitaMoon5Name}},
	}
}

func shownLocations(t *testing.T, got any) []string {
	t.Helper()
	rows := j.Maps(asMap(t, got)[fLocations])
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, j.Str(row[fLocation]))
	}
	slices.Sort(names)

	return names
}

func TestAssetsListFiltersByAHubStationOrByAPartOfTheName(t *testing.T) {
	t.Parallel()
	for _, c := range locationFilters() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := eveAssetsList(t.Context(), fixtureSession(t), AssetsListIn{Location: c.location})
			if err != nil {
				t.Fatal(err)
			}
			if names := shownLocations(t, got); !slices.Equal(names, c.want) {
				t.Fatalf("location %q shows %q, want %q", c.location, names, c.want)
			}
		})
	}
}

// Corporation assets need a director's token, so they cannot be recorded. The corporation
// rents offices at Jita 4-4, next door and at the Amarr hub, with Tritanium in each.
func corporationSession(t *testing.T) *actor {
	t.Helper()
	office := func(itemID, stationID int) []map[string]any {
		return []map[string]any{
			{"item_id": itemID, "type_id": 27, keyLocationID: stationID, "location_type": "station", "location_flag": "OfficeFolder", "quantity": 1, "is_singleton": true},
			{"item_id": itemID + 100, "type_id": esitest.TritaniumType, keyLocationID: itemID, "location_type": "item", "location_flag": "CorpSAG1", "quantity": 1000, "is_singleton": false},
		}
	}
	answers := map[string]any{
		"/characters/2112000001":           map[string]any{fName: fixturePilotName, "corporation_id": corpOfPlayers},
		"/corporations/98000001":           map[string]any{fName: "Fixture Industries", "ticker": "FIXI", "ceo_id": esitest.FixtureCharacterID, "member_count": 3},
		"/characters/2112000001/roles":     map[string]any{"roles": []string{roleDirector}},
		"/corporations/98000001/divisions": map[string]any{},
		"/corporations/98000001/assets": slices.Concat(
			office(corpOfficeItem, esitest.JitaStation),
			office(corpOfficeAmarr, esitest.AmarrStation),
			office(corpOfficeMoon5, esitest.JitaMoon5Station),
		),
	}

	return sessionOver(t, &esitest.Scripted{
		Inner: fixtureTransport(t),
		Answer: func(req *nhttp.Request) (any, bool) {
			body, ok := answers[req.URL.Path]

			return body, ok && req.Method == nhttp.MethodGet
		},
	})
}

func TestCorpAssetsListFiltersByAHubStationOrByAPartOfTheName(t *testing.T) {
	t.Parallel()
	for _, c := range []locationFilter{
		{name: "the short name is that one station", location: shortJita44, want: []string{pricedAtJita}},
		{name: carelessly, location: " JITA 4-4", want: []string{pricedAtJita}},
		{name: "the full name is that one station", location: pricedAtAmarr, want: []string{pricedAtAmarr}},
		{name: "a hub without an office is an empty list", location: "Hek 8-12"},
		{name: "a bare system name is still a substring", location: hubJita, want: []string{pricedAtJita, jitaMoon5Name}},
		{name: "no filter", want: []string{pricedAtAmarr, pricedAtJita, jitaMoon5Name}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := eveCorpAssetsList(t.Context(), corporationSession(t), CorpAssetsListIn{Location: c.location})
			if err != nil {
				t.Fatal(err)
			}
			if names := shownLocations(t, got); !slices.Equal(names, c.want) {
				t.Fatalf("location %q shows %q, want %q", c.location, names, c.want)
			}
		})
	}
}

// The character search needs a token, so it cannot be recorded. ESI matches on prefix:
// nothing is named "Jita 4-4", and "Jita " is the first prefix that finds stations of the system.
// One of them has a shorter name than Jita 4-4, so the usual order would put it first.
func searchSession(t *testing.T) *actor {
	t.Helper()

	return sessionOver(t, &esitest.Scripted{
		Inner: fixtureTransport(t),
		Answer: func(req *nhttp.Request) (any, bool) {
			if req.URL.Path != "/characters/2112000001/search" {
				return nil, false
			}
			query := req.URL.Query()
			found := map[string]any{}
			// ESI finds the stations by any prefix of "Jita " that the tool tries.
			tried := strings.ToLower(query.Get("search"))
			if !strings.HasPrefix("jita ", tried) || query.Get(fStrict) == "true" { //nolint:gocritic // the text ESI was given is the prefix here.
				return found, true
			}
			known := map[string][]int{
				"solar_system": {esitest.JitaSystem},
				kindStation:    {esitest.JitaMoon5Station, esitest.JitaParagonStation, esitest.JitaStation},
			}
			for category := range strings.SplitSeq(query.Get(fieldCategories), ",") {
				if ids, has := known[category]; has {
					found[category] = ids
				}
			}

			return found, true
		},
	})
}

type hubSearch struct {
	name       string
	in         UniverseSearchIn
	stations   []int
	total      int
	noStations bool
	// The query is not a hub's name: the result says nothing about a trade hub.
	notAHub bool
}

func hubSearches() []hubSearch {
	return []hubSearch{
		{
			name:     "ESI found the hub among others on a shorter prefix: it leads and is not listed twice",
			in:       UniverseSearchIn{Query: shortJita44},
			stations: []int{esitest.JitaStation, esitest.JitaParagonStation, esitest.JitaMoon5Station}, total: 3,
		},
		{
			name:     carelessly,
			in:       UniverseSearchIn{Query: " jita 4-4 "},
			stations: []int{esitest.JitaStation, esitest.JitaParagonStation, esitest.JitaMoon5Station}, total: 3,
		},
		{
			name:     "one row asked: the hub is that row, and the total still counts the rest",
			in:       UniverseSearchIn{Query: shortJita44, Limit: 1},
			stations: []int{esitest.JitaStation}, total: 3,
		},
		{
			name:     "strict: ESI knows nothing by that name, the hub is the only station",
			in:       UniverseSearchIn{Query: shortJita44, Strict: new(true)},
			stations: []int{esitest.JitaStation}, total: 1,
		},
		{
			name:     "ESI found no station at all",
			in:       UniverseSearchIn{Query: shortAmarr8},
			stations: []int{esitest.AmarrStation}, total: 1,
		},
		{
			name: "stations were not asked for",
			in:   UniverseSearchIn{Query: shortJita44, Categories: "solar_system,character"}, noStations: true,
		},
		{
			// Shorter names lead: that is how every category is ordered.
			name:     "a system name is not a hub: the usual order stands",
			in:       UniverseSearchIn{Query: "Jita"},
			stations: []int{esitest.JitaParagonStation, esitest.JitaStation, esitest.JitaMoon5Station}, total: 3, notAHub: true,
		},
	}
}

func TestSearchListsTheHubStationFirstAmongStations(t *testing.T) {
	t.Parallel()
	for _, c := range hubSearches() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := eveUniverseSearch(t.Context(), searchSession(t), c.in)
			if err != nil {
				t.Fatal(err)
			}
			out := asMap(t, got)
			section, has := out[kindStation]
			if said := strings.Contains(j.Str(out[fNote]), "trade hub station"); said == (c.notAHub || c.noStations) {
				t.Fatalf("note %q", out[fNote])
			}
			if c.noStations {
				if has {
					t.Fatalf("stations %+v", section)
				}

				return
			}
			var ids []int
			for _, row := range j.Maps(asMap(t, section)[fResults]) {
				ids = append(ids, j.Int(row["id"]))
			}
			if !slices.Equal(ids, c.stations) || j.Int(asMap(t, section)[fTotal]) != c.total {
				t.Fatalf("stations %v total %v, want %v total %d", ids, asMap(t, section)[fTotal], c.stations, c.total)
			}
		})
	}
}
