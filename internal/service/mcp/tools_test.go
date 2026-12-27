package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testCharacterID = 2112625428
	testSessionID   = 1
)

func testTools(t *testing.T) *eve.Tools {
	t.Helper()

	return toolsOver(t, mocks.NewMockESIClient(gomock.NewController(t)))
}

func toolsOver(t *testing.T, esiClient *mocks.MockESIClient) *eve.Tools {
	t.Helper()
	ctrl := gomock.NewController(t)
	resolver := mocks.NewMockESIResolver(ctrl)
	resolver.EXPECT().ForUser(gomock.Any()).Return(resolver).AnyTimes()
	esiClient.EXPECT().ForUser(gomock.Any()).Return(esiClient).AnyTimes()
	tools, err := eve.New(eve.Options{
		ESI:       esiClient,
		Resolver:  resolver,
		Confirms:  mocks.NewMockConfirmRepository(ctrl),
		Mutations: mocks.NewMockMutationRepository(ctrl),
		Logger:    mocks.QuietLogger(ctrl),
	})
	if err != nil {
		t.Fatal(err)
	}

	return tools
}

func signedIn(t *testing.T) context.Context {
	t.Helper()
	ctrl := gomock.NewController(t)
	runtime, err := session.Open(session.Options{
		SSO:        mocks.NewMockSSOClient(ctrl),
		Characters: mocks.NewMockCharacterRepository(ctrl),
		Sessions:   mocks.NewMockSessionRepository(ctrl),
		Codes:      mocks.NewMockAuthcodeRepository(ctrl),
		WithinTx:   func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
		Logger:     mocks.QuietLogger(ctrl),
	})
	if err != nil {
		t.Fatal(err)
	}

	return session.With(t.Context(), runtime.ForCharacter(testCharacterID, testSessionID))
}

type refused struct {
	body map[string]any
	raw  string
}

// refusedWith is the answer to a tool call whose ESI read failed with cause.
func refusedWith(t *testing.T, cause error) refused {
	t.Helper()
	esiClient := mocks.NewMockESIClient(gomock.NewController(t))
	esiClient.EXPECT().Get(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(esi.Result{}, cause)
	res, _, err := call(toolsOver(t, esiClient).ServerStatus)(signedIn(t), nil, eve.NoArgs{})
	if err != nil {
		t.Fatalf("%v: %v", cause, err)
	}
	raw := toolText(res)
	var body map[string]any
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("answer %s: %v", raw, err)
	}

	return refused{body: body, raw: raw}
}

func toolText(result *mcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range result.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}

	return b.String()
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}

	return out
}
