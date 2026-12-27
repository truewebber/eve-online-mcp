package eve

import (
	"context"
	"fmt"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	fHub        = "hub"
	hubJita     = "jita"
	kindStation = "station"

	stationJita44      = 60003760
	stationAmarr8      = 60008494
	stationDodixie920  = 60011866
	stationRens68      = 60004588
	stationHek812      = 60005686
	systemJita         = 30000142
	systemAmarr        = 30002187
	systemDodixie      = 30002659
	systemRens         = 30002510
	systemHek          = 30002053
	regionTheForge     = 10000002
	regionDomainID     = 10000043
	regionSinqLaisonID = 10000032
	regionHeimatarID   = 10000030
	regionMetropolisID = 10000042
)

// tradeHub is an NPC station most of a region's trade goes through.
type tradeHub struct {
	Key       string // the value of the hub parameter
	ShortName string
	StationID int
	SystemID  int
	RegionID  int
}

// tradeHubs holds ids and short names only: station and region names are read from ESI, because CCP renames them.
func tradeHubs() []tradeHub {
	return []tradeHub{
		{Key: hubJita, ShortName: "Jita 4-4", StationID: stationJita44, SystemID: systemJita, RegionID: regionTheForge},
		{Key: "amarr", ShortName: "Amarr 8", StationID: stationAmarr8, SystemID: systemAmarr, RegionID: regionDomainID},
		{Key: "dodixie", ShortName: "Dodixie 9-20", StationID: stationDodixie920, SystemID: systemDodixie, RegionID: regionSinqLaisonID},
		{Key: "rens", ShortName: "Rens 6-8", StationID: stationRens68, SystemID: systemRens, RegionID: regionHeimatarID},
		{Key: "hek", ShortName: "Hek 8-12", StationID: stationHek812, SystemID: systemHek, RegionID: regionMetropolisID},
	}
}

func hubKeys() []string {
	hubs := tradeHubs()
	keys := make([]string, 0, len(hubs))
	for _, hub := range hubs {
		keys = append(keys, hub.Key)
	}

	return keys
}

func hubByKey(key string) (tradeHub, bool) {
	for _, hub := range tradeHubs() {
		if hub.Key == key {
			return hub, true
		}
	}

	return tradeHub{}, false
}

func hubOfRegion(regionID int) (tradeHub, bool) {
	for _, hub := range tradeHubs() {
		if hub.RegionID == regionID {
			return hub, true
		}
	}

	return tradeHub{}, false
}

// hubStation is a hub with the station's current name from ESI.
type hubStation struct {
	Hub  tradeHub
	Name string
}

// namedHub finds the hub that a free-text station name means: its short name, or its full name as ESI gives it now.
type namedHubSearch struct {
	station hubStation
	found   bool
}

func namedHub(ctx context.Context, a *session.Session, text string) (namedHubSearch, error) {
	wanted := strings.TrimSpace(text)
	if wanted == "" {
		return namedHubSearch{}, nil
	}
	hubs := tradeHubs()
	ids := make([]int, 0, len(hubs))
	for _, hub := range hubs {
		ids = append(ids, hub.StationID)
	}
	names, err := a.Resolver.Names(ctx, ids, nil)
	if err != nil {
		return namedHubSearch{}, wrap("namedHub", err)
	}
	for _, hub := range hubs {
		if strings.EqualFold(wanted, hub.ShortName) || strings.EqualFold(wanted, names[hub.StationID]) {
			return namedHubSearch{station: hubStation{Hub: hub, Name: names[hub.StationID]}, found: true}, nil
		}
	}

	return namedHubSearch{}, nil
}

// hubNameAlsoMeans says what else carries the name a hub was found by; characters are called "Jita 4-4" too.
func hubNameAlsoMeans(text string, hub hubStation, same esi.NameResolution) string {
	if same.Chosen == nil {
		return ""
	}
	others := make([]string, 0, len(same.Alternatives)+1)
	for _, match := range append([]esi.NameMatch{*same.Chosen}, same.Alternatives...) {
		if match.ID != hub.Hub.StationID {
			others = append(others, fmt.Sprintf("a %s (#%d)", match.Kind, match.ID))
		}
	}
	if len(others) == 0 {
		return ""
	}

	return fmt.Sprintf("%q is the %s %s (#%d) and also %s", strings.TrimSpace(text), kindStation, hub.Name, hub.Hub.StationID, strings.Join(others, ", "))
}
