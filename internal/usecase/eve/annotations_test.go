package eve

import (
	"maps"
	"slices"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/j"
)

const toolCount = 52

// announced is what tools/list says about one tool beyond its name, description and parameters.
type announced struct {
	Title       string
	ReadOnly    bool
	Destructive bool
	OpenWorld   bool
}

// changeWant is one row of the issue's table of tools that change something.
type changeWant struct {
	tool        string
	title       string
	destructive bool
	openWorld   bool
}

func announcedTools(t *testing.T) map[string]announced {
	t.Helper()
	out := map[string]announced{}
	for name, raw := range toolMaps(t, listedTools(t)) {
		annotations := asMap(t, raw["annotations"])
		out[name] = announced{
			Title:       j.Str(raw["title"]),
			ReadOnly:    hint(t, name, annotations, "readOnlyHint"),
			Destructive: hint(t, name, annotations, "destructiveHint"),
			OpenWorld:   hint(t, name, annotations, "openWorldHint"),
		}
	}

	return out
}

func hint(t *testing.T, tool string, annotations map[string]any, name string) bool {
	t.Helper()
	value, ok := annotations[name].(bool)
	if !ok {
		t.Fatalf("%s: %s is %v, not a JSON boolean", tool, name, annotations[name])
	}

	return value
}

func changingTools() []changeWant {
	return []changeWant{
		{tool: "eve_auth_logout", title: "Sign out", destructive: true},
		{tool: write.ToolUISetWaypoint, title: "Set autopilot waypoint", destructive: true},
		{tool: write.ToolUIOpenWindow, title: "Open in-game window"},
		{tool: write.ToolFittingSave, title: "Save fitting"},
		{tool: write.ToolFittingDelete, title: "Delete fitting", destructive: true},
		{tool: write.ToolMailMark, title: "Mark mail read or unread"},
		{tool: write.ToolMailDelete, title: "Delete mail", destructive: true},
		{tool: write.ToolMailCompose, title: "Open mail draft in game"},
		{tool: write.ToolMailSend, title: "Send mail", destructive: true, openWorld: true},
		{tool: write.ToolContactsSet, title: "Set contacts", destructive: true},
		{tool: write.ToolContactsDelete, title: "Delete contacts", destructive: true},
		{tool: write.ToolCalendarRespond, title: "Respond to calendar event", destructive: true},
	}
}

func TestEveryToolHasATitleAndThreeExplicitHints(t *testing.T) {
	t.Parallel()
	tools := toolMaps(t, listedTools(t))
	if len(tools) != toolCount {
		t.Fatalf("%d tools", len(tools))
	}
	titles := map[string]string{}
	for name, tool := range announcedTools(t) {
		annotations := asMap(t, tools[name]["annotations"])
		if tool.Title == "" || annotations["title"] != tool.Title {
			t.Fatalf("%s: title %q, annotations.title %v", name, tool.Title, annotations["title"])
		}
		if other, taken := titles[tool.Title]; taken {
			t.Fatalf("%s and %s share the title %q", name, other, tool.Title)
		}
		titles[tool.Title] = name
		if hint(t, name, annotations, "idempotentHint") {
			t.Fatalf("%s: idempotentHint is true", name)
		}
	}
}

func TestReadToolSaysItOnlyReads(t *testing.T) {
	t.Parallel()
	want := announced{Title: "Wallet history", ReadOnly: true}
	if got := announcedTools(t)["eve_wallet_history"]; got != want {
		t.Fatalf("%+v", got)
	}
}

func TestExactlyTheFortyReadToolsAreReadOnly(t *testing.T) {
	t.Parallel()
	var reads, changes []string
	for name, tool := range announcedTools(t) {
		if !tool.ReadOnly {
			changes = append(changes, name)

			continue
		}
		reads = append(reads, name)
		if tool.Destructive || tool.OpenWorld {
			t.Fatalf("%s only reads and says %+v", name, tool)
		}
	}
	want := make([]string, 0, len(changingTools()))
	for _, row := range changingTools() {
		want = append(want, row.tool)
	}
	slices.Sort(want)
	slices.Sort(changes)
	if len(reads) != toolCount-len(want) || !slices.Equal(changes, want) {
		t.Fatalf("%d read-only tools; tools that change something: %v", len(reads), changes)
	}
}

func TestToolThatChangesSomethingSaysWhatKindOfChange(t *testing.T) {
	t.Parallel()
	tools := announcedTools(t)
	for _, row := range changingTools() {
		want := announced{Title: row.title, Destructive: row.destructive, OpenWorld: row.openWorld}
		if got := tools[row.tool]; got != want {
			t.Fatalf("%s: %+v, want %+v", row.tool, got, want)
		}
	}
}

func TestOnlySendingMailIsOpenWorld(t *testing.T) {
	t.Parallel()
	tools := announcedTools(t)
	maps.DeleteFunc(tools, func(_ string, tool announced) bool { return !tool.OpenWorld })
	if open := slices.Collect(maps.Keys(tools)); !slices.Equal(open, []string{write.ToolMailSend}) {
		t.Fatalf("open-world tools: %v", open)
	}
}
