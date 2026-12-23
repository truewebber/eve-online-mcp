package eve

import (
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	pricedAtJita  = "Jita IV-4"
	pricedAtForge = "all of The Forge"
	noPrice       = "—"
	adviceWiden   = "whole_region=true"
)

// What a player asks and what the order books recorded from The Forge on 2026-12-23
// (esitest.Catalog, the Snapshot specs) say the answer is. Every number here was read
// from those recordings by hand, not computed by the code under test.
type marketQuestion struct {
	name        string
	item        string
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
			// A Perimeter structure bids 46.40M; the station's best bid is 46.38M.
			name: "a liquid ship at Jita: the structure next door does not set the price",
			item: "Drake", pricedAt: pricedAtJita,
			sell: 48_200_000, buy: 46_380_000, sellVolume: 396, buyVolume: 79, spread: 3.78,
		},
		{
			name: "the same ship across the region: the structure's bid counts",
			item: "Drake", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 48_200_000, buy: 46_400_000, sellVolume: 403, buyVolume: 105, spread: 3.73,
		},
		{
			// 2.21 is asked at another station in the region; at Jita 4-4 the cheapest is 3.92.
			name: "a mineral at Jita: a cheaper order elsewhere is not the Jita price",
			item: "Tritanium", pricedAt: pricedAtJita,
			sell: 3.92, buy: 3.77, sellVolume: 13_424_534_461, buyVolume: 6_662_339_513, spread: 3.83,
		},
		{
			// The bug: 39 sell orders elsewhere in the region used to be shown as the Jita price.
			name: "a blueprint nobody sells at Jita: no price, and a way forward",
			item: "Shield Boost Amplifier I Blueprint", pricedAt: pricedAtJita,
			note: []string{"No orders at Jita IV-4", adviceWiden},
		},
		{
			name: "the same blueprint after following the advice",
			item: "Shield Boost Amplifier I Blueprint", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 3_500_000, sellVolume: 70,
		},
		{
			// One sell order at the station; the only buy order sits in a Perimeter structure.
			name: "a skillbook sold at Jita and bought only elsewhere",
			item: "Spaceship Command", pricedAt: pricedAtJita,
			sell: 29_400, sellVolume: 48,
			note: []string{"No buy orders at Jita IV-4", adviceWiden},
		},
		{
			name: "the same skillbook across the region",
			item: "Spaceship Command", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 19_700, buy: 100, sellVolume: 8818, buyVolume: 9983, spread: 99.49,
		},
		{
			// Bids stand at Jita 4-4, the hulls are sold elsewhere in the region.
			// Without the note a 146M bid reads as the price of a 2.4B ship.
			name: "a capital ship bought at Jita and sold only elsewhere",
			item: "Thanatos", pricedAt: pricedAtJita,
			buy: 146_000_000, buyVolume: 3,
			note: []string{"No sell orders at Jita IV-4", adviceWiden},
		},
		{
			name: "the same capital across the region",
			item: "Thanatos", wholeRegion: true, pricedAt: pricedAtForge,
			sell: 2_365_000_000, buy: 165_000_000, sellVolume: 12, buyVolume: 5, spread: 93.02,
		},
		{
			name: "an item that is never on the market, asked at Jita",
			item: "Capsule", pricedAt: pricedAtJita,
			note: []string{"No orders at Jita IV-4", adviceWiden},
		},
		{
			name: "the same item across the region: nothing wider is left to suggest",
			item: "Capsule", wholeRegion: true, pricedAt: pricedAtForge,
			note: []string{"No orders in The Forge"}, noteLacks: adviceWiden,
		},
	}
}

func TestMarketPriceAnswersFromRecordedBooks(t *testing.T) {
	t.Parallel()
	for _, q := range marketQuestions() {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			in := marketPriceIn{Item: q.item}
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
