package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerWaypoint(s *mcp.Server, tools *eve.Tools) {
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_ui_set_waypoint",
		Title:       "Set autopilot waypoint",
		Description: "Set an autopilot waypoint in the running game client.\n\nThis only moves the route marker on the map. It never undocks, flies or activates autopilot. Default clear_other_waypoints=true wipes a route the player may have spent time building.",
	}, effect{Destructive: true, OpenWorld: false}), call(tools.UISetWaypoint))
}

func registerOpenWindow(s *mcp.Server, tools *eve.Tools) {
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_ui_open_window",
		Title:       "Open in-game window",
		Description: "Open a window in the running game client.\n\nGood for handing something off to the player. Changes nothing in game and costs nothing.\n\nA `window` outside the three values is refused with the list of accepted ones — it never falls back to one of them. For a pre-filled mail window, that is eve_mail_compose.",
	}, effect{Destructive: false, OpenWorld: false}), call(tools.UIOpenWindow))
}
