package tests

import (
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/j"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	argQuantity = "quantity"
	argBand     = "price_band_pct"
	drake       = "Drake"
	routePrefix = "/route/"
)

// The recorded Jita book of Tritanium: one ask at 3.92 holds fifty million; the bids are 3.77
// and 3.76 at the station and 3.73 from a Perimeter structure with range 1. Bids with a range
// in jumps sit in four systems, so four gate routes are asked for, once. Of the 10.5 billion
// units bid for, 6.0 billion are within 10% of the best bid.
func TestMarketDepthThroughTheServer(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	got := marketPrice(t, e, map[string]any{argItem: tritanium, argQuantity: 50_000_000})
	assertWalk(t, j.Map(got["buy_now"]), walked{filled: 50_000_000, total: 196_000_000, average: 3.92, worst: 3.92, orders: 1})
	assertWalk(t, j.Map(got["sell_now"]), walked{filled: 50_000_000, total: 187_184_830.1, average: 3.74, worst: 3.73, orders: 3})
	if j.Float(got["best_sell_isk"]) != 3.92 || j.Float(got["buy_volume_wanted"]) != 5_999_804_150 {
		t.Fatalf("%+v", got)
	}
	if asked := routesAsked(e); len(asked) != 4 {
		t.Fatalf("routes asked: %v", asked)
	}
	marketPrice(t, e, map[string]any{argItem: tritanium, argHub: "jita"})
	if asked := routesAsked(e); len(asked) != 4 {
		t.Fatalf("a second call asked again: %v", asked)
	}
}

// walked is a side that filled the whole quantity at a hub: no shortfall, no stations counted.
type walked struct {
	filled         int
	total          float64
	average, worst float64
	orders         int
}

func assertWalk(t *testing.T, side map[string]any, want walked) {
	t.Helper()
	if j.Int(side["filled"]) != want.filled || j.Float(side["total_isk"]) != want.total || j.Int(side["orders_used"]) != want.orders {
		t.Fatalf("%+v, want %+v", side, want)
	}
	if j.Float(side["average_price"]) != want.average || j.Float(side["worst_price"]) != want.worst {
		t.Fatalf("%+v, want %+v", side, want)
	}
	if _, has := side["stations_used"]; has || side["shortfall"] != nil {
		t.Fatalf("%+v", side)
	}
}

func routesAsked(e *env) []string {
	var paths []string
	for _, req := range e.sent.requests() {
		if req.Method == methodPOST && strings.HasPrefix(req.Path, routePrefix) {
			paths = append(paths, req.Path)
		}
	}

	return paths
}

// At the Dodixie station the best bid is 2.90; a structure one jump away bids 3.02 with range 1.
// The band is measured from 3.02: 654.7 million units are bid for at 2.72 or more.
func TestBestBuyCountsABidThatReachesTheHub(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	got := marketPrice(t, e, map[string]any{argItem: tritanium, argHub: "dodixie"})
	if j.Float(got["best_buy_isk"]) != 3.02 || j.Float(got["buy_volume_wanted"]) != 654_692_603 {
		t.Fatalf("%+v", got)
	}
	if _, has := got["buy_now"]; has {
		t.Fatalf("a walk without a quantity: %+v", got)
	}
}

func TestMarketDepthRefusesAQuantityBelowOne(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	for _, quantity := range []int{0, -3} {
		res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: toolMarket, Arguments: map[string]any{argItem: tritanium, argQuantity: quantity}})
		if err != nil {
			t.Fatal(err)
		}
		if text := toolText(res); !res.IsError || !strings.Contains(text, argQuantity) || !strings.Contains(text, "less than 1") || strings.Contains(text, keyPricedAt) {
			t.Fatalf("quantity %d: %s", quantity, text)
		}
	}
	if sent := e.sent.requests(); len(sent) != 0 {
		t.Fatalf("a refused call reached ESI: %+v", sent)
	}
}

// The recorded Jita book of the Drake: bids for 39 hulls from 46.40M down to 42.00M, then 66
// more from 30.25M down to 500 ISK. Asks for 161 hulls up to 53.00M, then 235 more from 53.08M.
func TestThePriceBandThroughTheServer(t *testing.T) {
	t.Parallel()
	got := marketPrice(t, openEnv(t), map[string]any{argItem: drake, argQuantity: 500})
	assertShort(t, j.Map(got["sell_now"]), short{filled: 39, shortfall: 461, worst: 42_000_000})
	assertShort(t, j.Map(got["buy_now"]), short{filled: 161, shortfall: 339, worst: 53_000_000})
	assertBand(t, got, band{pct: 10, wanted: 39, onSale: 161})
	beyond := j.Map(got["beyond_band"])
	if bids := j.Map(beyond["buy"]); j.Int(bids["units"]) != 66 || j.Float(bids["next_price"]) != 30_250_000 {
		t.Fatalf("beyond_band %+v", beyond)
	}
	if asks := j.Map(beyond["sell"]); j.Int(asks["units"]) != 235 || j.Float(asks["next_price"]) != 53_080_000 {
		t.Fatalf("beyond_band %+v", beyond)
	}
	note := j.Str(got["note"])
	if !strings.Contains(note, "buy orders cover 39 and 66 more units are bid lower, from 30.25m") || !strings.Contains(note, argBand) {
		t.Fatalf("note %q", note)
	}
}

func TestAPriceBandOf100TakesTheWholeBook(t *testing.T) {
	t.Parallel()
	got := marketPrice(t, openEnv(t), map[string]any{argItem: drake, argQuantity: 500, argBand: 100})
	assertShort(t, j.Map(got["sell_now"]), short{filled: 105, shortfall: 395, worst: 500})
	assertBand(t, got, band{pct: 100, wanted: 105, onSale: 396})
	if beyond, has := got["beyond_band"]; has {
		t.Fatalf("beyond_band with the whole book in the band: %v", beyond)
	}
}

// A band of 0 is a value, not a missing one: only the orders at the best price are counted.
func TestAPriceBandOf0KeepsTheBestPriceOnly(t *testing.T) {
	t.Parallel()
	got := marketPrice(t, openEnv(t), map[string]any{argItem: drake, argBand: 0})
	assertBand(t, got, band{pct: 0, wanted: 7, onSale: 1})
}

// short is a side the band did not let fill.
type short struct {
	filled, shortfall int
	worst             float64
}

func assertShort(t *testing.T, side map[string]any, want short) {
	t.Helper()
	if j.Int(side["filled"]) != want.filled || j.Int(side["shortfall"]) != want.shortfall || j.Float(side["worst_price"]) != want.worst {
		t.Fatalf("%+v, want %+v", side, want)
	}
}

// band is the band an answer reports and the units it counts in it.
type band struct {
	pct, wanted, onSale int
}

func assertBand(t *testing.T, got map[string]any, want band) {
	t.Helper()
	if pct, has := got[argBand]; !has || j.Int(pct) != want.pct {
		t.Fatalf("price_band_pct %v, want %d", pct, want.pct)
	}
	if j.Int(got["buy_volume_wanted"]) != want.wanted || j.Int(got["sell_volume_available"]) != want.onSale {
		t.Fatalf("buy_volume_wanted %v sell_volume_available %v, want %+v", got["buy_volume_wanted"], got["sell_volume_available"], want)
	}
}

func TestThePriceBandRefusesAValueOutsideItsBounds(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	for _, pct := range []int{-1, 101} {
		res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: toolMarket, Arguments: map[string]any{argItem: tritanium, argBand: pct}})
		if err != nil {
			t.Fatal(err)
		}
		if text := toolText(res); !res.IsError || !strings.Contains(text, argBand) || strings.Contains(text, keyPricedAt) {
			t.Fatalf("price_band_pct %d: %s", pct, text)
		}
	}
	if sent := e.sent.requests(); len(sent) != 0 {
		t.Fatalf("a refused call reached ESI: %+v", sent)
	}
}
