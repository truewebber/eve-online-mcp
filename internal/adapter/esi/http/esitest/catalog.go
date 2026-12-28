package esitest

import (
	nhttp "net/http"
	"slices"
)

const (
	CompatDate = "2026-08-18"

	SourceRecorded = "recorded"
	SourceWritten  = "written"

	PublicCharacterID  = 196379789
	FixtureCharacterID = 2112000001
	FixtureStructureID = 1_030_000_000_001
	JitaSystem         = 30000142
	AmarrSystem        = 30002187
	DodixieSystem      = 30002659
	RensSystem         = 30002510
	HekSystem          = 30002053
	PerimeterSystem    = 30000144 // one jump from Jita
	UrlenSystem        = 30000139 // two jumps from Jita, through Perimeter
	TheraSystem        = 31000005 // wormhole space: no gate leads anywhere
	TritaniumType      = 34
	ForgeRegion        = 10000002
	DomainRegion       = 10000043
	SinqLaisonRegion   = 10000032
	HeimatarRegion     = 10000030
	MetropolisRegion   = 10000042
	DelveRegion        = 10000060 // a region with none of the five trade hubs

	// The trade hub stations: Jita 4-4, Amarr 8, Dodixie 9-20, Rens 6-8, Hek 8-12.
	JitaStation    = 60003760
	AmarrStation   = 60008494
	DodixieStation = 60011866
	RensStation    = 60004588
	HekStation     = 60005686
	// Jita IV - Moon 5 - Caldari Navy Assembly Plant: next door to Jita 4-4 and named almost like it.
	JitaMoon5Station = 60003757
	// Jita VI - Paragon Fulfillment Center: the shortest station name in Jita, so a search ranks it first.
	JitaParagonStation = 60015169

	// Two planets and a moon: /universe/names knows none of the three.
	JitaIVPlanet    = 40009082
	AmarrVIIIPlanet = 40139403
	JitaIVMoon4     = 40009087

	// What the fixture pilot owns, flies, trains and fits, and the NPC corporations he hears from.
	PyeriteType          = 35
	RifterType           = 587
	RifterBlueprintType  = 691
	MinmatarFrigateSkill = 3329
	GunnerySkill         = 3300
	IndustrySkill        = 3380
	DamageControlType    = 2046
	AutoCannonType       = 486 // 200mm AutoCannon I
	AfterburnerType      = 439 // 1MN Afterburner I
	CONCORDCorp          = 1000125
	CaldariNavyCorp      = 1000035
	// The office a corporation rents at a station: ESI lists it as the item its hangars sit in.
	OfficeType = 27
	// Caldari Provisions, the NPC corporation the fixture pilot is a member of.
	PilotCorp = 1000009

	// PLEX trades only in a region of its own.
	PLEXType   = 44992
	PLEXRegion = 19000001

	// Items whose order book in The Forge is recorded, one per market state.
	DrakeType             = 24698 // the structure next door outbids the station
	SpaceshipCommandType  = 3327  // sold at Jita 4-4, bought only elsewhere
	ThanatosType          = 23911 // bought at Jita 4-4, sold only elsewhere
	ShieldBoostAmpBPOType = 11562 // sold only elsewhere in the region
	CapsuleType           = 670   // never on the market

	errorCharacterID = 1

	pilotCorpCEO      = 3004073  // the NPC who heads Caldari Provisions
	frigateGroup      = 25       // the group of the Rifter
	jitaConstellation = 20000020 // Kimotoro

	queryPage   = "page"
	queryTypeID = "type_id"

	fieldName  = "name"
	fieldError = "error"

	statusErrorLimited = 420
)

type Spec struct {
	Method string
	Path   string
	Query  map[string]string
	Body   any
	// Written is a fixture written by hand in this package and never asked of ESI:
	// what only a signed-in character is told, and the errors ESI cannot be made to give.
	Written bool
	// Status is what ESI answers; 200 when left out.
	Status int
	// Snapshot marks a moment of live data that tests describe by its numbers.
	// Update records it once and keeps it; delete the file to record it again.
	Snapshot bool
}

func Catalog() []Spec {
	specs := slices.Concat(characterSpecs(), socialSpecs(), universeSpecs(), refusedSpecs(), marketSpecs())
	for _, typeID := range []int{
		TritaniumType, RifterType, CapsuleType, SpaceshipCommandType, ShieldBoostAmpBPOType, ThanatosType, DrakeType, PLEXType,
	} {
		specs = append(specs, Spec{Method: nhttp.MethodGet, Path: Path("universe", "types", id(typeID))})
	}
	for _, system := range JitaToAmarr() {
		specs = append(specs, Spec{Method: nhttp.MethodGet, Path: Path("universe", "systems", id(system))})
	}
	for _, bids := range BidSystems() {
		for _, system := range bids.Systems {
			specs = append(specs, gateRoute(system, bids.HubSystem))
		}
	}

	return specs
}

func characterSpecs() []Spec {
	wallet := Path("characters", id(FixtureCharacterID), "wallet")
	assets := Path("characters", id(FixtureCharacterID), "assets")
	mail := Path("characters", id(FixtureCharacterID), "mail")

	specs := []Spec{{Method: nhttp.MethodGet, Path: Path("characters", id(FixtureCharacterID)), Written: true}}
	for _, part := range []string{"attributes", "location", "online", "ship", "skillqueue", "skills"} {
		specs = append(specs, Spec{Method: nhttp.MethodGet, Path: Path("characters", id(FixtureCharacterID), part), Written: true})
	}

	return append(specs, []Spec{
		{Method: nhttp.MethodGet, Path: "/status"},
		{Method: nhttp.MethodGet, Path: Path("characters", id(PublicCharacterID))},
		{Method: nhttp.MethodGet, Path: wallet, Written: true},
		{Method: nhttp.MethodGet, Path: assets, Query: map[string]string{queryPage: "1"}, Written: true},
		{Method: nhttp.MethodGet, Path: assets, Query: map[string]string{queryPage: "2"}, Written: true},
		{Method: nhttp.MethodGet, Path: mail, Written: true},
		{Method: nhttp.MethodGet, Path: Path("characters", id(FixtureCharacterID), "orders"), Written: true},
		{Method: nhttp.MethodGet, Path: Path("universe", "structures", id(FixtureStructureID)), Written: true},
	}...)
}

// The pilot's calendar, what a mail of his costs to deliver, and the mail window his client opens.
func socialSpecs() []Spec {
	calendar := Path("characters", id(FixtureCharacterID), "calendar")
	event := Path("characters", id(FixtureCharacterID), "calendar", id(writtenFirstEvent))

	return []Spec{
		{Method: nhttp.MethodGet, Path: calendar, Written: true},
		{Method: nhttp.MethodGet, Path: calendar, Query: map[string]string{queryFromEvent: id(writtenLastEvent)}, Written: true},
		{Method: nhttp.MethodGet, Path: event, Written: true},
		{Method: nhttp.MethodGet, Path: Path("characters", id(FixtureCharacterID), "calendar", id(writtenFirstEvent), "attendees"), Written: true},
		{Method: nhttp.MethodPost, Path: Path("characters", id(FixtureCharacterID), "cspa"), Status: nhttp.StatusCreated, Written: true},
		{Method: nhttp.MethodPost, Path: "/ui/openwindow/newmail", Status: nhttp.StatusNoContent, Written: true},
	}
}

func universeSpecs() []Spec {
	return []Spec{
		{Method: nhttp.MethodPost, Path: "/universe/names", Body: []int{
			TritaniumType, JitaSystem,
			JitaStation, AmarrStation, DodixieStation, RensStation, HekStation, JitaMoon5Station, JitaParagonStation,
			ForgeRegion, DomainRegion, SinqLaisonRegion, HeimatarRegion, MetropolisRegion, DelveRegion,
			PyeriteType, RifterType, DrakeType, CapsuleType, ThanatosType, PLEXType,
			ShieldBoostAmpBPOType, RifterBlueprintType,
			SpaceshipCommandType, MinmatarFrigateSkill, GunnerySkill, IndustrySkill,
			DamageControlType, AutoCannonType, AfterburnerType,
			AmarrSystem, PerimeterSystem, CONCORDCorp, CaldariNavyCorp,
			OfficeType, PilotCorp, pilotCorpCEO, PublicCharacterID,
			// With Jita, the ten systems where most ships and pods died in the recorded hour of /universe/system_kills.
			30004806, 30003060, 30045353, 30001967, 30002537, 30004127, 30004702, 30000240, 30004844,
		}},
		{Method: nhttp.MethodPost, Path: "/universe/ids", Body: []string{
			"Jita", "Amarr", "Tritanium", "Rifter", "Drake",
			"Spaceship Command", "Thanatos", "Shield Boost Amplifier I Blueprint", "Capsule",
			"PLEX", "Domain", "The Forge", "Delve",
			// Characters carry the short names of two hub stations.
			"Jita 4-4", "Amarr 8",
			"Pyerite", "Rifter Blueprint", "Minmatar Frigate", "Gunnery", "Industry",
			"Damage Control I", "200mm AutoCannon I", "1MN Afterburner I",
		}},
		{Method: nhttp.MethodGet, Path: "/markets/prices"},
		{Method: nhttp.MethodGet, Path: Path("corporations", id(PilotCorp))},
		{Method: nhttp.MethodGet, Path: Path("universe", "groups", id(frigateGroup))},
		{Method: nhttp.MethodGet, Path: Path("universe", "constellations", id(jitaConstellation))},
		{Method: nhttp.MethodGet, Path: Path("universe", "planets", id(JitaIVPlanet))},
		{Method: nhttp.MethodGet, Path: Path("universe", "planets", id(AmarrVIIIPlanet))},
		{Method: nhttp.MethodGet, Path: Path("universe", "moons", id(JitaIVMoon4))},
		{Method: nhttp.MethodGet, Path: "/universe/system_kills", Snapshot: true},
		{Method: nhttp.MethodGet, Path: "/universe/system_jumps", Snapshot: true},
		{Method: nhttp.MethodPost, Path: Path("route", id(JitaSystem), id(AmarrSystem)), Body: map[string]any{"preference": "Shorter"}},
	}
}

func refusedSpecs() []Spec {
	return []Spec{
		{Method: nhttp.MethodGet, Path: Path("characters", id(errorCharacterID), "wallet"), Status: nhttp.StatusForbidden, Written: true},
		{Method: nhttp.MethodGet, Path: Path("characters", id(errorCharacterID), "assets"), Status: statusErrorLimited, Written: true},
	}
}

func marketSpecs() []Spec {
	return []Spec{
		orderBook(ForgeRegion, TritaniumType),
		orderBook(ForgeRegion, DrakeType),
		orderBook(ForgeRegion, SpaceshipCommandType),
		orderBook(ForgeRegion, ThanatosType),
		orderBook(ForgeRegion, ShieldBoostAmpBPOType),
		orderBook(ForgeRegion, CapsuleType),
		orderBook(DomainRegion, TritaniumType),
		orderBook(SinqLaisonRegion, TritaniumType),
		orderBook(HeimatarRegion, TritaniumType),
		orderBook(MetropolisRegion, TritaniumType),
		orderBook(DelveRegion, TritaniumType),
		orderBook(PLEXRegion, PLEXType),
		priceHistory(ForgeRegion, TritaniumType),
		priceHistory(PLEXRegion, PLEXType),
		gateRoute(UrlenSystem, JitaSystem),
		noGateRoute(TheraSystem, JitaSystem),
	}
}

// JitaToAmarr is the recorded shorter route between the two hubs, system by system.
func JitaToAmarr() []int {
	return []int{
		JitaSystem, 30000138, 30000132, 30000134, 30005196, 30005192, 30004083, 30004081, 30002197, 30002193, 30003491, AmarrSystem,
	}
}

// HubBids names the systems away from a hub whose buy orders in the recorded books
// have a range in jumps: whether such an order reaches the hub depends on the gate route.
type HubBids struct {
	HubSystem int
	Systems   []int
}

func BidSystems() []HubBids {
	return []HubBids{
		{HubSystem: JitaSystem, Systems: []int{PerimeterSystem, 30000135, 30000150, 30000162, 30000165}},
		{HubSystem: AmarrSystem, Systems: []int{30002211, 30002252, 30002282, 30003491}},
		{HubSystem: DodixieSystem, Systems: []int{30002639, 30002660, 30002661, 30002705, 30002710, 30002732, 30002734}},
		{HubSystem: RensSystem, Systems: []int{30002526, 30002528, 30002537}},
		{HubSystem: HekSystem, Systems: []int{30002069, 30002098, 30003390, 30003453}},
	}
}

// gateRoute is the shortest route between two systems. Gates do not move, so it is recorded once.
func gateRoute(origin, destination int) Spec {
	return Spec{
		Method:   nhttp.MethodPost,
		Path:     Path("route", id(origin), id(destination)),
		Body:     map[string]any{"preference": "Shorter"},
		Snapshot: true,
	}
}

func noGateRoute(origin, destination int) Spec {
	spec := gateRoute(origin, destination)
	spec.Status = nhttp.StatusNotFound

	return spec
}

func orderBook(regionID, typeID int) Spec {
	return Spec{
		Method:   nhttp.MethodGet,
		Path:     Path("markets", id(regionID), "orders"),
		Query:    map[string]string{queryTypeID: id(typeID), "order_type": "all", queryPage: "1"},
		Snapshot: true,
	}
}

func priceHistory(regionID, typeID int) Spec {
	return Spec{
		Method:   nhttp.MethodGet,
		Path:     Path("markets", id(regionID), "history"),
		Query:    map[string]string{queryTypeID: id(typeID)},
		Snapshot: true,
	}
}
