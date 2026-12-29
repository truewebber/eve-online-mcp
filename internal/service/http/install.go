package httpsvc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"net/url"
	"strings"
)

const (
	serverEntryName     = "eve"
	claudeConnectorName = "EVE Online"

	chatGPTPluginsURL = "https://chatgpt.com/plugins"
)

type installLink struct {
	Label string
	URL   string
}

// mcpJSONEntry is a remote server as Cursor and LM Studio write it in mcp.json.
type mcpJSONEntry struct {
	URL string `json:"url"`
}

// vscodeServer is a remote server as VS Code's install URL takes it.
type vscodeServer struct {
	Name string `json:"name"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

// The links are https because GitHub removes links with a client's own scheme from a README.
func installLinks(endpoint string) ([]installLink, error) {
	entry, err := json.Marshal(mcpJSONEntry{URL: endpoint})
	if err != nil {
		return nil, fmt.Errorf("encode mcp.json entry: %w", err)
	}
	server, err := json.Marshal(vscodeServer{Name: serverEntryName, Type: "http", URL: endpoint})
	if err != nil {
		return nil, fmt.Errorf("encode VS Code server: %w", err)
	}
	config := url.Values{"name": {serverEntryName}, "config": {base64.StdEncoding.EncodeToString(entry)}}
	vscode := url.URL{Scheme: "vscode", Opaque: "mcp/install", RawQuery: url.QueryEscape(string(server))}
	claude := url.Values{
		"modal": {"add-custom-connector"}, "connectorName": {claudeConnectorName}, "connectorUrl": {endpoint},
	}

	return []installLink{
		{Label: "Add to Claude", URL: httpsLink("claude.ai", "/customize/connectors", claude)},
		{Label: "Add to Cursor", URL: httpsLink("cursor.com", "/install-mcp", config)},
		{Label: "Add to VS Code", URL: httpsLink("vscode.dev", "/redirect", url.Values{"url": {vscode.String()}})},
		{Label: "Add to LM Studio", URL: httpsLink("lmstudio.ai", "/install-mcp", config)},
	}, nil
}

func httpsLink(host, path string, query url.Values) string {
	link := url.URL{Scheme: "https", Host: host, Path: path, RawQuery: query.Encode()}

	return link.String()
}

type indexData struct {
	Endpoint          string
	Install           []installLink
	ChatGPT           string
	ExtraRedirects    []string
	LoopbackRedirects bool
	Repo              string
}

func (h *API) indexBody() string {
	endpoint := h.oauth.ResourceURL()
	links, err := installLinks(endpoint)
	if err != nil {
		h.logger.Error("http: install links", "err", err)
	}
	body, err := renderIndex(indexData{
		Endpoint: endpoint, Install: links, ChatGPT: chatGPTPluginsURL, Repo: repoURL(),
		ExtraRedirects: h.oauth.ExtraRedirects(), LoopbackRedirects: h.oauth.LoopbackRedirects(),
	})
	if err != nil {
		h.logger.Error("http: index body", "err", err)
	}

	return body
}

func renderIndex(data indexData) (string, error) {
	tmpl, err := htmltemplate.New("index").Parse(indexHTML)
	if err != nil {
		return "", fmt.Errorf("parse index: %w", err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render index: %w", err)
	}

	return b.String(), nil
}

const indexHTML = `
			<h1>EVE MCP</h1>
			<p>Add this URL to your MCP client. It will show <b>Authentication required</b> and send you to the EVE login.</p>
			<p>MCP endpoint: <code>{{.Endpoint}}</code></p>
			<p class=dim><a href="{{.Repo}}">GitHub</a> · Writes: confirm (mail cap 5/hour)</p>
			<h2>Install</h2>
			<ul>
			{{- range .Install}}
				<li><a href="{{.URL}}">{{.Label}}</a></li>
			{{- end}}
				<li>ChatGPT has no install link: open <a href="{{.ChatGPT}}">chatgpt.com/plugins</a>, press the plus button, choose <b>Add custom MCP server</b> and paste the endpoint.</li>
			</ul>
			<section id=redirects>
			<h2>Accepted redirect URIs</h2>
			{{- if or .LoopbackRedirects .ExtraRedirects}}
			<p>A client can sign in when its OAuth redirect URI is one of these:</p>
			<ul>
			{{- if .LoopbackRedirects}}
				<li>any <code>http://localhost</code> or loopback address, any port: desktop and CLI clients</li>
			{{- end}}
			{{- range .ExtraRedirects}}
				<li><code>{{.}}</code></li>
			{{- end}}
			</ul>
			<p>A client with any other redirect URI is refused until the host of this instance adds it.</p>
			{{- else}}
			<p>This instance accepts no redirect URI: its host has listed none.</p>
			{{- end}}
			</section>`
