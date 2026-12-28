package tests

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

func TestConfirmCycleDoesNotDependOnTheAnnotations(t *testing.T) {
	t.Parallel()
	e := openEnvTold(t, map[string]any{"GET /characters/2112000001/mail/1": json.RawMessage(`{
		"subject": "example", "from": 196379789, "timestamp": "2026-08-18T00:00:00Z", "body": "o7", "read": false, "labels": [1],
		"recipients": [{"recipient_id": 2112000001, "recipient_type": "character"}]
	}`)})
	listed, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: "eve_mail_list", Arguments: map[string]any{"limit": 1}})
	if err != nil {
		t.Fatal(err)
	}
	mails := j.Maps(parseTool(t, listed)["mails"])
	if len(mails) == 0 {
		t.Fatal("eve_mail_list returned no mail")
	}
	res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "eve_mail_delete",
		Arguments: map[string]any{"mail_id": j.Int(mails[0]["mail_id"])},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := parseTool(t, res)
	if j.Str(out["status"]) != needsConfirm || j.Str(out["confirm_token"]) == "" {
		t.Fatalf("%+v", out)
	}
	for _, req := range e.sent.requests() {
		if req.Method == methodDELETE || (strings.Contains(req.Path, "/mail") && req.Method != methodGET) {
			t.Fatalf("a preview sent %s %s", req.Method, req.Path)
		}
	}
}

func TestCatalogueCheckCatchesAHintThatDiffersFromTheDocument(t *testing.T) {
	t.Parallel()
	const tool = "eve_fitting_delete"
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	text, err := readDoc(root, docsTOOLS)
	if err != nil {
		t.Fatal(err)
	}
	stated := "*Title: Delete fitting. Annotations: readOnlyHint=false, destructiveHint=true, openWorldHint=false.*"
	if strings.Count(text, stated) != 1 {
		t.Fatalf("%s does not state the hints of %s as expected", docsTOOLS, tool)
	}
	doc, err := parseTOOLS(strings.Replace(text, stated, strings.Replace(stated, "destructiveHint=true", "destructiveHint=false", 1), 1))
	if err != nil {
		t.Fatal(err)
	}
	e := openEnv(t)
	got, err := e.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	want := []finding{{Tool: tool, Field: hintDestructive, Doc: "false", Got: boolTrue}}
	if findings := diffTools(doc, marshalTools(t, got.Tools)); !slices.Equal(findings, want) {
		t.Fatalf("findings %v", findings)
	}
}
