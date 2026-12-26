package esitest

import nhttp "net/http"

const (
	CompatDate = "2026-08-18"

	SourceRecorded = "recorded"
	SourceOpenAPI  = "openapi"

	PublicCharacterID  = 196379789
	FixtureCharacterID = 2112000001
	FixtureStructureID = 1_030_000_000_001
	JitaSystem         = 30000142
	AmarrSystem        = 30002187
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

	queryPage   = "page"
	queryTypeID = "type_id"

	fieldName  = "name"
	fieldError = "error"

	statusForbidden    = 403
	statusErrorLimited = 420
)

type Spec struct {
	Method string
	Path   string
	Query  map[string]string
	Body   any
	Auth   bool
	Status int
	// Snapshot marks a moment of live data that tests describe by its numbers.
	// Update records it once and keeps it; delete the file to record it again.
	Snapshot bool
}

func Catalog() []Spec {
	wallet := Path("characters", id(FixtureCharacterID), "wallet")
	assets := Path("characters", id(FixtureCharacterID), "assets")
	mail := Path("characters", id(FixtureCharacterID), "mail")

	return []Spec{
		{Method: nhttp.MethodGet, Path: "/status"},
		{Method: nhttp.MethodGet, Path: Path("characters", id(PublicCharacterID))},
		{Method: nhttp.MethodGet, Path: wallet, Auth: true},
		{Method: nhttp.MethodGet, Path: assets, Query: map[string]string{queryPage: "1"}, Auth: true},
		{Method: nhttp.MethodGet, Path: assets, Query: map[string]string{queryPage: "2"}, Auth: true},
		{Method: nhttp.MethodGet, Path: mail, Auth: true},
		{Method: nhttp.MethodGet, Path: Path("characters", id(FixtureCharacterID), "orders"), Auth: true},
		{Method: nhttp.MethodGet, Path: Path("universe", "structures", id(FixtureStructureID)), Auth: true},
		{Method: nhttp.MethodPost, Path: "/universe/names", Body: []int{
			TritaniumType, JitaSystem,
			JitaStation, AmarrStation, DodixieStation, RensStation, HekStation, JitaMoon5Station, JitaParagonStation,
			ForgeRegion, DomainRegion, SinqLaisonRegion, HeimatarRegion, MetropolisRegion, DelveRegion,
		}},
		{Method: nhttp.MethodPost, Path: "/universe/ids", Body: []string{
			"Jita", "Amarr", "Tritanium", "Rifter", "Drake",
			"Spaceship Command", "Thanatos", "Shield Boost Amplifier I Blueprint", "Capsule",
			"PLEX", "Domain", "The Forge", "Delve",
			// Characters carry the short names of two hub stations.
			"Jita 4-4", "Amarr 8",
		}},
		{Method: nhttp.MethodGet, Path: "/markets/prices"},
		{Method: nhttp.MethodPost, Path: Path("route", id(JitaSystem), id(AmarrSystem)), Body: map[string]any{"preference": "Shorter"}},
		{Method: nhttp.MethodGet, Path: Path("characters", id(errorCharacterID), "wallet"), Status: statusForbidden},
		{Method: nhttp.MethodGet, Path: Path("characters", id(errorCharacterID), "assets"), Status: statusErrorLimited},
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
	}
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
