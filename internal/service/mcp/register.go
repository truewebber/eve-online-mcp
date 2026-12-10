package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func Instructions() string {
	return eve.Instructions + eve.CorpInstructions
}

// Tools are fixed until the process exits. A redeploy drops the connection,
// so a listChanged stream cannot deliver the change. The client learns the
// new list from tools/list after it reconnects.
func ServerOptions() *mcp.ServerOptions {
	return &mcp.ServerOptions{
		Instructions: Instructions(),
		Capabilities: &mcp.ServerCapabilities{
			Tools: &mcp.ToolCapabilities{},
		},
	}
}

func Register(s *mcp.Server) {
	eve.Register(s)
}
