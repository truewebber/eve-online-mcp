package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func Instructions() string {
	return instructions + corpInstructions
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

func Register(s *mcp.Server, tools *eve.Tools) {
	registerAccount(s, tools)
	registerCharacter(s, tools)
	registerAssets(s, tools)
	registerWallet(s, tools)
	registerIndustry(s, tools)
	registerMarket(s, tools)
	registerSocial(s, tools)
	registerUniverse(s, tools)
	registerCorp(s, tools)
	registerWrites(s, tools)
}
