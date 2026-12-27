package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerWrites(s *mcp.Server, tools *eve.Tools) {
	registerWaypoint(s, tools)
	registerOpenWindow(s, tools)
	registerWriteFittings(s, tools)
	registerMailOrganize(s, tools)
	registerMailSend(s, tools)
	registerMailCompose(s, tools)
	registerContacts(s, tools)
	registerCalendar(s, tools)
}
