package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

func registerAssets(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_assets_list",
		Title:       "Assets",
		Description: "Assets grouped by the station or structure they sit in, with an ISK estimate.\n\nItems nested inside containers and ship holds are rolled up into the station that ultimately holds them. What is aboard the ship the character flies in space is listed, with its hull, in the solar system the ship is in. Valuation uses CCP's global average price per type, not a hub quote. ESI caches assets for a full hour.\n\nReturns: total_estimated_value, total_locations, locations[] sorted by value.",
	}), call(tools.AssetsList))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_assets_find",
		Title:       "Find assets",
		Description: "Locate a specific item across every hangar, container and ship hold.\n\nAnswers \"where did I leave my Orca\" or \"do I still have any Tritanium\". Searches personal assets only. Corporation hangars are eve_corp_assets_find.\n\nReturns: total_units, total_stacks, matches[].",
	}), call(tools.AssetsFind))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_assets_blueprints",
		Title:       "Blueprints",
		Description: "Blueprints with material/time efficiency and remaining runs.\n\nOriginals (BPO) can be used forever and report runs_left absent; copies (BPC) are consumed. Material efficiency (0-10) cuts input materials; time efficiency (0-20) cuts job duration.\n\nReturns: originals, copies, blueprints[] — the counts describe the page\nyou asked for.",
	}), call(tools.AssetsBlueprints))
}
