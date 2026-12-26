package eve

import (
	"errors"
	nhttp "net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	keyBuyNow        = "buy_now"
	keySellNow       = "sell_now"
	cannotFill       = "cannot fill"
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
	name            string
	item            string
	hub             string
	region          string
	wholeRegion     bool
	quantity        int
	buyNow, sellNow depthWant
	note            []string
	noteLacks       string
}

// What a quantity costs and brings in the recorded books. The numbers were computed from the
// recordings by a separate script: sell orders at the station cheapest first, buy orders that
// reach it highest first, by the recorded gate routes.
func depthQuestions() []depthQuestion {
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
		{
			// 396 hulls are for sale at the station and bids reach it for 105, down to 500 ISK.
			name: "more ships than Jita holds: both sides fall short",
			item: itemDrake, quantity: 500,
			buyNow:  depthWant{filled: 396, shortfall: 104, total: 21_259_550_000, average: 53_685_732.32, worst: 64_660_000, orders: 46},
			sellNow: depthWant{filled: 105, shortfall: 395, total: 1_922_483_000, average: 18_309_361.9, worst: 500, orders: 15},
			note:    []string{pricedAtJita + " " + cannotFill + " 500 units", "sell orders cover 396", "buy orders cover 105", adviceWiden},
		},
		{
			name: "the same ship across the region: the sell side fills from six stations",
			item: itemDrake, wholeRegion: true, quantity: 400,
			buyNow:  depthWant{filled: 400, total: 21_440_750_000, average: 53_601_875, worst: 62_000_000, orders: 50, stations: 6},
			sellNow: depthWant{filled: 105, shortfall: 295, total: 1_922_483_000, average: 18_309_361.9, worst: 500, orders: 15, stations: 3},
			note:    []string{"All of The Forge " + cannotFill + " 400 units", "buy orders cover 105"}, noteLacks: adviceWiden,
		},
		{
			// 48 books are for sale at the station. The one bid, from Perimeter, wants 9983.
			name: "a skillbook: the station cannot sell a hundred, next door buys them all",
			item: itemSkillbook, quantity: 100,
			buyNow:  depthWant{filled: 48, shortfall: 52, total: 1_411_200, average: 29_400, worst: 29_400, orders: 1},
			sellNow: depthWant{filled: 100, total: 10_000, average: 100, worst: 100, orders: 1},
			note:    []string{cannotFill + " 100 units", "sell orders cover 48", adviceWiden}, noteLacks: "buy orders cover",
		},
		{
			// Nobody sells the hull at Jita 4-4. Selling two takes the 165M bid from Perimeter
			// and one of the station's bids at 146M.
			name: "a capital ship: nothing to buy, two to sell",
			item: itemThanatos, quantity: 2,
			buyNow:  depthWant{shortfall: 2},
			sellNow: depthWant{filled: 2, total: 311_000_000, average: 155_500_000, worst: 146_000_000, orders: 2},
			note:    []string{noSellAtJita, adviceWiden}, noteLacks: cannotFill,
		},
		{
			name: "an item that is never on the market: both sides are empty",
			item: itemCapsule, quantity: 10,
			buyNow: depthWant{shortfall: 10}, sellNow: depthWant{shortfall: 10},
			note: []string{noSellAtJita, noBidReaches, adviceWiden}, noteLacks: cannotFill,
		},
		{
			// The bids come from six places: the station and structures one to four jumps away.
			name: "hub dodixie: selling takes bids from the systems around",
			item: itemTritanium, hub: hubDodixie, quantity: 600_000_000,
			buyNow:  depthWant{filled: 600_000_000, total: 2_463_717_381.46, average: 4.11, worst: 4.78, orders: 16},
			sellNow: depthWant{filled: 600_000_000, total: 1_718_817_882.07, average: 2.86, worst: 2.74, orders: 12},
		},
		{
			name: "a whole region: every station of Domain is walked",
			item: itemTritanium, region: regionDomain, wholeRegion: true, quantity: 2_000_000_000,
			buyNow:  depthWant{filled: 2_000_000_000, total: 6_503_145_135.58, average: 3.25, worst: 3.53, orders: 54, stations: 18},
			sellNow: depthWant{filled: 2_000_000_000, total: 4_537_867_810.98, average: 2.27, worst: 0.01, orders: 24, stations: 9},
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
			note:    []string{plexOneMarket}, noteLacks: cannotFill,
		},
		{
			// 162,936 PLEX are for sale in all. The bids take a million over 488 orders,
			// passing over the ones whose minimum volume is above what is left.
			name: "PLEX: a million is more than is for sale",
			item: itemPLEX, quantity: 1_000_000,
			buyNow:  depthWant{filled: 162_936, shortfall: 837_064, total: 977_065_806_000, average: 5_996_623.25, worst: 5_147_000_000, orders: 80},
			sellNow: depthWant{filled: 1_000_000, total: 4_940_139_641_000, average: 4_940_139.64, worst: 4_721_000, orders: 488},
			note:    []string{"The global PLEX market " + cannotFill + " 1000000 units", "sell orders cover 162936"}, noteLacks: adviceWiden,
		},
	}
}

func TestAQuantityIsWalkedThroughTheRecordedBooks(t *testing.T) {
	t.Parallel()
	for _, q := range append(depthQuestions(), depthQuestionsPLEX()...) {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			in := marketPriceIn{Item: q.item, Hub: q.hub, Region: q.region, Quantity: &q.quantity}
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
			assertNote(t, j.Str(out[fNote]), marketQuestion{note: q.note, noteLacks: q.noteLacks})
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
	got, err := eveMarketPrice(t.Context(), fixtureSession(t), marketPriceIn{Item: itemTritanium})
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
		_, err := eveMarketPrice(t.Context(), fixtureSession(t), marketPriceIn{Item: itemTritanium, Quantity: &quantity})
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

func (b *forgeBook) session(t *testing.T) *session.Session {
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

func priceOf(t *testing.T, a *session.Session, in marketPriceIn) map[string]any {
	t.Helper()
	got, err := eveMarketPrice(t.Context(), a, in)
	if err != nil {
		t.Fatal(err)
	}

	return asMap(t, got)
}

func TestBuyingWalksTheSellOrdersCheapestFirst(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaAsk(4.50, 100_000), jitaAsk(4.00, 10_000), jitaAsk(4.10, 30_000)}}
	out := priceOf(t, book.session(t), marketPriceIn{Item: itemTritanium, Quantity: new(50_000)})
	assertDepthSide(t, out, keyBuyNow, depthWant{filled: 50_000, total: 208_000, average: 4.16, worst: 4.50, orders: 3}, false)
	assertSide(t, out, "best_sell", 4.00)
}

func TestSellingWalksTheBuyOrdersHighestFirst(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaBid(3.80, 40_000), jitaBid(3.90, 20_000)}}
	out := priceOf(t, book.session(t), marketPriceIn{Item: itemTritanium, Quantity: new(50_000)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 50_000, total: 192_000, average: 3.84, worst: 3.80, orders: 2}, false)
}

func TestABookTooThinSaysSoAndPointsAtTheRegion(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaAsk(900_000, 7000), jitaAsk(950_000, 5000)}}
	out := priceOf(t, book.session(t), marketPriceIn{Item: "Rifter", Quantity: new(20_000)})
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
			out := priceOf(t, book.session(t), marketPriceIn{Item: itemTritanium, Quantity: new(volume)})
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
	out := priceOf(t, book.session(t), marketPriceIn{Item: itemTritanium})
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
	first := priceOf(t, a, marketPriceIn{Item: itemTritanium})
	if asked := book.routeAsks.Load(); asked != 2 {
		t.Fatalf("three orders in two systems asked for %d routes", asked)
	}
	second := priceOf(t, a, marketPriceIn{Item: "Rifter"})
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
	out := priceOf(t, a, marketPriceIn{Item: itemTritanium, Quantity: new(1000)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 1000, total: 3860, average: 3.86, worst: 3.80, orders: 2}, false)
	// With 1000 left after the first bid the second one takes them.
	out = priceOf(t, a, marketPriceIn{Item: itemTritanium, Quantity: new(1600)})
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
	out := priceOf(t, book.session(t), marketPriceIn{Item: itemTritanium, Quantity: new(systems * volume)})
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
	out := priceOf(t, book.session(t), marketPriceIn{Item: itemTritanium})
	assertNote(t, j.Str(out[fNote]), marketQuestion{note: []string{"more pages of orders than were read", "may be incomplete"}})
}
