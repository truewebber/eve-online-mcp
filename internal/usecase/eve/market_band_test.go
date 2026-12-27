package eve

import (
	"errors"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	keyBestBuy  = "best_buy"
	keyBestSell = "best_sell"
	keyWanted   = "buy_volume_wanted"
	keyOnSale   = "sell_volume_available"
)

// A book with both tails, written because no recorded one has an order exactly on the
// boundary: 42.12 is 10% below the best bid of 46.80 and 110.00 is 10% above the best ask
// of 100.00. Within 10%: bids for 77 units, asks for 35.
func bookWithTails() []bookOrder {
	return []bookOrder{
		jitaBid(46.80, 30), jitaBid(45.00, 40), jitaBid(42.12, 7), jitaBid(42.00, 7), jitaBid(30.00, 5), jitaBid(0.50, 50),
		jitaAsk(100.00, 10), jitaAsk(105.00, 20), jitaAsk(110.00, 5), jitaAsk(110.01, 8), jitaAsk(5056.00, 1),
	}
}

func TestAWalkStopsAtTheBand(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: bookWithTails()}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemDrake, Quantity: new(500)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 77, shortfall: 423, total: 3498.84, average: 45.44, worst: 42.12, orders: 3}, false)
	assertDepthSide(t, out, keyBuyNow, depthWant{filled: 35, shortfall: 465, total: 3650, average: 104.29, worst: 110, orders: 3}, false)
	if j.Int(out[fPriceBandPct]) != defaultPriceBandPct {
		t.Fatalf("price_band_pct %v", out[fPriceBandPct])
	}
	assertNote(t, j.Str(out[fNote]), marketQuestion{note: []string{
		pricedAtJita + " " + cannotFill + " 500 units within 10% of the best price",
		"sell orders cover 35 and 9 more units are asked higher, from 110.01",
		"buy orders cover 77 and 62 more units are bid lower, from 42.00",
		adviceBand, adviceWiden,
	}})
}

func TestTheVolumesCountTheBandAndTheRestIsNamed(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: bookWithTails()}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemDrake})
	assertSide(t, out, keyBestBuy, 46.80)
	assertSide(t, out, keyBestSell, 100)
	if j.Int(out[keyWanted]) != 77 || j.Int(out[keyOnSale]) != 35 {
		t.Fatalf("buy_volume_wanted %v sell_volume_available %v", out[keyWanted], out[keyOnSale])
	}
	assertBeyond(t, out, outside{units: 9, next: 110.01}, outside{units: 62, next: 42.00})
	if note := j.Str(out[fNote]); note != "" {
		t.Fatalf("a quote without a quantity speaks of the band: %q", note)
	}
}

type bandCase struct {
	name                  string
	bandPct               int
	sellNow, buyNow       depthWant
	sellBeyond, buyBeyond outside
}

func TestTheBandIsAsWideAsAsked(t *testing.T) {
	t.Parallel()
	for _, c := range []bandCase{
		{
			name: "25 takes the bid of 42.00 and the ask of 110.01", bandPct: 25,
			sellNow:    depthWant{filled: 84, shortfall: 416, total: 3792.84, average: 45.15, worst: 42.00, orders: 4},
			buyNow:     depthWant{filled: 43, shortfall: 457, total: 4530.08, average: 105.35, worst: 110.01, orders: 4},
			sellBeyond: outside{units: 1, next: 5056}, buyBeyond: outside{units: 55, next: 30},
		},
		{
			name: "0 keeps the best price alone", bandPct: 0,
			sellNow:    depthWant{filled: 30, shortfall: 470, total: 1404, average: 46.80, worst: 46.80, orders: 1},
			buyNow:     depthWant{filled: 10, shortfall: 490, total: 1000, average: 100, worst: 100, orders: 1},
			sellBeyond: outside{units: 34, next: 105}, buyBeyond: outside{units: 109, next: 45},
		},
		{
			// Every bid is within 100% of the best one. An ask is within it up to twice the best.
			name: "100 keeps every bid, and the asks up to twice the best", bandPct: 100,
			sellNow:    depthWant{filled: 139, shortfall: 361, total: 3967.84, average: 28.55, worst: 0.50, orders: 6},
			buyNow:     depthWant{filled: 43, shortfall: 457, total: 4530.08, average: 105.35, worst: 110.01, orders: 4},
			sellBeyond: outside{units: 1, next: 5056},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			book := forgeBook{orders: bookWithTails()}
			out := priceOf(t, book.session(t), MarketPriceIn{Item: itemDrake, Quantity: new(500), PriceBandPct: &c.bandPct})
			assertDepthSide(t, out, keySellNow, c.sellNow, false)
			assertDepthSide(t, out, keyBuyNow, c.buyNow, false)
			assertBeyond(t, out, c.sellBeyond, c.buyBeyond)
			if band, has := out[fPriceBandPct]; !has || j.Int(band) != c.bandPct {
				t.Fatalf("price_band_pct %v", band)
			}
		})
	}
}

// Plain float arithmetic loses each of these: 1.10 less 10% comes out above 0.99, and
// 8.70 or 1.20 plus 10% comes out below 9.57 or 1.32, depending on how it is written.
func TestAnOrderOnTheBoundaryIsInTheBandAtAnyPrice(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]bookOrder{
		{jitaBid(1.10, 100), jitaBid(0.99, 50)},
		{jitaAsk(8.70, 100), jitaAsk(9.57, 50)},
		{jitaAsk(1.20, 100), jitaAsk(1.32, 50)},
	} {
		book := forgeBook{orders: pair[:]}
		out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium})
		if j.Int(out[keyWanted])+j.Int(out[keyOnSale]) != 150 {
			t.Fatalf("best %v, boundary %v: volumes %v and %v", pair[0].price, pair[1].price, out[keyWanted], out[keyOnSale])
		}
		assertBeyond(t, out, outside{}, outside{})
	}
}

func TestABookWithNothingBeyondTheBandSaysNothingOfIt(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{jitaBid(3.80, 500), jitaBid(3.50, 500), jitaAsk(4.00, 500), jitaAsk(4.40, 500)}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium})
	assertBeyond(t, out, outside{}, outside{})
	if band, has := out[fPriceBandPct]; !has || j.Int(band) != defaultPriceBandPct {
		t.Fatalf("price_band_pct %v", band)
	}
	if j.Int(out[keyWanted]) != 1000 || j.Int(out[keyOnSale]) != 1000 {
		t.Fatalf("buy_volume_wanted %v sell_volume_available %v", out[keyWanted], out[keyOnSale])
	}
}

func TestAQuantityTheBandCoversNeedsNoNote(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: bookWithTails()}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemDrake, Quantity: new(30)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 30, total: 1404, average: 46.80, worst: 46.80, orders: 1}, false)
	assertDepthSide(t, out, keyBuyNow, depthWant{filled: 30, total: 3100, average: 103.33, worst: 105, orders: 2}, false)
	if note := j.Str(out[fNote]); note != "" {
		t.Fatalf("note %q", note)
	}
	assertBeyond(t, out, outside{units: 9, next: 110.01}, outside{units: 62, next: 42.00})
}

// A bid of 50.00 at another station in Jita, range "station", does not reach Jita 4-4. Were
// the band measured from it, it would end at 45.00 and hold 70 units, not 77.
func TestTheBandIsMeasuredFromTheBestOrderThatCounts(t *testing.T) {
	t.Parallel()
	elsewhere := bookOrder{buy: true, price: 50.00, volume: 1000, minVolume: 1, location: esitest.JitaMoon5Station, system: esitest.JitaSystem, reach: rangeStation}
	book := forgeBook{orders: append(bookWithTails(), elsewhere)}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemDrake})
	assertSide(t, out, keyBestBuy, 46.80)
	if j.Int(out[keyWanted]) != 77 {
		t.Fatalf("buy_volume_wanted %v", out[keyWanted])
	}
	assertBeyond(t, out, outside{units: 9, next: 110.01}, outside{units: 62, next: 42.00})
}

// 600 go to the first bid and 400 are left: fewer than the second bid takes. The walk goes
// on to the third, inside the band, and never to the bid of 1.00 beyond it.
func TestAMinimumVolumeIsRespectedInsideTheBand(t *testing.T) {
	t.Parallel()
	book := forgeBook{orders: []bookOrder{
		jitaBid(3.90, 600),
		{buy: true, price: 3.85, volume: 5000, minVolume: 1000, location: esitest.JitaStation, system: esitest.JitaSystem, reach: rangeStation},
		jitaBid(3.80, 300),
		jitaBid(1.00, 90_000),
	}}
	out := priceOf(t, book.session(t), MarketPriceIn{Item: itemTritanium, Quantity: new(1000)})
	assertDepthSide(t, out, keySellNow, depthWant{filled: 900, shortfall: 100, total: 3480, average: 3.87, worst: 3.80, orders: 2}, false)
	assertBeyond(t, out, outside{}, outside{units: 90_000, next: 1})
}

func TestABandOutsideZeroToAHundredIsRefused(t *testing.T) {
	t.Parallel()
	for _, bandPct := range []int{-1, 101} {
		_, err := eveMarketPrice(t.Context(), fixtureSession(t), MarketPriceIn{Item: itemTritanium, PriceBandPct: &bandPct})
		var refused ValidationError
		if !errors.As(err, &refused) || refused.Field != fPriceBandPct {
			t.Fatalf("price_band_pct %d: err %v", bandPct, err)
		}
	}
}
