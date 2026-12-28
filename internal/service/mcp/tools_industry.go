package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

func registerIndustry(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_industry_jobs",
		Title:       "Industry jobs",
		Description: "Manufacturing, research, invention and reaction jobs with time remaining.\n\nJobs whose end time has passed show ready: true — they are finished but still need collecting in game. A delivered, cancelled, reverted or paused job has that status as ends_in and is in neither count.\n\nReturns: active_jobs, ready_to_deliver, jobs[] sorted by end time.",
	}), call(tools.IndustryJobs))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_industry_planets",
		Title:       "Planetary colonies",
		Description: "Planetary interaction colonies: where they are and whether they have stalled.\n\nPass detail=true to get extractor_expires_in per colony — anything reading \"expired\" is currently earning nothing.\n\nReturns: colony_count, colonies[].",
	}), call(tools.IndustryPlanets))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_industry_mining",
		Title:       "Mining ledger",
		Description: "Mining ledger for the last ~30 days, aggregated by ore type and valued.\n\nValues use CCP's global average price. Returns: total_estimated_value, top_systems[], ores[] sorted by volume.",
	}), call(tools.IndustryMining))
}
