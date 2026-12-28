package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

func registerCorp(s *mcp.Server, tools *eve.Tools) {
	registerCorpHoldings(s, tools)
	registerCorpActivity(s, tools)
}

func registerCorpHoldings(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_overview",
		Title:       "Corporation overview",
		Description: "The corporation this character is in: ticker, wallets, roles, what you can read.\n\nThe right first call before any other eve_corp_* tool. Location-specific roles do not unlock ESI.\n\nReturns: corporation, ticker, alliance, member_count, ceo, tax_pct, roles, wallets[], available_tools[].",
	}), call(tools.CorpOverview))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_assets_list",
		Title:       "Corporation assets",
		Description: "Corporation assets grouped by station or structure, with an ISK estimate. Needs the Director role. Large corps are truncated after 80 ESI pages.",
	}), call(tools.CorpAssetsList))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_assets_find",
		Title:       "Find corporation assets",
		Description: "Locate a specific item across every corp hangar, container and ship hold. Needs the Director role. Same search as eve_assets_find, but against the shared hangar — personal assets stay on that tool.",
	}), call(tools.CorpAssetsFind))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_blueprints",
		Title:       "Corporation blueprints",
		Description: "Corporation blueprints with material/time efficiency and remaining runs. Needs the Director role. Personal BPOs stay on eve_assets_blueprints.",
	}), call(tools.CorpBlueprints))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_wallet",
		Title:       "Corporation wallet",
		Description: "Corporation ISK: the seven wallet divisions, plus journal and market trades. Needs Accountant or Junior_Accountant. Personal wallet stays on eve_wallet_history.",
	}), call(tools.CorpWallet))
}

func registerCorpActivity(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_orders",
		Title:       "Corporation orders",
		Description: "The corporation's open buy and sell orders. Needs Accountant or Trader. Personal market orders stay on eve_market_orders.",
	}), call(tools.CorpOrders))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_contracts",
		Title:       "Corporation contracts",
		Description: "Contracts issued by or assigned to the corporation. Any member with the corporation-contracts scope can read them. Use outstanding_only to hide finished ones.",
	}), call(tools.CorpContracts))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_industry_jobs",
		Title:       "Corporation industry jobs",
		Description: "Corporation manufacturing, research, invention and reaction jobs. Needs Factory_Manager. Each row names the installer. Personal jobs stay on eve_industry_jobs.",
	}), call(tools.CorpIndustryJobs))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_mining",
		Title:       "Corporation mining",
		Description: "Corporation moon-mining ledger and extraction timers. Accountant unlocks the observer ledger; Station_Manager unlocks extraction timers.",
	}), call(tools.CorpMining))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_killmails",
		Title:       "Corporation killmails",
		Description: "Recent kills and losses involving this corporation. Needs the Director role. Personal killmails stay on eve_social_killmails.",
	}), call(tools.CorpKillmails))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_structures",
		Title:       "Corporation structures",
		Description: "Upwell structures this corporation owns: fuel, state and services. Needs Station_Manager. fuel_expires_in is the one to watch.",
	}), call(tools.CorpStructures))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_corp_members",
		Title:       "Corporation members",
		Description: "Current corporation members, alphabetically. Any member can read the roster. detailed adds ESI roles when this character is a Director.",
	}), call(tools.CorpMembers))
}
