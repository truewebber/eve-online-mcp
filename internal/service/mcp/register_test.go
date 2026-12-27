package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testImpl      = "test"
	listenTimeout = time.Second
)

func TestCapabilitiesWithoutTools(t *testing.T) {
	t.Parallel()
	cs := connectMCP(t, false, nil)
	assertCapabilities(t, cs.InitializeResult())
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 0 {
		t.Fatalf("tools %d", len(tools.Tools))
	}
}

func TestCapabilitiesWithTools(t *testing.T) {
	t.Parallel()
	cs := connectMCP(t, true, nil)
	assertCapabilities(t, cs.InitializeResult())
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) == 0 {
		t.Fatal("tools/list is empty")
	}
}

func TestListChangeListenReturns(t *testing.T) {
	t.Parallel()
	cs := connectMCP(t, true, &sdkmcp.ClientOptions{
		ToolListChangedHandler:     func(context.Context, *sdkmcp.ToolListChangedRequest) {},
		PromptListChangedHandler:   func(context.Context, *sdkmcp.PromptListChangedRequest) {},
		ResourceListChangedHandler: func(context.Context, *sdkmcp.ResourceListChangedRequest) {},
	})
	assertCapabilities(t, cs.InitializeResult())
	if _, err := cs.ListTools(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestResourceSubscribeReturns(t *testing.T) {
	t.Parallel()
	cs := connectMCP(t, true, nil)
	ctx, cancel := context.WithTimeout(t.Context(), listenTimeout)
	defer cancel()
	if err := cs.Subscribe(ctx, &sdkmcp.SubscribeParams{URI: "esi://status"}); err != nil {
		t.Fatal(err)
	}
}

func connectMCP(t *testing.T, register bool, opts *sdkmcp.ClientOptions) *sdkmcp.ClientSession {
	t.Helper()
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "eve-online", Version: testImpl}, ServerOptions())
	if register {
		Register(server, testTools(t))
	}
	serverSide, clientSide := sdkmcp.NewInMemoryTransports()
	session, err := server.Connect(t.Context(), serverSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: testImpl, Version: testImpl}, opts)
	ctx, cancel := context.WithTimeout(t.Context(), listenTimeout)
	t.Cleanup(cancel)
	cs, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

func assertCapabilities(t *testing.T, init *sdkmcp.InitializeResult) {
	t.Helper()
	if init == nil || init.Capabilities == nil || init.Capabilities.Tools == nil {
		t.Fatalf("initialize %+v", init)
	}
	caps := init.Capabilities
	if caps.Tools.ListChanged {
		t.Fatal("tools.listChanged is set")
	}
	if caps.Prompts != nil || caps.Resources != nil || caps.Completions != nil {
		t.Fatalf("extra capabilities %+v", caps)
	}
	raw, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"logging"`)) || bytes.Contains(raw, []byte("listChanged")) {
		t.Fatalf("capabilities %s", raw)
	}
	if !bytes.Contains(raw, []byte(`"tools"`)) {
		t.Fatalf("capabilities %s", raw)
	}
}
