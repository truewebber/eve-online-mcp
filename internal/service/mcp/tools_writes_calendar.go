package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerCalendar(s *mcp.Server, tools *eve.Tools) {
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_calendar_respond",
		Title:       "Respond to calendar event",
		Description: "Respond to a calendar event invitation on this character.\n\nThe organiser and other invitees see accepted, declined or tentative in-game. This only RSVPs; it does not create, edit or delete events. Confirm before sending an answer the player will have to live with.",
	}, effect{Destructive: true, OpenWorld: false}), call(tools.CalendarRespond))
}
