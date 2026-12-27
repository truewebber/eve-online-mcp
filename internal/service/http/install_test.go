package httpsvc

import (
	"encoding/base64"
	"html"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	exampleEndpoint = "https://eve-mcp.example/mcp"
	publicEndpoint  = "https://eve-mcp.twb.one/mcp"
	chatGPTPlugins  = "https://chatgpt.com/plugins"

	addToClaude   = "Add to Claude"
	addToCursor   = "Add to Cursor"
	addToVSCode   = "Add to VS Code"
	addToLMStudio = "Add to LM Studio"

	underClaude  = "Claude and Claude Code"
	underCursor  = "Cursor and Grok Build"
	underChatGPT = "ChatGPT and Codex"
)

// indexPage is the page a browser gets at "/" of an instance whose PUBLIC_URL is https://eve-mcp.example.
func indexPage(t *testing.T) string {
	t.Helper()
	served := instance(t)
	mux := served.mux

	return getDiscovery(t, mux, "/", "text/html")
}

// anchors are the links a reader can click on a page: where each leads, by its text.
func anchors(page string) map[string]string {
	found := map[string]string{}
	for _, m := range regexp.MustCompile(`<a href="([^"]*)"[^>]*>([^<]*)</a>`).FindAllStringSubmatch(page, -1) {
		found[html.UnescapeString(m[2])] = html.UnescapeString(m[1])
	}

	return found
}

func queryValue(t *testing.T, link, key string) string {
	t.Helper()
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}

	return parsed.Query().Get(key)
}

func TestIndexLinksOpenEachClientWithThisInstancesEndpoint(t *testing.T) {
	t.Parallel()
	links := anchors(indexPage(t))
	for label, want := range map[string]string{
		addToClaude: "https://claude.ai/customize/connectors?connectorName=EVE+Online" +
			"&connectorUrl=https%3A%2F%2Feve-mcp.example%2Fmcp&modal=add-custom-connector",
		addToCursor:   "https://cursor.com/install-mcp?config=eyJ1cmwiOiJodHRwczovL2V2ZS1tY3AuZXhhbXBsZS9tY3AifQ%3D%3D&name=eve",
		addToLMStudio: "https://lmstudio.ai/install-mcp?config=eyJ1cmwiOiJodHRwczovL2V2ZS1tY3AuZXhhbXBsZS9tY3AifQ%3D%3D&name=eve",
		addToVSCode: "https://vscode.dev/redirect?url=vscode%3Amcp%2Finstall%3F%257B%2522name%2522%253A%2522eve%2522" +
			"%252C%2522type%2522%253A%2522http%2522%252C%2522url%2522%253A%2522https%253A%252F%252Feve-mcp.example%252Fmcp%2522%257D",
	} {
		if links[label] != want {
			t.Fatalf("%q leads to\n%s\nwant\n%s", label, links[label], want)
		}
	}
}

func TestInstallLinksCarryTheEndpointInTheFormEachClientReads(t *testing.T) {
	t.Parallel()
	links := anchors(indexPage(t))
	for _, label := range []string{addToCursor, addToLMStudio} {
		config, err := base64.StdEncoding.DecodeString(queryValue(t, links[label], "config"))
		if err != nil || string(config) != `{"url":"`+exampleEndpoint+`"}` {
			t.Fatalf("%q carries config %q (%v)", label, config, err)
		}
	}
	install, encoded, _ := strings.Cut(queryValue(t, links[addToVSCode], "url"), "?")
	server, err := url.QueryUnescape(encoded)
	if err != nil || install != "vscode:mcp/install" || server != `{"name":"eve","type":"http","url":"`+exampleEndpoint+`"}` {
		t.Fatalf("VS Code is sent to %q with %q (%v)", install, server, err)
	}
	if name, address := queryValue(t, links[addToClaude], "connectorName"), queryValue(t, links[addToClaude], "connectorUrl"); name != "EVE Online" || address != exampleEndpoint {
		t.Fatalf("Claude is given the name %q and the address %q", name, address)
	}
}

func TestIndexSendsChatGPTToItsPluginsPageWithTheStepsToFollow(t *testing.T) {
	t.Parallel()
	page := indexPage(t)
	if !slices.Contains(slices.Collect(maps.Values(anchors(page))), chatGPTPlugins) {
		t.Fatalf("no link to %s:\n%s", chatGPTPlugins, page)
	}
	for _, want := range []string{"Add custom MCP server", exampleEndpoint} {
		if !strings.Contains(page, want) {
			t.Fatalf("the page does not name %q:\n%s", want, page)
		}
	}
}

func TestIndexLinksAreHTTPSAndThePageLoadsNothingFromAnotherHost(t *testing.T) {
	t.Parallel()
	page := indexPage(t)
	links := anchors(page)
	if len(links) < 6 {
		t.Fatalf("found only %d links:\n%s", len(links), page)
	}
	for label, link := range links {
		if !strings.HasPrefix(link, "https://") {
			t.Fatalf("%q leads to %q", label, link)
		}
	}
	if loaded := regexp.MustCompile(`<(img|script|iframe)\b`).FindString(page); loaded != "" {
		t.Fatalf("the page has %q:\n%s", loaded, page)
	}
	for _, tag := range regexp.MustCompile(`<(link|meta)\b[^>]*>`).FindAllString(page, -1) {
		for _, m := range regexp.MustCompile(`="(https?://[^"]*)"`).FindAllStringSubmatch(tag, -1) {
			if !strings.HasPrefix(m[1], issuer+"/") {
				t.Fatalf("the page refers to another host in %s", tag)
			}
		}
	}
}

func readme(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile("../../../README.md")
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// headings are the lines of a Markdown document that open a section of the given level, without the marks.
func headings(doc, marks string) []string {
	var found []string
	fenced := false
	for line := range strings.SplitSeq(doc, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if title, ok := strings.CutPrefix(line, marks+" "); ok && !fenced {
			found = append(found, title)
		}
	}

	return found
}

// section is the text under a heading, up to the next heading of the same or a higher level.
func section(t *testing.T, doc, marks, title string) string {
	t.Helper()
	var body []string
	found, inside, fenced := false, false, false
	for line := range strings.SplitSeq(doc, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		level := len(line) - len(strings.TrimLeft(line, "#"))
		heading := !fenced && level > 0 && strings.HasPrefix(line[level:], " ")
		switch {
		case heading && line == marks+" "+title:
			found, inside = true, true
		case heading && level <= len(marks):
			inside = false
		case inside:
			body = append(body, line)
		}
	}
	if !found {
		t.Fatalf("no section %q", title)
	}

	return strings.Join(body, "\n")
}

func TestREADMECarriesTheLinksTheServerBuildsForThePublicInstance(t *testing.T) {
	t.Parallel()
	doc := readme(t)
	links, err := installLinks(publicEndpoint)
	if err != nil || len(links) != 4 {
		t.Fatalf("built %d links: %v", len(links), err)
	}
	for _, link := range links {
		if !strings.Contains(doc, "["+link.Label+"]("+link.URL+")") {
			t.Fatalf("README has no link %q to\n%s", link.Label, link.URL)
		}
	}
	if custom := regexp.MustCompile(`(\]\(|href=")(cursor|vscode|lmstudio)[a-z-]*:`).FindString(doc); custom != "" {
		t.Fatalf("GitHub removes links with this scheme: %q", custom)
	}
}

func TestREADMEOpensWithInstall(t *testing.T) {
	t.Parallel()
	doc := readme(t)
	sections := headings(doc, "##")
	if len(sections) == 0 || sections[0] != "Install" {
		t.Fatalf("the first section is not Install: %v", sections)
	}
	if slices.Contains(sections, "Use the public instance") {
		t.Fatalf("the old section is still there: %v", sections)
	}
	want := []string{
		"Any client", underClaude, underCursor, underChatGPT,
		"VS Code", "LM Studio", "A second character",
	}
	if got := headings(section(t, doc, "##", "Install"), "###"); !slices.Equal(got, want) {
		t.Fatalf("Install has the subsections %v, want %v", got, want)
	}
}

// manualStep is a piece of text an Install subsection must carry.
type manualStep struct {
	subsection string
	text       string
}

func TestREADMEInstallGivesTheManualStepsForEachClient(t *testing.T) {
	t.Parallel()
	install := section(t, readme(t), "##", "Install")
	for _, step := range []manualStep{
		{subsection: underClaude, text: "claude mcp add --transport http eve " + publicEndpoint},
		{subsection: underClaude, text: "Add custom connector"},
		{subsection: underCursor, text: "grok mcp add --transport http eve " + publicEndpoint},
		{subsection: underCursor, text: "~/.cursor/mcp.json"},
		{subsection: underChatGPT, text: "codex mcp add eve --url " + publicEndpoint},
		{subsection: underChatGPT, text: "Add custom MCP server"},
		{subsection: underChatGPT, text: chatGPTPlugins},
		{subsection: "VS Code", text: "MCP: Add Server"},
		{subsection: "LM Studio", text: "Edit mcp.json"},
		{subsection: "Any client", text: publicEndpoint},
	} {
		if body := section(t, install, "###", step.subsection); !strings.Contains(body, step.text) {
			t.Fatalf("%q does not say %q:\n%s", step.subsection, step.text, body)
		}
	}
}
