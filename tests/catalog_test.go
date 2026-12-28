package tests

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type documented struct {
	catalog catalog
	esi     esiDoc
	calls   []esiCall
}

// readDocumented reads docs/TOOLS.md and docs/ESI.md, and the ESI calls the code makes.
func readDocumented(t *testing.T) documented {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	toolsText, err := readDoc(root, docsTOOLS)
	if err != nil {
		t.Fatal(err)
	}
	esiText, err := readDoc(root, docsESI)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := parseTOOLS(toolsText)
	if err != nil {
		t.Fatal(err)
	}
	esi, err := parseESI(esiText)
	if err != nil {
		t.Fatal(err)
	}
	calls, err := extractCalls(root)
	if err != nil {
		t.Fatal(err)
	}

	return documented{catalog: cat, esi: esi, calls: calls}
}

// catalogFindings is where the documents and a running server disagree: tools, instructions, ESI calls.
func catalogFindings(t *testing.T) []finding {
	t.Helper()
	docs := readDocumented(t)
	e := openEnv(t)
	got, err := e.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	served := ""
	if init := e.client.InitializeResult(); init != nil {
		served = init.Instructions
	}
	findings := diffTools(docs.catalog, marshalTools(t, got.Tools))
	findings = append(findings, diffInstructions(docs.catalog.Instructions, served)...)

	return append(findings, diffESI(docs.esi, docs.calls)...)
}

func TestCatalog(t *testing.T) {
	t.Parallel()
	findings := catalogFindings(t)
	if len(findings) == 0 {
		return
	}
	t.Errorf("%d catalogue findings, grouped by tool then field:", len(findings))
	current := ""
	for _, f := range findings {
		if f.Tool != current {
			current = f.Tool
			t.Errorf("--- %s", f.Tool)
		}
		t.Errorf("%s %s", findingOwner(f), formatFinding(f))
	}
}

func TestCatalogT26Clean(t *testing.T) {
	t.Parallel()
	var leftover []finding
	for _, f := range catalogFindings(t) {
		if findingOwner(f) == "T26" {
			leftover = append(leftover, f)
		}
	}
	if len(leftover) == 0 {
		return
	}
	t.Errorf("%d T26 findings remain:", len(leftover))
	for _, f := range leftover {
		t.Errorf("%s", formatFinding(f))
	}
}

func marshalTools(t *testing.T, tools []*mcp.Tool) []map[string]any {
	t.Helper()
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		raw, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}

	return out
}

func findingOwner(f finding) string {
	if isPagingParam(f.Field) {
		return "T27"
	}

	return "T26"
}

func formatFinding(f finding) string {
	switch f.Tool {
	case "instructions":
		q := quotePair(f.Doc, f.Got)

		return "instructions text: " + docsTOOLS + " " + q.Doc + "; " + sideInit + " " + q.Got
	case "esi":
		return "esi " + f.Field + ": " + docsESI + " " + quoteSide(f.Doc) + "; call site " + quoteSide(f.Got)
	default:
		return f.String()
	}
}
