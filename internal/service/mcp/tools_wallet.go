package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

func registerWallet(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_wallet_history",
		Title:       "Wallet history",
		Description: "Where the ISK went: journal entries and market trades, with totals by category.\n\nThe current balance is not here — eve_character_overview already carries it. ESI keeps roughly the last 30 days. The by_category summary is computed over the whole window, not just the returned rows.\n\nReturns: period, totals, by_category[], and journal[] / transactions[] depending on kind.",
	}), call(tools.WalletHistory))
}
