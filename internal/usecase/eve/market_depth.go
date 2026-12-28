package eve

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
)

const (
	rangeStation = "station"
	rangeSystem  = "solarsystem"
	rangeRegion  = "region"

	// One call looks up the route from at most this many systems: a book can list orders from many.
	maxMeasuredSystems = 25

	defaultPriceBandPct = 10
	MaxPriceBandPct     = 100
	centsPerISK         = 100
)

type countedBook struct {
	sells, buys []esi.MarketOrder
	unmeasured  int
}

func countedOrders(ctx context.Context, a *actor, orders []esi.MarketOrder, hub *tradeHub) (countedBook, error) {
	var out countedBook
	var buys []esi.MarketOrder
	for _, o := range orders {
		switch {
		case o.Buy:
			buys = append(buys, o)
		case hub == nil || o.LocationID == hub.StationID:
			out.sells = append(out.sells, o)
		}
	}
	sort.SliceStable(out.sells, func(i, k int) bool { return out.sells[i].Price < out.sells[k].Price })
	sort.SliceStable(buys, func(i, k int) bool { return buys[i].Price > buys[k].Price })
	if hub == nil {
		out.buys = buys

		return out, nil
	}
	var err error
	out.buys, out.unmeasured, err = buysReaching(ctx, a, buys, *hub)

	return out, err
}

func buysReaching(ctx context.Context, a *actor, buys []esi.MarketOrder, hub tradeHub) ([]esi.MarketOrder, int, error) {
	var reaching []esi.MarketOrder
	unmeasured := 0
	measured := map[int]gateDistance{}
	for _, o := range buys {
		reach := reachOf(o, hub)
		if reach.decided {
			if reach.reaches {
				reaching = append(reaching, o)
			}

			continue
		}
		distance, known := measured[o.SystemID]
		if !known {
			if len(measured) == maxMeasuredSystems {
				unmeasured++

				continue
			}
			route, err := a.Resolver.Jumps(ctx, o.SystemID, hub.SystemID)
			if err != nil {
				return nil, 0, wrap("buysReaching", err)
			}
			distance = gateDistance{jumps: route.Jumps, connected: route.Connected}
			measured[o.SystemID] = distance
		}
		if distance.connected && distance.jumps <= reach.jumps {
			reaching = append(reaching, o)
		}
	}

	return reaching, unmeasured, nil
}

type gateDistance struct {
	jumps     int
	connected bool
}

type orderReach struct {
	decided bool
	reaches bool
	jumps   int
}

func reachOf(o esi.MarketOrder, hub tradeHub) orderReach {
	switch {
	case o.LocationID == hub.StationID, o.Range == rangeRegion:
		return orderReach{decided: true, reaches: true, jumps: 0}
	case o.Range == rangeStation:
		return orderReach{decided: true, reaches: false, jumps: 0}
	case o.SystemID == hub.SystemID:
		return orderReach{decided: true, reaches: true, jumps: 0}
	case o.Range == rangeSystem:
		return orderReach{decided: true, reaches: false, jumps: 0}
	}
	jumps, err := strconv.Atoi(o.Range)
	if err != nil {
		return orderReach{decided: true, reaches: false, jumps: 0}
	}

	return orderReach{decided: false, reaches: false, jumps: jumps}
}

type bookSide struct {
	inBand []esi.MarketOrder
	beyond []esi.MarketOrder
}

func cutAtBand(orders []esi.MarketOrder, bandPct int) bookSide {
	for i, o := range orders {
		if !withinBand(o, orders[0].Price, bandPct) {
			return bookSide{inBand: orders[:i], beyond: orders[i:]}
		}
	}

	return bookSide{inBand: orders, beyond: nil}
}

// The band is counted in whole hundredths of an ISK, the step of a price: in floats 100.00 plus 10% is
// 110.00000000000001, and an order on the boundary must not depend on which way that falls.
func withinBand(o esi.MarketOrder, best float64, bandPct int) bool {
	price, bestCents := math.Round(o.Price*centsPerISK)*percentScale, math.Round(best*centsPerISK)
	if o.Buy {
		return price >= bestCents*float64(percentScale-bandPct)
	}

	return price <= bestCents*float64(percentScale+bandPct)
}

func beyondBandView(sells, buys bookSide) map[string]any {
	out := map[string]any{}
	if len(sells.beyond) > 0 {
		out["sell"] = map[string]any{fUnits: volumeOf(sells.beyond), fNextPrice: sells.beyond[0].Price}
	}
	if len(buys.beyond) > 0 {
		out["buy"] = map[string]any{fUnits: volumeOf(buys.beyond), fNextPrice: buys.beyond[0].Price}
	}

	return out
}

func bestPrice(orders []esi.MarketOrder) any {
	if len(orders) == 0 {
		return nil
	}

	return orders[0].Price
}

func volumeOf(orders []esi.MarketOrder) int {
	total := 0
	for _, o := range orders {
		total += o.VolumeRemain
	}

	return total
}

type marketDepth struct {
	quantity        int
	buyNow, sellNow bookWalk
}

type bookWalk struct {
	filled   int
	total    float64
	worst    float64
	orders   int
	stations map[int]struct{}
}

func walkOrders(orders []esi.MarketOrder, quantity int) bookWalk {
	walk := bookWalk{stations: map[int]struct{}{}}
	for _, o := range orders {
		left := quantity - walk.filled
		if left == 0 {
			break
		}
		if o.Buy && o.MinVolume > left {
			continue
		}
		take := min(o.VolumeRemain, left)
		walk.filled += take
		walk.total += o.Price * float64(take)
		walk.worst = o.Price
		walk.orders++
		walk.stations[o.LocationID] = struct{}{}
	}

	return walk
}

func depthSideView(walk bookWalk, quantity int, withStations bool) map[string]any {
	out := map[string]any{
		"filled": walk.filled, "total_isk": mathRound(walk.total, decimalPlaces), "total": isk(walk.total),
		"orders_used": walk.orders,
	}
	if walk.filled < quantity {
		out["shortfall"] = quantity - walk.filled
	}
	if walk.filled > 0 {
		out["average_price"] = mathRound(walk.total/float64(walk.filled), decimalPlaces)
		out["worst_price"] = walk.worst
	}
	if withStations {
		out["stations_used"] = len(walk.stations)
	}

	return out
}

func thinBookNote(in quoteView, depth *marketDepth) string {
	if depth == nil {
		return ""
	}
	var short []string
	beyond := false
	if len(in.sells.inBand) > 0 && depth.buyNow.filled < depth.quantity {
		short = append(short, fmt.Sprintf("sell orders cover %d", depth.buyNow.filled)+beyondNote(in.sells, "asked higher"))
		beyond = beyond || len(in.sells.beyond) > 0
	}
	if len(in.buys.inBand) > 0 && depth.sellNow.filled < depth.quantity {
		short = append(short, fmt.Sprintf("buy orders cover %d", depth.sellNow.filled)+beyondNote(in.buys, "bid lower"))
		beyond = beyond || len(in.buys.beyond) > 0
	}
	if len(short) == 0 {
		return ""
	}
	where := in.place.pricedAt()
	note := fmt.Sprintf("%s cannot fill %d units within %d%% of the best price: %s.",
		strings.ToUpper(where[:1])+where[1:], depth.quantity, in.bandPct, strings.Join(short, "; "))
	if beyond && in.bandPct < MaxPriceBandPct {
		note += " Raise price_band_pct to take them."
	}

	return note
}

func beyondNote(side bookSide, how string) string {
	if len(side.beyond) == 0 {
		return ""
	}

	return fmt.Sprintf(" and %d more units are %s, from %s", volumeOf(side.beyond), how, isk(side.beyond[0].Price))
}
