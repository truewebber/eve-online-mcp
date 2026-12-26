package eve

import (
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

// What a player asks and what the recorded order books (esitest.Catalog, the Snapshot
// specs) say the answer is. Every number here was read from those recordings,
// not computed by the code under test. At a hub the sell side is the orders at the
// station; the buy side is the orders that reach it, by the recorded gate routes.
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
	spread      float64 // 0: no spread, a side is missing
	note        []string
	noteLacks   string
}

func marketQuestions() []marketQuestion {
	return []marketQuestion{
		{
			// A Perimeter structure bids 46.40M with range 1, one jump from Jita: a seller at
			// Jita 4-4 can take it. The station's own best bid is 46.38M.
			name: "a liquid ship at Jita: the bid of the structure next door reaches the station",
			item: "Drake", pricedAt: pricedAtJita,
			sell: 48_200_000, buy: 46_400_000, sellVolume: 396, buyVolume: 105, spread: 3.73,
		},
		{
			name: "the same ship across the region: one more seller, the same bids",
			item: "Drake", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 48_200_000, buy: 46_400_000, sellVolume: 403, buyVolume: 105, spread: 3.73,
		},
		{
			// 2.21 is asked at another station in the region; at Jita 4-4 the cheapest is 3.92.
			name: "a mineral at Jita: a cheaper order elsewhere is not the Jita price",
			item: itemTritanium, pricedAt: pricedAtJita,
			sell: 3.92, buy: 3.77, sellVolume: 13_424_534_461, buyVolume: 10_513_795_498, spread: 3.83,
		},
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
			// with range 20, so it reaches Jita 4-4.
			name: "a skillbook sold at Jita and bought from next door",
			item: itemSkillbook, pricedAt: pricedAtJita,
			sell: 29_400, buy: 100, sellVolume: 48, buyVolume: 9983, spread: 99.66,
		},
		{
			name: "the same skillbook across the region",
			item: itemSkillbook, wholeRegion: true, pricedAt: pricedAtForge,
			sell: 19_700, buy: 100, sellVolume: 8818, buyVolume: 9983, spread: 99.49,
		},
		{
			// Bids reach Jita 4-4, the hulls are sold elsewhere in the region. The best bid, 165M,
			// is from Perimeter with range 40; one more reaches from ten jumps away. The station
			// itself bids 146M. Without the note a bid reads as the price of a 2.4B ship.
			name: "a capital ship bought at Jita and sold only elsewhere",
			item: itemThanatos, pricedAt: pricedAtJita,
			buy: 165_000_000, buyVolume: 5,
			note: []string{noSellAtJita, adviceWiden}, noteLacks: noBidReaches,
		},
		{
			name: "the same capital across the region",
			item: itemThanatos, wholeRegion: true, pricedAt: pricedAtForge,
			sell: 2_365_000_000, buy: 165_000_000, sellVolume: 12, buyVolume: 5, spread: 93.02,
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

func marketQuestionsElsewhere() []marketQuestion {
	return []marketQuestion{
		{
			// The best bid, 5.237M, is at a Perimeter structure; Jita 4-4 bids 5.223M.
			// PLEX has no hub filter.
			name: "PLEX: priced on the market all regions share",
			item: itemPLEX, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 162_936, buyVolume: 1_194_870_747, spread: 4.8,
			note: []string{plexOneMarket}, noteLacks: plexIgnored,
		},
		{
			name: "PLEX asked in Domain: the same quote, and the region is said to be ignored",
			item: itemPLEX, region: regionDomain, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 162_936, buyVolume: 1_194_870_747, spread: 4.8,
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX asked across the whole region: the same quote",
			item: itemPLEX, wholeRegion: true, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 162_936, buyVolume: 1_194_870_747, spread: 4.8,
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX with a misspelt region: the region does not matter, the price is still given",
			item: itemPLEX, region: "The Froge", pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 162_936, buyVolume: 1_194_870_747, spread: 4.8,
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX asked at a hub: the same quote, and the hub is said to be ignored",
			item: itemPLEX, hub: hubAmarr, pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 162_936, buyVolume: 1_194_870_747, spread: 4.8,
			note: []string{plexOneMarket, plexIgnored},
		},
		{
			name: "PLEX with a hub that does not exist: the hub does not matter either",
			item: itemPLEX, hub: "perimeter", pricedAt: pricedAtPLEX,
			sell: 5_501_000, buy: 5_237_000, sellVolume: 162_936, buyVolume: 1_194_870_747, spread: 4.8,
			note: []string{plexOneMarket, plexIgnored},
		},
	}
}

func TestMarketPriceAnswersFromRecordedBooks(t *testing.T) {
	t.Parallel()
	for _, q := range slices.Concat(marketQuestions(), marketQuestionsElsewhere(), marketQuestionsAtHubs()) {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			in := marketPriceIn{Item: q.item, Hub: q.hub, Region: q.region}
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
			got, err := eveMarketPrice(t.Context(), fixtureSession(t), marketPriceIn{Item: q.item, Region: q.region, HistoryDays: monthOfDays})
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
