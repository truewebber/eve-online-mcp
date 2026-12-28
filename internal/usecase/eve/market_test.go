package eve

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	pricedAtJita  = "Jita IV - Moon 4 - Caldari Navy Assembly Plant"
	pricedAtForge = "all of The Forge"
	pricedAtPLEX  = "the global PLEX market"
	noSellAtJita  = "No sell orders at " + pricedAtJita
	noBidReaches  = "no buy orders reach it"
	keyBeyondBand = "beyond_band"
	noPrice       = "—"
	adviceWiden   = "whole_region=true"
	plexOneMarket = "one market for all regions"
	plexIgnored   = "ignored for PLEX"
	itemPLEX      = "PLEX"
	itemTritanium = "Tritanium"
	itemSkillbook = "Spaceship Command"
	itemThanatos  = "Thanatos"
	itemCapsule   = "Capsule"
	regionDomain  = "Domain"
	monthOfDays   = 30
)

// outside is the part of a side beyond the price band: its units and the price it starts at.
type outside struct {
	units int
	next  float64
}

// What a player asks and what the recorded order books (esitest.Catalog, the Snapshot
// specs) say the answer is. Every number here was read from those recordings,
// not computed by the code under test. At a hub the sell side is the orders at the
// station; the buy side is the orders that reach it, by the recorded gate routes.
// A volume is the units within 10% of the best price of its side; the rest is beyond.
type marketQuestion struct {
	name        string
	item        string
	hub         string
	region      string
	wholeRegion bool
	pricedAt    string
	sell, buy   float64 // 0: that side has no orders
	sellVolume  float64
	buyVolume   float64
	// The zero value: that side has nothing beyond the band.
	sellBeyond, buyBeyond outside
	spread                float64 // 0: no spread, a side is missing
	note                  []string
	noteLacks             string
}

func marketQuestions() []marketQuestion {
	return slices.Concat(shipAndMineralQuestions(), blueprintAndSkillbookQuestions(), capitalAndCapsuleQuestions())
}

func shipAndMineralQuestions() []marketQuestion {
	return []marketQuestion{
		{
			// A Perimeter structure bids 46.40M with range 1, one jump from Jita: a seller at
			// Jita 4-4 can take it. The station's own best bid is 46.38M.
			name: "a liquid ship at Jita: the bid of the structure next door reaches the station",
			item: "Drake", pricedAt: pricedAtJita,
			sell: 48_200_000, buy: 46_400_000, sellVolume: 161, buyVolume: 39, spread: 3.73,
			sellBeyond: outside{units: 235, next: 53_080_000}, buyBeyond: outside{units: 66, next: 30_250_000},
		},
		{
			name: "the same ship across the region: four more hulls near the price, the same bids",
			item: "Drake", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 48_200_000, buy: 46_400_000, sellVolume: 165, buyVolume: 39, spread: 3.73,
			sellBeyond: outside{units: 238, next: 53_080_000}, buyBeyond: outside{units: 66, next: 30_250_000},
		},
		{
			// 2.21 is asked at another station in the region; at Jita 4-4 the cheapest is 3.92.
			name: "a mineral at Jita: a cheaper order elsewhere is not the Jita price",
			item: itemTritanium, pricedAt: pricedAtJita,
			sell: 3.92, buy: 3.77, sellVolume: 10_310_235_054, buyVolume: 5_999_804_150, spread: 3.83,
			sellBeyond: outside{units: 3_114_299_407, next: 4.32}, buyBeyond: outside{units: 4_513_991_348, next: 3.39},
		},
	}
}

func blueprintAndSkillbookQuestions() []marketQuestion {
	return []marketQuestion{
		{
			// The bug: 39 sell orders elsewhere in the region used to be shown as the Jita price.
			name: "a blueprint nobody sells at Jita: no price, and a way forward",
			item: "Shield Boost Amplifier I Blueprint", pricedAt: pricedAtJita,
			note: []string{noSellAtJita, noBidReaches, adviceWiden},
		},
		{
			name: "the same blueprint after following the advice",
			item: "Shield Boost Amplifier I Blueprint", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 3_500_000, sellVolume: 70,
		},
		{
			// One sell order at the station; the only buy order sits in a Perimeter structure
			// with range 20, so it reaches Jita 4-4. Neither side has a second price.
			name: "a skillbook sold at Jita and bought from next door",
			item: itemSkillbook, pricedAt: pricedAtJita,
			sell: 29_400, buy: 100, sellVolume: 48, buyVolume: 9983, spread: 99.66,
		},
		{
			// One book is asked at 19,700 elsewhere; the other 8817 start at 29,400, half as much again.
			name: "the same skillbook across the region: one cheap book, the rest beyond the band",
			item: itemSkillbook, wholeRegion: true, pricedAt: pricedAtForge,
			sell: 19_700, buy: 100, sellVolume: 1, buyVolume: 9983, spread: 99.49,
			sellBeyond: outside{units: 8817, next: 29_400},
		},
	}
}

func capitalAndCapsuleQuestions() []marketQuestion {
	return []marketQuestion{
		{
			// Bids reach Jita 4-4, the hulls are sold elsewhere in the region. The best bid, 165M,
			// is from Perimeter with range 40; one more reaches from ten jumps away. The station
			// itself bids 146M, more than 10% below, so one hull is wanted near the price.
			// Without the note a bid reads as the price of a 2.4B ship.
			name: "a capital ship bought at Jita and sold only elsewhere",
			item: itemThanatos, pricedAt: pricedAtJita,
			buy: 165_000_000, buyVolume: 1, buyBeyond: outside{units: 4, next: 146_000_000},
			note: []string{noSellAtJita, adviceWiden}, noteLacks: noBidReaches,
		},
		{
			name: "the same capital across the region",
			item: itemThanatos, wholeRegion: true, pricedAt: pricedAtForge,
			sell: 2_365_000_000, buy: 165_000_000, sellVolume: 12, buyVolume: 1, spread: 93.02,
			buyBeyond: outside{units: 4, next: 146_000_000},
		},
		{
			name: "an item that is never on the market, asked at Jita",
			item: itemCapsule, pricedAt: pricedAtJita,
			note: []string{noSellAtJita, noBidReaches, adviceWiden},
		},
		{
			name: "the same item across the region: nothing wider is left to suggest",
			item: itemCapsule, wholeRegion: true, pricedAt: pricedAtForge,
			note: []string{"No orders in The Forge"}, noteLacks: adviceWiden,
		},
	}
}

// 2379 PLEX are asked above the band, from 6.5M up. Of the 1.19 billion bid for, all but
// a million are bid at 4.713M or lower.
func plexAsksBeyond() outside { return outside{units: 2379, next: 6_500_000} }

func plexBidsBeyond() outside { return outside{units: 1_193_844_791, next: 4_713_000} }

func marketQuestionsElsewhere() []marketQuestion {
	return slices.Concat(plexRegionQuestions(), plexHubQuestions())
}

func plexRegionQuestions() []marketQuestion {
	return []marketQuestion{
		{
			// The best bid, 5.237M, is at a Perimeter structure; Jita 4-4 bids 5.223M.
			// PLEX has no hub filter.
			name: "PLEX: priced on the market all regions share",
			item: itemPLEX, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 160_557, buyVolume: 1_025_956, spread: 4.8,
			sellBeyond: plexAsksBeyond(), buyBeyond: plexBidsBeyond(),
			note: []string{plexOneMarket}, noteLacks: plexIgnored,
		},
		{
			name: "PLEX asked in Domain: the same quote, and the region is said to be ignored",
			item: itemPLEX, region: regionDomain, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 160_557, buyVolume: 1_025_956, spread: 4.8,
			sellBeyond: plexAsksBeyond(), buyBeyond: plexBidsBeyond(),
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX asked across the whole region: the same quote",
			item: itemPLEX, wholeRegion: true, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 160_557, buyVolume: 1_025_956, spread: 4.8,
			sellBeyond: plexAsksBeyond(), buyBeyond: plexBidsBeyond(),
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX with a misspelt region: the region does not matter, the price is still given",
			item: itemPLEX, region: "The Froge", pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 160_557, buyVolume: 1_025_956, spread: 4.8,
			sellBeyond: plexAsksBeyond(), buyBeyond: plexBidsBeyond(),
			note: []string{plexOneMarket, plexIgnored},
		},
	}
}

func plexHubQuestions() []marketQuestion {
	return []marketQuestion{
		{
			name: "PLEX asked at a hub: the same quote, and the hub is said to be ignored",
			item: itemPLEX, hub: hubAmarr, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 160_557, buyVolume: 1_025_956, spread: 4.8,
			sellBeyond: plexAsksBeyond(), buyBeyond: plexBidsBeyond(),
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX with a hub that does not exist: the hub does not matter either",
			item: itemPLEX, hub: "perimeter", pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 160_557, buyVolume: 1_025_956, spread: 4.8,
			sellBeyond: plexAsksBeyond(), buyBeyond: plexBidsBeyond(),
			note: []string{plexOneMarket, plexIgnored},
		},
	}
}

func TestMarketPriceAnswersFromRecordedBooks(t *testing.T) {
	t.Parallel()
	for _, q := range slices.Concat(marketQuestions(), marketQuestionsElsewhere(), marketQuestionsAtHubs()) {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			in := MarketPriceIn{Item: q.item, Hub: q.hub, Region: q.region}
			if q.wholeRegion {
				in.WholeRegion = &q.wholeRegion
			}
			got, err := eveMarketPrice(t.Context(), fixtureSession(t), in)
			if err != nil {
				t.Fatal(err)
			}
			out := asMap(t, got)
			if out[fItem] != q.item || out["priced_at"] != q.pricedAt {
				t.Fatalf("item %v priced_at %v", out[fItem], out["priced_at"])
			}
			assertSide(t, out, "best_sell", q.sell)
			assertSide(t, out, "best_buy", q.buy)
			if j.Float(out["sell_volume_available"]) != q.sellVolume || j.Float(out["buy_volume_wanted"]) != q.buyVolume {
				t.Fatalf("volumes sell %v buy %v", out["sell_volume_available"], out["buy_volume_wanted"])
			}
			if j.Float(out["spread_pct"]) != q.spread {
				t.Fatalf("spread_pct %v", out["spread_pct"])
			}
			if band, has := out[fPriceBandPct]; !has || j.Int(band) != defaultPriceBandPct {
				t.Fatalf("price_band_pct %v", band)
			}
			assertBeyond(t, out, q.sellBeyond, q.buyBeyond)
			assertNote(t, j.Str(out[fNote]), q)
		})
	}
}

func assertSide(t *testing.T, out map[string]any, side string, want float64) {
	t.Helper()
	raw, has := out[side+"_isk"]
	if want == 0 {
		if has || out[side] != noPrice {
			t.Fatalf("%s should be empty: %v / %v", side, out[side], raw)
		}

		return
	}
	if j.Float(raw) != want || out[side] == noPrice {
		t.Fatalf("%s %v / %v, want %v", side, out[side], raw, want)
	}
}

// assertBeyond checks beyond_band: a side is listed only when it has orders outside the band,
// and the field is absent when neither has.
func assertBeyond(t *testing.T, out map[string]any, sell, buy outside) {
	t.Helper()
	beyond, has := out[keyBeyondBand]
	if sell == (outside{}) && buy == (outside{}) {
		if has {
			t.Fatalf("beyond_band with nothing beyond: %v", beyond)
		}

		return
	}
	sides := asMap(t, beyond)
	for side, want := range map[string]outside{"sell": sell, "buy": buy} {
		got, listed := sides[side]
		if want == (outside{}) {
			if listed {
				t.Fatalf("beyond_band.%s with nothing beyond: %v", side, got)
			}

			continue
		}
		row := asMap(t, got)
		if j.Int(row[fUnits]) != want.units || j.Float(row[fNextPrice]) != want.next {
			t.Fatalf("beyond_band.%s %v, want %+v", side, row, want)
		}
	}
}

func assertNote(t *testing.T, note string, q marketQuestion) {
	t.Helper()
	if len(q.note) == 0 && note != "" {
		t.Fatalf("unexpected note %q", note)
	}
	for _, part := range q.note {
		if !strings.Contains(note, part) {
			t.Fatalf("note %q lacks %q", note, part)
		}
	}
	if q.noteLacks != "" && strings.Contains(note, q.noteLacks) {
		t.Fatalf("note %q must not say %q", note, q.noteLacks)
	}
}

// The last 30 rows of the recorded daily history, 2026-11-24 to 2026-12-23.
type historyQuestion struct {
	name        string
	item        string
	region      string
	average     string
	low, high   string
	dailyVolume int
	trend       float64
}

func historyQuestions() []historyQuestion {
	return []historyQuestion{
		{
			name: "a month of PLEX",
			item: itemPLEX, average: "5.05m", low: "4.84m", high: "5.40m", dailyVolume: 1_200_643, trend: 4.13,
		},
		{
			name: "a month of PLEX asked in Domain: the same month",
			item: itemPLEX, region: regionDomain, average: "5.05m", low: "4.84m", high: "5.40m", dailyVolume: 1_200_643, trend: 4.13,
		},
		{
			name: "a month of a mineral: still The Forge, and a falling price reads as falling",
			item: itemTritanium, average: "3.93", low: "3.61", high: "4.27", dailyVolume: 6_244_752_193, trend: -7.11,
		},
	}
}

func TestMarketPriceHistoryFromRecordedDays(t *testing.T) {
	t.Parallel()
	for _, q := range historyQuestions() {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			got, err := eveMarketPrice(t.Context(), fixtureSession(t), MarketPriceIn{Item: q.item, Region: q.region, HistoryDays: monthOfDays})
			if err != nil {
				t.Fatal(err)
			}
			h := asMap(t, asMap(t, got)["history"])
			if j.Int(h["days"]) != monthOfDays || h["average_price"] != q.average || h["period_low"] != q.low || h["period_high"] != q.high {
				t.Fatalf("%+v", h)
			}
			if j.Int(h["daily_volume"]) != q.dailyVolume || j.Float(h["trend_pct"]) != q.trend {
				t.Fatalf("daily_volume %v trend_pct %v", h["daily_volume"], h["trend_pct"])
			}
		})
	}
}

func TestAPriceForANameThatIsNoItemIsRefused(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{}).signIn(t)
	for _, name := range []string{overviewSystemName, "Nobody Home"} {
		_, err := tools.MarketPrice(ctx, MarketPriceIn{Item: name})
		unresolved, named := errors.AsType[UnresolvedError](err)
		if !named || !slices.Equal(unresolved.Names, []string{name}) {
			t.Fatalf("%q: unresolved %v from %v", name, unresolved.Names, err)
		}
	}
}
