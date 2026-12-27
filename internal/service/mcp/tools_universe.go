package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerUniverse(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_universe_search",
		Title:       "Search EVE names",
		Description: "Resolve a partial or misspelled name to the exact EVE name and its id.\n\nCall this first whenever you are not certain of a name. ESI matches on prefix, not fuzzily — this tool shortens the prefix and retries.\n\nReturns: one section per requested category, each with total and results[] of {id, name}.",
	}), call(tools.UniverseSearch))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_universe_item",
		Title:       "Item details",
		Description: "Item type reference: group, volume, mass, capacity and description.\n\npackaged_volume_m3 is what hauling maths should use unless the item is assembled. For live cost use eve_market_price.",
	}), call(tools.UniverseItem))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_universe_system",
		Title:       "Solar system",
		Description: "Security status, region, and the last hour of kills and jumps for one system.\n\nReturns: system, region, security_status, security_class, kills and jumps in the last hour.",
	}), call(tools.UniverseSystem))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_universe_route",
		Title:       "Route",
		Description: "Gate-to-gate route between two systems, with the danger profile of each hop.\n\nsafe means the whole route stays in high-security space. Suicide ganking still happens in high-sec — mention avoid for Uedama/Niarja when hauling valuables.",
	}), call(tools.UniverseRoute))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_universe_hotspots",
		Title:       "Kill hotspots",
		Description: "Systems with the most ship and pod kills in the last hour, by name.\n\nHigh npc_kills with low ship kills just means busy ratting. Returns: window, systems[] sorted by player kills.",
	}), call(tools.UniverseHotspots))
}
