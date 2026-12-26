package eve

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	hubAmarr        = "amarr"
	hubDodixie      = "dodixie"
	shortAmarr8     = "Amarr 8"
	pricedAtAmarr   = "Amarr VIII (Oris) - Emperor Family Academy"
	pricedAtDodixie = "Dodixie IX - Moon 20 - Federation Navy Assembly Plant"
	pricedAtRens    = "Rens VI - Moon 8 - Brutor Tribe Treasury"
	pricedAtHek     = "Hek VIII - Moon 12 - Boundless Creation Factory"
	regionForge     = "The Forge"
	regionDelve     = "Delve"
	noKnownHub      = "no known trade hub"
)

// Tritanium in the recorded books of the five hub regions and of Delve. The numbers were
// read from the recordings: at a hub, the sell orders whose location_id is the hub station
// and the buy orders that reach it.
func marketQuestionsAtHubs() []marketQuestion {
	return []marketQuestion{
		{
			// Elsewhere in Domain 2.99 is asked and 3.15 is bid: the ask is at another station,
			// the bid has range "station" there. 13 bids are at the Amarr station, 5 more reach it.
			name: "hub amarr: the asks at the station, the bids that reach it",
			item: itemTritanium, hub: hubAmarr, pricedAt: pricedAtAmarr,
			sell: 3.26, buy: 3.11, sellVolume: 1_490_427_369, buyVolume: 3_639_552_116, spread: 4.6,
		},
		{
			name: "the hub is written carelessly",
			item: itemTritanium, hub: " Amarr ", pricedAt: pricedAtAmarr,
			sell: 3.26, buy: 3.11, sellVolume: 1_490_427_369, buyVolume: 3_639_552_116, spread: 4.6,
		},
		{
			name: "hub jita is what no hub at all means",
			item: itemTritanium, hub: "JITA", pricedAt: pricedAtJita,
			sell: 3.92, buy: 3.77, sellVolume: 13_424_534_461, buyVolume: 10_513_795_498, spread: 3.83,
		},
		{
			// The region's cheapest ask is 3.00; at the station it is 3.49. The station's best
			// bid is 2.90; a structure one jump away bids 3.02 with range 1.
			name: "hub dodixie: a bid from the next system is the best one",
			item: itemTritanium, hub: hubDodixie, pricedAt: pricedAtDodixie,
			sell: 3.49, buy: 3.02, sellVolume: 1_286_389_675, buyVolume: 958_813_570, spread: 13.47,
		},
		{
			name: "hub rens",
			item: itemTritanium, hub: "rens", pricedAt: pricedAtRens,
			sell: 3.2, buy: 3.06, sellVolume: 885_303_578, buyVolume: 1_635_680_088, spread: 4.38,
		},
		{
			// The region's cheapest ask is 2.15; at the station it is 3.63.
			name: "hub hek",
			item: itemTritanium, hub: "hek", pricedAt: pricedAtHek,
			sell: 3.63, buy: 2.57, sellVolume: 770_255_169, buyVolume: 1_583_769_484, spread: 29.2,
		},
		{
			name: "a region with a hub, and nothing else said: the hub is priced",
			item: itemTritanium, region: regionDomain, pricedAt: pricedAtAmarr,
			sell: 3.26, buy: 3.11, sellVolume: 1_490_427_369, buyVolume: 3_639_552_116, spread: 4.6,
		},
		{
			// The best bid, 3.15, has range "station"; the cheapest ask, 2.99, is at another
			// station. Across a region the spread can be negative.
			name: "the same region asked whole: every station of Domain",
			item: itemTritanium, region: regionDomain, wholeRegion: true, pricedAt: "all of Domain",
			sell: 2.99, buy: 3.15, sellVolume: 3_147_723_970, buyVolume: 3_912_295_408, spread: -5.35,
		},
		{
			name: "a hub asked with whole_region: every station of the hub's region",
			item: itemTritanium, hub: hubAmarr, wholeRegion: true, pricedAt: "all of Domain",
			sell: 2.99, buy: 3.15, sellVolume: 3_147_723_970, buyVolume: 3_912_295_408, spread: -5.35,
		},
		{
			name: "hub and region that agree",
			item: itemTritanium, hub: hubAmarr, region: regionDomain, pricedAt: pricedAtAmarr,
			sell: 3.26, buy: 3.11, sellVolume: 1_490_427_369, buyVolume: 3_639_552_116, spread: 4.6,
		},
		{
			// Nine buy orders in Delve's NPC stations and nobody selling.
			name: "a region without a hub: the whole region, and the note says why",
			item: itemTritanium, region: regionDelve, pricedAt: "all of Delve",
			buy: 5, buyVolume: 196_251_201,
			note: []string{"Delve has " + noKnownHub}, noteLacks: adviceWiden,
		},
		{
			name: "the same region asked whole: nothing to explain",
			item: itemTritanium, region: regionDelve, wholeRegion: true, pricedAt: "all of Delve",
			buy: 5, buyVolume: 196_251_201,
		},
	}
}

type refusedPlace struct {
	name        string
	hub, region string
	says        []string
}

func TestMarketPriceRefusesAPlaceItCannotPrice(t *testing.T) {
	t.Parallel()
	for _, c := range []refusedPlace{
		{name: "a hub that is not one of the five", hub: "perimeter", says: []string{hubJita, hubAmarr, hubDodixie, "rens", "hek"}},
		{name: "a short station name is not a hub value", hub: shortAmarr8, says: []string{hubJita, hubAmarr}},
		{name: "hub and region that disagree", hub: hubAmarr, region: regionForge, says: []string{"contradicts region", shortAmarr8, regionForge}},
		{name: "the default hub does not excuse a wrong pair", hub: hubJita, region: regionDomain, says: []string{"contradicts region", "Jita 4-4", regionDomain}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := eveMarketPrice(t.Context(), fixtureSession(t), marketPriceIn{Item: itemTritanium, Hub: c.hub, Region: c.region})
			var refused ValidationError
			if !errors.As(err, &refused) || refused.Field != fHub {
				t.Fatalf("err %v", err)
			}
			for _, part := range c.says {
				if !strings.Contains(refused.Invariant, part) {
					t.Fatalf("%q lacks %q", refused.Invariant, part)
				}
			}
		})
	}
}

// A rename cannot be recorded from ESI, so esitest.Game plays it.
func TestRenamedHubStationKeepsItsQuoteAndShowsTheNewNameAfterADay(t *testing.T) {
	t.Parallel()
	const renamed = "Amarr VIII (Oris) - Imperial Trade Academy"
	synctest.Test(t, func(t *testing.T) {
		game := &esitest.Game{Inner: fixtureTransport(t)}
		a := sessionOver(t, game)
		quote := func() map[string]any {
			got, err := eveMarketPrice(t.Context(), a, marketPriceIn{Item: itemTritanium, Hub: hubAmarr})
			if err != nil {
				t.Fatal(err)
			}

			return asMap(t, got)
		}
		if got := quote(); got["priced_at"] != pricedAtAmarr {
			t.Fatalf("before the rename: %v", got["priced_at"])
		}
		game.Rename(esitest.AmarrStation, renamed)
		time.Sleep(withinADay)
		if got := quote(); got["priced_at"] != pricedAtAmarr {
			t.Fatalf("23 hours on: %v", got["priced_at"])
		}
		time.Sleep(afterADay - withinADay)
		got := quote()
		if got["priced_at"] != renamed {
			t.Fatalf("a day after the rename: %v", got["priced_at"])
		}
		if j.Float(got["best_sell_isk"]) != 3.26 || j.Float(got["best_buy_isk"]) != 3.11 {
			t.Fatalf("the quote moved with the name: %+v", got)
		}
	})
}
