package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

func registerContacts(s *mcp.Server, tools *eve.Tools) {
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_contacts_set",
		Title:       "Set contacts",
		Description: "Add or update contacts with a standing.\n\nA negative standing colours that player red in the overview. Treat it as a visible social act.",
	}, effect{Destructive: true, OpenWorld: false}), call(tools.ContactsSet))
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_contacts_delete",
		Title:       "Delete contacts",
		Description: "Remove contacts from this character's contact list.\n\nDeleting a contact also clears any standing set on them. That is a visible social change, so confirm the names before the second call. It does not block or report anyone.",
	}, effect{Destructive: true, OpenWorld: false}), call(tools.ContactsDelete))
}
