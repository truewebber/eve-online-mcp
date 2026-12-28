package tests

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func smokedToolNames(tools []*mcp.Tool) []string {
	var names []string
	for _, tool := range tools {
		if skipInSmoke(tool.Name) {
			continue
		}
		names = append(names, tool.Name)
	}
	sort.Strings(names)

	return names
}

// checkSmokeAnswer: a default answer fits the size cap, is JSON and carries no error.
func checkSmokeAnswer(t *testing.T, text string) {
	t.Helper()
	if len(text) > maxDefaultResponseChars {
		t.Fatalf("default response is %d chars, cap %d", len(text), maxDefaultResponseChars)
	}
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, text)
	}
	if m, ok := parsed.(map[string]any); ok {
		if errVal, has := m["error"]; has && errVal != nil && errVal != "" {
			s := fmt.Sprint(errVal)
			if len(s) > errorPreview {
				s = s[:errorPreview]
			}
			t.Fatalf("error %s kind %v", s, m["kind"])
		}
	}
}

// The pilot of this test has what is recorded for him and nothing else: every other list ESI keeps for him is empty.
func pilotWithNothing() map[string]any {
	told := map[string]any{
		"GET /characters/2112000001/clones": json.RawMessage(`{"jump_clones": []}`),
		"GET /characters/2112000001/roles":  json.RawMessage(`{"roles": []}`),
		"GET " + searchPath:                 json.RawMessage(`{"inventory_type": [587]}`),
	}
	for _, list := range []string{
		"blueprints", "contracts", "fittings", "implants", "industry/jobs", "killmails/recent", "loyalty/points",
		"mining", "notifications", "planets", "standings", "wallet/journal",
	} {
		told["GET /characters/2112000001/"+list] = json.RawMessage(`[]`)
	}

	return told
}

func TestReadToolsSmoke(t *testing.T) { //nolint:tparallel // one session is shared across tool calls
	t.Parallel()
	e := openEnvTold(t, pilotWithNothing())
	got, err := e.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	names := smokedToolNames(got.Tools)
	if len(names) == 0 {
		t.Fatal("no read tools")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      name,
				Arguments: smokeArgs(name),
			})
			if err != nil {
				t.Fatal(err)
			}
			checkSmokeAnswer(t, toolText(res))
		})
	}
}
