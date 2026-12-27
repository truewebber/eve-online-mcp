package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerMarket(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_market_price",
		Title:       "Market price",
		Description: "Live best buy and sell price for an item, from real orders on the market.\n\nUse this — not the average price in asset or mining results — whenever the answer involves actually buying or selling something. best_sell is what you would pay to buy right now; best_buy is what you would get selling instantly.\n\nThe quote is for one trade hub station: Jita 4-4 unless hub or region says otherwise. priced_at names the place that was priced. Sell orders count when they are at that station. Buy orders count when they reach it: placed there, or placed elsewhere with a range that covers it. A side with no such orders is empty, never filled from elsewhere.\n\nA book has a tail nobody trades against: bids of 0.01 ISK, asks at a thousand times the price. Only orders within price_band_pct of the best price of their side are counted, in the volumes and in the walk; beyond_band says how many units lie outside and at what price they start.\n\nThe best price may cover only a few units. Pass quantity to learn what a real amount costs: buy_now walks the sell orders, sell_now walks the buy orders. What the band does not cover is the shortfall. Fees are not included.\n\nPLEX trades on one market for all regions: hub, region and whole_region do not apply to it.\n\nReturns: priced_at, best_sell, best_buy, spread_pct, volumes, price_band_pct, beyond_band, ccp_average_price, packaged_volume_m3; with quantity also buy_now and sell_now.",
	}), call(tools.MarketPrice))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_market_orders",
		Title:       "Market orders",
		Description: "The character's own open buy and sell orders, with fill progress and expiry.\n\nReturns: open_orders, sell_side_value, buy_escrow_locked, orders[].",
	}), call(tools.MarketOrders))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_market_contracts",
		Title:       "Contracts",
		Description: "Contracts the character issued or was assigned, newest first within the page.\n\nCourier contracts are the ones with a collateral and a reward. Returns: total, outstanding, contracts[], page, total_pages.",
	}), call(tools.MarketContracts))
}
