package tests

import (
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/j"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	argQuantity = "quantity"
	routePrefix = "/route/"
)

// The recorded Jita book of Tritanium: one ask at 3.92 holds fifty million; the bids are 3.77
// and 3.76 at the station and 3.73 from a Perimeter structure with range 1. Bids with a range
// in jumps sit in four systems, so four gate routes are asked for, once.
func TestMarketDepthThroughTheServer(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	got := marketPrice(t, e, map[string]any{argItem: tritanium, argQuantity: 50_000_000})
	assertWalk(t, j.Map(got["buy_now"]), walked{filled: 50_000_000, total: 196_000_000, average: 3.92, worst: 3.92, orders: 1})
	assertWalk(t, j.Map(got["sell_now"]), walked{filled: 50_000_000, total: 187_184_830.1, average: 3.74, worst: 3.73, orders: 3})
	if j.Float(got["best_sell_isk"]) != 3.92 || j.Float(got["buy_volume_wanted"]) != 10_513_795_498 {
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
func TestBestBuyCountsABidThatReachesTheHub(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	got := marketPrice(t, e, map[string]any{argItem: tritanium, argHub: "dodixie"})
	if j.Float(got["best_buy_isk"]) != 3.02 || j.Float(got["buy_volume_wanted"]) != 958_813_570 {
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
