package eve

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	rangeStation = "station"
	rangeSystem  = "solarsystem"
	rangeRegion  = "region"

	// One call looks up the route from at most this many systems: a book can list orders from many.
	maxMeasuredSystems = 25
)

// countedBook holds the orders a quote counts, in the order a trade takes them:
// sell orders cheapest first, buy orders highest first.
type countedBook struct {
	sells, buys []esi.MarketOrder
	// unmeasured counts the buy orders left out because maxMeasuredSystems was reached.
	unmeasured int
}

// countedOrders picks the orders that count at a hub: sell orders placed at its station and
// buy orders that reach it. With no hub every order counts.
func countedOrders(ctx context.Context, a *session.Session, orders []esi.MarketOrder, hub *tradeHub) (countedBook, error) {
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
	measured := map[int]gateDistance{}
	for _, o := range buys {
		reach := reachOf(o, *hub)
		if reach.decided {
			if reach.reaches {
				out.buys = append(out.buys, o)
			}

			continue
		}
		distance, known := measured[o.SystemID]
		if !known {
			if len(measured) == maxMeasuredSystems {
				out.unmeasured++

				continue
			}
			jumps, connected, err := a.Resolver.Jumps(ctx, o.SystemID, hub.SystemID)
			if err != nil {
				return countedBook{}, wrap("countedOrders", err)
			}
			distance = gateDistance{jumps: jumps, connected: connected}
			measured[o.SystemID] = distance
		}
		if distance.connected && distance.jumps <= reach.jumps {
			out.buys = append(out.buys, o)
		}
	}

	return out, nil
}

type gateDistance struct {
	jumps     int
	connected bool
}

// orderReach is whether a buy order reaches a hub. When decided is false the answer depends on
// the gate distance between the order's system and the hub's: the order reaches within jumps.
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

// marketDepth is what a quantity costs to buy and brings when sold, order by order.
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

// walkOrders takes orders in the given sequence until quantity is filled. A buy order that
// accepts no less than min_volume is passed over when less than that is left to sell.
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

// thinBookNote names the sides whose orders exist but do not cover the quantity; a side
// with no orders at all is marketGapNote's to report.
func thinBookNote(in quoteView, depth *marketDepth) string {
	if depth == nil {
		return ""
	}
	var short []string
	if len(in.counted.sells) > 0 && depth.buyNow.filled < depth.quantity {
		short = append(short, fmt.Sprintf("sell orders cover %d", depth.buyNow.filled))
	}
	if len(in.counted.buys) > 0 && depth.sellNow.filled < depth.quantity {
		short = append(short, fmt.Sprintf("buy orders cover %d", depth.sellNow.filled))
	}
	if len(short) == 0 {
		return ""
	}
	where := in.place.pricedAt()

	return fmt.Sprintf("%s cannot fill %d units: %s.", strings.ToUpper(where[:1])+where[1:], depth.quantity, strings.Join(short, ", "))
}
