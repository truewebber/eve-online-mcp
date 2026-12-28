package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

func registerWriteFittings(s *mcp.Server, tools *eve.Tools) {
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_fitting_save",
		Title:       "Save fitting",
		Description: "Save a ship fitting to the character's in-game fitting list.\n\nDoes not buy, move or fit anything — it stores a template. Unknown module names are rejected before anything is saved.",
	}, effect{Destructive: false, OpenWorld: false}), call(tools.FittingSave))
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_fitting_delete",
		Title:       "Delete fitting",
		Description: "Delete a saved fitting. Permanent — there is no undo in game. The preview names the fitting so the user can confirm before the token is spent.",
	}, effect{Destructive: true, OpenWorld: false}), call(tools.FittingDelete))
}
