package eve

import (
	"errors"
	nhttp "net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	keyBuyNow        = "buy_now"
	keySellNow       = "sell_now"
	cannotFill       = "cannot fill"
	adviceBand       = "Raise price_band_pct"
	buyOrdersCover   = "buy orders cover"
	rangeOneJump     = "1"
	itemDrake        = "Drake"
	urlenStation     = 60000367      // Urlen, two jumps from Jita
	perimeterStation = 60003754      // an NPC station in Perimeter, one jump from Jita
	perimeterKeep    = 1042508032148 // the Perimeter structure the recorded bids sit in
)

// depthWant is one side of a walk. A side that filled nothing has no prices.
type depthWant struct {
	filled, shortfall int
	total             float64
	average, worst    float64
	orders            int
	stations          int // compared only when the whole region is walked
}

type depthQuestion struct {
	name        string
	item        string
	hub         string
	region      string
	wholeRegion bool
	quantity    int
	// bandPct is price_band_pct as the call gives it; nil leaves it out.
	bandPct         *int
	buyNow, sellNow depthWant
	note            []string
	noteLacks       []string
}

// What a quantity costs and brings in the recorded books. The numbers were computed from the
// recordings by a separate script: sell orders at the station cheapest first, buy orders that
// reach it highest first, by the recorded gate routes, each side as far as the price band goes.
func depthQuestions() []depthQuestion {
	return slices.Concat(mineralDepthQuestions(), shipDepthQuestions(), thinBookDepthQuestions())
}

func mineralDepthQuestions() []depthQuestion {
	return []depthQuestion{
		{
			// One sell order at 3.92 holds it all. The bids are 3.77 and 3.76 at the station,
			// then 3.73 from a Perimeter structure with range 1.
			name: "a mineral at Jita, an amount the top of the book holds",
			item: itemTritanium, quantity: 50_000_000,
			buyNow:  depthWant{filled: 50_000_000, total: 196_000_000, average: 3.92, worst: 3.92, orders: 1},
			sellNow: depthWant{filled: 50_000_000, total: 187_184_830.1, average: 3.74, worst: 3.73, orders: 3},
		},
		{
			// A Perimeter bid of 3.45 takes no less than 10,000,000 units. When the walk reaches
			// it 5,000,000 are left, so it is passed over and the 3.42 below it is taken.
			name: "a bid with a minimum volume above what is left is passed over",
			item: itemTritanium, quantity: 3_949_248_595,
			buyNow:  depthWant{filled: 3_949_248_595, total: 15_610_163_703.68, average: 3.95, worst: 3.99, orders: 11},
			sellNow: depthWant{filled: 3_949_248_595, total: 14_130_319_288.15, average: 3.58, worst: 3.42, orders: 27},
		},
	}
}

func shipDepthQuestions() []depthQuestion {
	return []depthQuestion{
		{
			// Asks go up to 53.00M inside the band; the next is 53.08M. Bids go down to 42.00M;
			// the next is 30.25M, and the last is 500 ISK for 50 hulls.
			name: "more ships than Jita trades near the price: both sides fall short",
			item: itemDrake, quantity: 500,
			buyNow:  depthWant{filled: 161, shortfall: 339, total: 8_423_570_000, average: 52_320_310.56, worst: 53_000_000, orders: 7},
			sellNow: depthWant{filled: 39, shortfall: 461, total: 1_746_430_000, average: 44_780_256.41, worst: 42_000_000, orders: 9},
			note: []string{
				pricedAtJita + " " + cannotFill + " 500 units within 10% of the best price",
				"sell orders cover 161 and 235 more units are asked higher, from 53.08m",
				"buy orders cover 39 and 66 more units are bid lower, from 30.25m",
				adviceBand, adviceWiden,
			},
		},
		{
			name: "the same ship across the region: the band holds, three stations sell",
			item: itemDrake, wholeRegion: true, quantity: 400,
			buyNow:  depthWant{filled: 165, shortfall: 235, total: 8_631_770_000, average: 52_313_757.58, worst: 53_000_000, orders: 9, stations: 3},
			sellNow: depthWant{filled: 39, shortfall: 361, total: 1_746_430_000, average: 44_780_256.41, worst: 42_000_000, orders: 9, stations: 3},
			note:    []string{"All of The Forge " + cannotFill + " 400 units", "sell orders cover 165 and 238 more", "buy orders cover 39", adviceBand}, noteLacks: []string{adviceWiden},
		},
	}
}

func thinBookDepthQuestions() []depthQuestion {
	return []depthQuestion{
		{
			// 48 books are for sale at the station, at one price. The one bid, from Perimeter, wants 9983.
			name: "a skillbook: the station cannot sell a hundred, next door buys them all",
			item: itemSkillbook, quantity: 100,
			buyNow:  depthWant{filled: 48, shortfall: 52, total: 1_411_200, average: 29_400, worst: 29_400, orders: 1},
			sellNow: depthWant{filled: 100, total: 10_000, average: 100, worst: 100, orders: 1},
			note:    []string{cannotFill + " 100 units", "sell orders cover 48", adviceWiden}, noteLacks: []string{buyOrdersCover, "more units", adviceBand},
		},
		{
			// Nobody sells the hull at Jita 4-4. The 165M bid from Perimeter takes one; the
			// station's own bids start at 146M, more than 10% below.
			name: "a capital ship: nothing to buy, one to sell near the price",
			item: itemThanatos, quantity: 2,
			buyNow:  depthWant{shortfall: 2},
			sellNow: depthWant{filled: 1, shortfall: 1, total: 165_000_000, average: 165_000_000, worst: 165_000_000, orders: 1},
			note:    []string{noSellAtJita, "buy orders cover 1 and 4 more units are bid lower, from 146.00m", adviceBand, adviceWiden}, noteLacks: []string{"sell orders cover"},
		},
		{
			name: "an item that is never on the market: both sides are empty",
			item: itemCapsule, quantity: 10,
			buyNow: depthWant{shortfall: 10}, sellNow: depthWant{shortfall: 10},
			note: []string{noSellAtJita, noBidReaches, adviceWiden}, noteLacks: []string{cannotFill, adviceBand},
		},
	}
}

// The same Jita books with price_band_pct given.
func depthQuestionsBanded() []depthQuestion {
	return []depthQuestion{
		{
			name: "the same ships with a band of 25: nearly every hull for sale, the same bids",
			item: itemDrake, quantity: 500, bandPct: new(25),
			buyNow:  depthWant{filled: 390, shortfall: 110, total: 20_879_610_000, average: 53_537_461.54, worst: 59_850_000, orders: 43},
			sellNow: depthWant{filled: 39, shortfall: 461, total: 1_746_430_000, average: 44_780_256.41, worst: 42_000_000, orders: 9},
			note:    []string{"within 25% of the best price", "sell orders cover 390 and 6 more units are asked higher, from 61.98m", adviceBand},
		},
		{
			name: "the same ships with a band of 0: only the orders at the best price",
			item: itemDrake, quantity: 500, bandPct: new(0),
			buyNow:  depthWant{filled: 1, shortfall: 499, total: 48_200_000, average: 48_200_000, worst: 48_200_000, orders: 1},
			sellNow: depthWant{filled: 7, shortfall: 493, total: 324_800_000, average: 46_400_000, worst: 46_400_000, orders: 1},
			note:    []string{"within 0% of the best price", "395 more units are asked higher, from 48.21m", "98 more units are bid lower, from 46.38m"},
		},
		{
			// No ask is above twice the best one, and no bid can be more than 100% below.
			name: "the same ships with a band of 100: the whole book, down to the bid of 500 ISK",
			item: itemDrake, quantity: 500, bandPct: new(100),
			buyNow:  depthWant{filled: 396, shortfall: 104, total: 21_259_550_000, average: 53_685_732.32, worst: 64_660_000, orders: 46},
			sellNow: depthWant{filled: 105, shortfall: 395, total: 1_922_483_000, average: 18_309_361.9, worst: 500, orders: 15},
			note:    []string{"sell orders cover 396", "buy orders cover 105", adviceWiden}, noteLacks: []string{"more units", adviceBand},
		},
		{
			name: "the same capital with a band of 25: three bids, down to 126.1M",
			item: itemThanatos, quantity: 5, bandPct: new(25),
			buyNow:  depthWant{shortfall: 5},
			sellNow: depthWant{filled: 3, shortfall: 2, total: 437_100_000, average: 145_700_000, worst: 126_100_000, orders: 3},
			note:    []string{"buy orders cover 3 and 2 more units are bid lower, from 43.54m"},
		},
		{
			name: "the same capital with a band of 100: all five bids, and the quantity is filled",
			item: itemThanatos, quantity: 5, bandPct: new(100),
			buyNow:  depthWant{shortfall: 5},
			sellNow: depthWant{filled: 5, total: 520_010_000, average: 104_002_000, worst: 39_370_000, orders: 5},
			note:    []string{noSellAtJita, adviceWiden}, noteLacks: []string{cannotFill, adviceBand},
		},
	}
}

func depthQuestionsElsewhere() []depthQuestion {
	return []depthQuestion{
		{
			// One ask of 16.7M units at 3.49; the next is 3.86, outside the band. The bids
			// come from six places: the station and structures one to four jumps away.
			name: "hub dodixie: one ask near the price, bids from the systems around",
			item: itemTritanium, hub: hubDodixie, quantity: 600_000_000,
			buyNow:  depthWant{filled: 16_733_329, shortfall: 583_266_671, total: 58_399_318.21, average: 3.49, worst: 3.49, orders: 1},
			sellNow: depthWant{filled: 600_000_000, total: 1_718_817_882.07, average: 2.86, worst: 2.74, orders: 12},
			note:    []string{"sell orders cover 16733329 and 1269656346 more units are asked higher, from 3.86", adviceBand, adviceWiden}, noteLacks: []string{buyOrdersCover},
		},
		{
			name: "a whole region: the stations of Domain that trade near the price",
			item: itemTritanium, region: regionDomain, wholeRegion: true, quantity: 2_000_000_000,
			buyNow:  depthWant{filled: 963_869_448, shortfall: 1_036_130_552, total: 2_978_371_838.32, average: 3.09, worst: 3.28, orders: 31, stations: 15},
			sellNow: depthWant{filled: 851_932_164, shortfall: 1_148_067_836, total: 2_574_520_929.69, average: 3.02, worst: 2.9, orders: 13, stations: 4},
			note:    []string{"All of Domain " + cannotFill + " 2000000000 units", "from 3.29", "from 2.51", adviceBand}, noteLacks: []string{adviceWiden},
		},
		{
			// Nobody sells in Delve; one bid of 5.00 takes the million.
			name: "a region without a hub is walked whole",
			item: itemTritanium, region: regionDelve, wholeRegion: true, quantity: 1_000_000,
			buyNow:  depthWant{shortfall: 1_000_000},
			sellNow: depthWant{filled: 1_000_000, total: 5_000_000, average: 5, worst: 5, orders: 1, stations: 1},
		},
	}
}

// PLEX has one market and no stations to count.
func depthQuestionsPLEX() []depthQuestion {
	return []depthQuestion{
		{
			name: "PLEX: five hundred fit in the best order of each side",
			item: itemPLEX, quantity: 500,
			buyNow:  depthWant{filled: 500, total: 2_750_500_000, average: 5_501_000, worst: 5_501_000, orders: 1},
			sellNow: depthWant{filled: 500, total: 2_618_500_000, average: 5_237_000, worst: 5_237_000, orders: 1},
			note:    []string{plexOneMarket}, noteLacks: []string{cannotFill},
		},
		{
			// 160,557 PLEX are asked within 10% of 5.501M; the next ask is 6.5M. The bids take
			// a million over 488 orders, passing over the ones whose minimum volume is above
			// what is left, and stay above 4.713M, where the band ends.
			name: "PLEX: a million is more than is for sale near the price",
			item: itemPLEX, quantity: 1_000_000,
			buyNow:  depthWant{filled: 160_557, shortfall: 839_443, total: 893_244_182_000, average: 5_563_408.52, worst: 6_000_000, orders: 59},
			sellNow: depthWant{filled: 1_000_000, total: 4_940_139_641_000, average: 4_940_139.64, worst: 4_721_000, orders: 488},
			note: []string{
				"The global PLEX market " + cannotFill + " 1000000 units",
				"sell orders cover 160557 and 2379 more units are asked higher, from 6.50m", adviceBand,
			},
			noteLacks: []string{adviceWiden, buyOrdersCover},
		},
		{
			// Twice the best ask is 11.002M; 1262 PLEX are asked above that, and no band takes them.
			name: "PLEX with a band of 100: asks above twice the price stay out, and nothing says to raise the band",
			item: itemPLEX, quantity: 1_000_000, bandPct: new(100),
			buyNow:  depthWant{filled: 161_674, shortfall: 838_326, total: 903_555_176_000, average: 5_588_747.58, worst: 10_030_000, orders: 66},
			sellNow: depthWant{filled: 1_000_000, total: 4_940_139_641_000, average: 4_940_139.64, worst: 4_721_000, orders: 488},
			note:    []string{"sell orders cover 161674 and 1262 more units are asked higher, from 11.80m"}, noteLacks: []string{adviceBand},
		},
	}
}

func TestAQuantityIsWalkedThroughTheRecordedBooks(t *testing.T) {
	t.Parallel()
	for _, q := range slices.Concat(depthQuestions(), depthQuestionsBanded(), depthQuestionsElsewhere(), depthQuestionsPLEX()) {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			in := MarketPriceIn{Item: q.item, Hub: q.hub, Region: q.region, Quantity: &q.quantity, PriceBandPct: q.bandPct}
			if q.wholeRegion {
				in.WholeRegion = &q.wholeRegion
			}
			got, err := eveMarketPrice(t.Context(), fixtureSession(t), in)
			if err != nil {
				t.Fatal(err)
			}
			out := asMap(t, got)
			assertDepthSide(t, out, keyBuyNow, q.buyNow, q.wholeRegion)
			assertDepthSide(t, out, keySellNow, q.sellNow, q.wholeRegion)
			assertNote(t, j.Str(out[fNote]), marketQuestion{note: q.note})
			for _, lacks := range q.noteLacks {
				assertNote(t, j.Str(out[fNote]), marketQuestion{note: q.note, noteLacks: lacks})
			}
		})
	}
}

func assertDepthSide(t *testing.T, out map[string]any, key string, want depthWant, wholeRegion bool) {
	t.Helper()
	side := asMap(t, out[key])
	if j.Int(side["filled"]) != want.filled || j.Int(side["orders_used"]) != want.orders || j.Float(side["total_isk"]) != want.total {
		t.Fatalf("%s: filled %v orders_used %v total_isk %v, want %+v", key, side["filled"], side["orders_used"], side["total_isk"], want)
	}
	if _, has := side["shortfall"]; has != (want.shortfall > 0) || j.Int(side["shortfall"]) != want.shortfall {
		t.Fatalf("%s: shortfall %v, want %d", key, side["shortfall"], want.shortfall)
	}
	_, hasAverage := side["average_price"]
	_, hasWorst := side["worst_price"]
	if hasAverage != (want.filled > 0) || hasWorst != (want.filled > 0) {
		t.Fatalf("%s: prices on a side that filled %d: %v", key, want.filled, side)
	}
	if j.Float(side["average_price"]) != want.average || j.Float(side["worst_price"]) != want.worst {
		t.Fatalf("%s: average_price %v worst_price %v, want %+v", key, side["average_price"], side["worst_price"], want)
	}
	if side["total"] != isk(want.total) {
		t.Fatalf("%s: total %v, want %s", key, side["total"], isk(want.total))
	}
	used, hasStations := side["stations_used"]
	if hasStations != wholeRegion || (wholeRegion && j.Int(used) != want.stations) {
		t.Fatalf("%s: stations_used %v, whole region %v, want %d", key, used, wholeRegion, want.stations)
	}
}

func TestAQuoteWithoutAQuantityHasNoWalk(t *testing.T) {
	t.Parallel()
	got, err := eveMarketPrice(t.Context(), fixtureSession(t), MarketPriceIn{Item: itemTritanium})
	if err != nil {
		t.Fatal(err)
	}
	out := asMap(t, got)
	if _, has := out[keyBuyNow]; has {
		t.Fatalf("buy_now without a quantity: %v", out[keyBuyNow])
	}
	if _, has := out[keySellNow]; has {
		t.Fatalf("sell_now without a quantity: %v", out[keySellNow])
	}
}

func TestAQuantityBelowOneIsRefused(t *testing.T) {
	t.Parallel()
	for _, quantity := range []int{0, -5} {
		_, err := eveMarketPrice(t.Context(), fixtureSession(t), MarketPriceIn{Item: itemTritanium, Quantity: &quantity})
		var refused ValidationError
		if !errors.As(err, &refused) || refused.Field != fQuantity {
			t.Fatalf("quantity %d: err %v", quantity, err)
		}
	}
}

// The hub's system decides which bids reach it, and it is written in the code. Every recorded
// order placed at a hub station names its system.
func TestHubSystemsAreTheOnesTheRecordedOrdersName(t *testing.T) {
	t.Parallel()
	a := fixtureSession(t)
	for _, hub := range tradeHubs() {
		book, err := a.Resolver.OrderBook(t.Context(), esitest.TritaniumType, hub.RegionID)
		if err != nil {
			t.Fatal(err)
		}
		atStation := 0
		for _, o := range book.Orders {
			if o.LocationID != hub.StationID {
				continue
			}
			atStation++
			if o.SystemID != hub.SystemID {
				t.Fatalf("%s: an order at the station is in system %d, the table says %d", hub.Key, o.SystemID, hub.SystemID)
			}
		}
		if atStation == 0 {
			t.Fatalf("%s: no recorded order at the station", hub.Key)
		}
	}
}

// bookOrder is one order of a book a test writes itself. A book in a chosen state cannot be
// recorded on demand; the gate routes these orders depend on are recorded.
type bookOrder struct {
	buy       bool
	price     float64
	volume    int
	minVolume int
	location  int
	system    int
	reach     string
}

func (o bookOrder) esi(typeID int) map[string]any {
	return map[string]any{
		"is_buy_order": o.buy, fPrice: o.price, "volume_remain": o.volume, "volume_total": o.volume,
		"min_volume": o.minVolume, "location_id": o.location, "system_id": o.system, "range": o.reach,
		fTypeID: typeID, "duration": 90, "issued": "2026-12-20T10:00:00Z", "order_id": 7_000_000_001,
	}
}

func jitaAsk(price float64, volume int) bookOrder {
	return bookOrder{buy: false, price: price, volume: volume, minVolume: 1, location: esitest.JitaStation, system: esitest.JitaSystem, reach: rangeRegion}
}

func jitaBid(price float64, volume int) bookOrder {
	return bookOrder{buy: true, price: price, volume: volume, minVolume: 1, location: esitest.JitaStation, system: esitest.JitaSystem, reach: rangeStation}
}

// forgeBook serves the orders as the whole Forge book of every item asked; routeAsks counts
// the route lookups that go out.
type forgeBook struct {
	orders    []bookOrder
	routeAsks atomic.Int64
	// routes answers a route lookup the recordings do not hold; nil leaves all to the recordings.
	routes  func(path string) (any, bool)
	headers map[string]string
}

func (b *forgeBook) session(t *testing.T) *actor {
	t.Helper()

	return sessionOver(t, &esitest.Scripted{
		Inner:   fixtureTransport(t),
		Headers: b.headers,
		Answer: func(req *nhttp.Request) (any, bool) {
			if strings.HasPrefix(req.URL.Path, "/route/") {
				b.routeAsks.Add(1)
				if b.routes == nil {
					return nil, false
				}

				return b.routes(req.URL.Path)
			}
			if req.URL.Path != "/markets/10000002/orders" {
				return nil, false
			}
			listed := make([]map[string]any, 0, len(b.orders))
			for _, o := range b.orders {
				listed = append(listed, o.esi(j.Int(req.URL.Query().Get(fTypeID))))
			}

			return listed, true
		},
	})
}

func priceOf(t *testing.T, a *actor, in MarketPriceIn) map[string]any {
	t.Helper()
	got, err := eveMarketPrice(t.Context(), a, in)
	if err != nil {
		t.Fatal(err)
	}

	return asMap(t, got)
}

func TestBuyingWalksTheSellOrdersCheapestFirst(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaAsk(4.30, 100_000), jitaAsk(4.00, 10_000), jitaAsk(4.10, 30_000)}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium, Quantity: new(50_000)})
	assertDepthSide(t, out, keyBuyNow, depthWant{filled: 50_000, total: 206_000, average: 4.12, worst: 4.30, orders: 3}, false)
	assertSide(t, out, "best_sell", 4.00)
}

func TestSellingWalksTheBuyOrdersHighestFirst(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaBid(3.80, 40_000), jitaBid(3.90, 20_000)}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium, Quantity: new(50_000)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 50_000, total: 192_000, average: 3.84, worst: 3.80, orders: 2}, false)
}

func TestABookTooThinSaysSoAndPointsAtTheRegion(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaAsk(900_000, 7000), jitaAsk(950_000, 5000)}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: "Rifter", Quantity: new(20_000)})
	assertDepthSide(t, out, keyBuyNow, depthWant{filled: 12_000, shortfall: 8000, total: 11_050_000_000, average: 920_833.33, worst: 950_000, orders: 2}, false)
	assertNote(t, j.Str(out[fNote]), marketQuestion{note: []string{pricedAtJita + " " + cannotFill + " 20000 units", "sell orders cover 12000", adviceWiden}})
}

type reachCase struct {
	where    string
	location int
	system   int
	reach    string
	walked   bool
}

func TestWhichBuyOrdersReachJita44(t *testing.T) {
	t.Parallel()
	const (
		volume        = 1000
		elsewhereJita = "another station in Jita"
		inPerimeter   = "Perimeter, 1 jump away"
		inUrlen       = "Urlen, 2 jumps away"
	)
	for _, c := range []reachCase{
		{where: "Jita 4-4", location: esitest.JitaStation, system: esitest.JitaSystem, reach: rangeStation, walked: true},
		{where: elsewhereJita, location: esitest.JitaMoon5Station, system: esitest.JitaSystem, reach: rangeStation, walked: false},
		{where: elsewhereJita, location: esitest.JitaMoon5Station, system: esitest.JitaSystem, reach: rangeSystem, walked: true},
		{where: elsewhereJita, location: esitest.JitaMoon5Station, system: esitest.JitaSystem, reach: rangeOneJump, walked: true},
		{where: inPerimeter, location: perimeterStation, system: esitest.PerimeterSystem, reach: rangeStation, walked: false},
		{where: inPerimeter, location: perimeterStation, system: esitest.PerimeterSystem, reach: rangeSystem, walked: false},
		{where: inPerimeter, location: perimeterStation, system: esitest.PerimeterSystem, reach: rangeOneJump, walked: true},
		{where: inUrlen, location: urlenStation, system: esitest.UrlenSystem, reach: rangeOneJump, walked: false},
		{where: inUrlen, location: urlenStation, system: esitest.UrlenSystem, reach: "2", walked: true},
		{where: inUrlen, location: urlenStation, system: esitest.UrlenSystem, reach: "5", walked: true},
		{where: "anywhere in The Forge", location: urlenStation, system: esitest.UrlenSystem, reach: rangeRegion, walked: true},
		{where: "a system no gate leads out of", location: urlenStation, system: esitest.TheraSystem, reach: "40", walked: false},
	} {
		t.Run(c.where+" with range "+c.reach, func(t *testing.T) {
			t.Parallel()
			book := forgeBook{orders: []bookOrder{{buy: true, price: 3.85, volume: volume, minVolume: 1, location: c.location, system: c.system, reach: c.reach}}}
			out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium, Quantity: new(volume)})
			if !c.walked {
				assertDepthSide(t, out, keySellNow, depthWant{shortfall: volume}, false)
				assertSide(t, out, "best_buy", 0)

				return
			}
			assertDepthSide(t, out, keySellNow, depthWant{filled: volume, total: 3850, average: 3.85, worst: 3.85, orders: 1}, false)
			assertSide(t, out, "best_buy", 3.85)
		})
	}
}

func TestBestBuyFollowsTheSameRuleWithoutAQuantity(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{
		jitaBid(3.80, 500_000),
		{buy: true, price: 3.85, volume: 200_000, minVolume: 1, location: perimeterKeep, system: esitest.PerimeterSystem, reach: rangeOneJump},
		{buy: true, price: 3.95, volume: 900_000, minVolume: 1, location: perimeterKeep, system: esitest.PerimeterSystem, reach: rangeStation},
	}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium})
	assertSide(t, out, "best_buy", 3.85)
	if j.Int(out["buy_volume_wanted"]) != 700_000 {
		t.Fatalf("buy_volume_wanted %v", out["buy_volume_wanted"])
	}
}

func TestAJumpDistanceIsLookedUpOnce(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{
		{buy: true, price: 3.85, volume: 1000, minVolume: 1, location: perimeterKeep, system: esitest.PerimeterSystem, reach: rangeOneJump},
		{buy: true, price: 3.84, volume: 1000, minVolume: 1, location: perimeterStation, system: esitest.PerimeterSystem, reach: "3"},
		{buy: true, price: 3.83, volume: 1000, minVolume: 1, location: urlenStation, system: esitest.UrlenSystem, reach: "5"},
	}}
	a := book.session(t)
	first := priceOf(t, a, MarketPriceIn{Item: itemTritanium})
	if asked := book.routeAsks.Load(); asked != 2 {
		t.Fatalf("three orders in two systems asked for %d routes", asked)
	}
	second := priceOf(t, a, MarketPriceIn{Item: "Rifter"})
	if asked := book.routeAsks.Load(); asked != 2 {
		t.Fatalf("a second call asked again: %d routes in all", asked)
	}
	for _, out := range []map[string]any{first, second} {
		if j.Int(out["buy_volume_wanted"]) != 3000 {
			t.Fatalf("buy_volume_wanted %v", out["buy_volume_wanted"])
		}
	}
}

func TestABidBehindAMinimumVolumeIsPassedOver(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{
		jitaBid(3.90, 600),
		{buy: true, price: 3.85, volume: 5000, minVolume: 1000, location: esitest.JitaStation, system: esitest.JitaSystem, reach: rangeStation},
		jitaBid(3.80, 5000),
	}}
	a := book.session(t)
	// 600 go to the first bid and 400 are left: fewer than the second bid takes.
	out := priceOf(t, a, MarketPriceIn{Item: itemTritanium, Quantity: new(1000)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 1000, total: 3860, average: 3.86, worst: 3.80, orders: 2}, false)
	// With 1000 left after the first bid the second one takes them.
	out = priceOf(t, a, MarketPriceIn{Item: itemTritanium, Quantity: new(1600)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 1600, total: 6190, average: 3.87, worst: 3.85, orders: 2}, false)
}

// A book wider than any recorded: bids with a range in jumps from 27 systems, each one jump from Jita.
func TestOneCallMeasuresTheWayFromAtMost25Systems(t *testing.T) {
	t.Parallel()
	const systems, firstSystem, volume = 27, 30_009_001, 100
	book := forgeBook{routes: func(path string) (any, bool) {
		parts := strings.Split(strings.Trim(path, "/"), "/")

		return map[string]any{"route": []int{j.Int(parts[1]), j.Int(parts[2])}}, true
	}}
	for i := range systems {
		book.orders = append(book.orders, bookOrder{
			buy: true, price: 3 + float64(i)/100, volume: volume, minVolume: 1,
			location: perimeterKeep, system: firstSystem + i, reach: rangeOneJump,
		})
	}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium, Quantity: new(systems * volume)})
	if asked := book.routeAsks.Load(); asked != maxMeasuredSystems {
		t.Fatalf("%d routes asked", asked)
	}
	// The two cheapest bids, 3.00 and 3.01, are the ones left out.
	assertSide(t, out, "best_buy", 3.26)
	assertDepthSide(t, out, keySellNow, depthWant{filled: 2500, shortfall: 200, total: 7850, average: 3.14, worst: 3.02, orders: 25}, false)
	assertNote(t, j.Str(out[fNote]), marketQuestion{note: []string{"2 buy orders were left out", "at most 25 systems"}})
}

func TestMorePagesThanAreReadIsSaid(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaAsk(4.00, 10_000), jitaBid(3.90, 10_000)}, headers: map[string]string{"X-Pages": "11"}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium})
	assertNote(t, j.Str(out[fNote]), marketQuestion{note: []string{"more pages of orders than were read", "may be incomplete"}})
}
