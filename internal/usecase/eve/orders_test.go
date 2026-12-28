package eve

import (
	"encoding/json"
	"testing"
	"testing/synctest"
)

// synctest starts the clock at 2000-01-01T00:00:00Z, and February 2000 has 29 days.
// The pilot sells 50,000 of 100,000 Tritanium at 4.50 in the citadel for 90 days from 22 December,
// sells the last 1,000 of 4,000 Pyerite at 19.00 at Jita 4-4 for 30 days from noon of 31 December,
// and bids 3.50 for 200,000 Tritanium at Amarr for 14 days from 06:00 of 25 December, 700,000 in escrow.
func pilotOrders() json.RawMessage {
	return json.RawMessage(`[
		{"order_id": 1, "type_id": 34, "duration": 90, "issued": "1999-12-22T00:00:00Z", "location_id": 1030000000001, "price": 4.5, "range": "region", "volume_remain": 50000, "volume_total": 100000},
		{"order_id": 2, "type_id": 34, "duration": 14, "escrow": 700000, "is_buy_order": true, "issued": "1999-12-25T06:00:00Z", "location_id": 60008494, "price": 3.5, "range": "station", "volume_remain": 200000, "volume_total": 200000},
		{"order_id": 3, "type_id": 35, "duration": 30, "issued": "1999-12-31T12:00:00Z", "location_id": 60003760, "price": 19, "range": "region", "volume_remain": 1000, "volume_total": 4000}
	]`)
}

func TestOwnOrdersShowBidsThenOffersByItemWithWhatIsLeftAndWhatIsLocked(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := (&pilotESI{told: map[string]any{pilotGets("orders"): pilotOrders()}}).signIn(t)
		got, err := tools.MarketOrders(ctx, MarketOrdersIn{})
		wantJSON(t, answered(t, got, err), `{
			"character": "Fixture Pilot", "open_orders": 3,
			"sell_side_value": "244.00k", "buy_escrow_locked": "700.00k",
			"orders": [
				{"side": "buy", "item": "Tritanium", "price": "3.50", "remaining": 200000, "filled_pct": 0,
					"location": "Amarr VIII (Oris) - Emperor Family Academy", "expires_in": "7d 6h"},
				{"side": "sell", "item": "Pyerite", "price": "19.00", "remaining": 1000, "filled_pct": 75,
					"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "expires_in": "29d 12h"},
				{"side": "sell", "item": "Tritanium", "price": "4.50", "remaining": 50000, "filled_pct": 50,
					"location": "Jita - Fixture Citadel", "expires_in": "80d 0h"}
			],
			"returned": 3, "truncated": false,
			"data_age": "0s old"
		}`)
	})
}

func TestABidInDetailCarriesItsRangeAndEscrow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		tools, ctx := (&pilotESI{told: map[string]any{pilotGets("orders"): pilotOrders()}}).signIn(t)
		got, err := tools.MarketOrders(ctx, MarketOrdersIn{ResponseFormat: formatDetailed, Limit: 2})
		answer := answered(t, got, err)
		wantJSON(t, map[string]any{fOrders: answer[fOrders]}, `{"orders": [
			{"side": "buy", "item": "Tritanium", "price": "3.50", "remaining": 200000, "filled_pct": 0,
				"location": "Amarr VIII (Oris) - Emperor Family Academy", "expires_in": "7d 6h",
				"range": "station", "escrow": "700.00k"},
			{"side": "sell", "item": "Pyerite", "price": "19.00", "remaining": 1000, "filled_pct": 75,
				"location": "Jita IV - Moon 4 - Caldari Navy Assembly Plant", "expires_in": "29d 12h"}
		]}`)
		if answer["open_orders"] != 3.0 || answer["sell_side_value"] != "244.00k" || answer[fTruncated] != true {
			t.Fatalf("the totals are of every order: %+v", answer)
		}
	})
}

func TestACharacterWithoutOrdersHasNoneOpen(t *testing.T) {
	t.Parallel()
	tools, ctx := (&pilotESI{told: map[string]any{pilotGets("orders"): []any{}}}).signIn(t)
	got, err := tools.MarketOrders(ctx, MarketOrdersIn{})
	wantJSON(t, answered(t, got, err), `{
		"character": "Fixture Pilot", "orders": [], "note": "No open market orders.", "data_age": "0s old"
	}`)
}
