# Redirect URIs of known MCP clients

An instance accepts a client's OAuth `redirect_uri` in two cases only
([SPEC.md](SPEC.md) §3.1):

- it is listed in `EXTRA_REDIRECT_URIS`, character for character;
- it is a loopback callback and `ALLOW_LOOPBACK_REDIRECTS` is `true`.

The server names no vendor. This page is where a host finds the
callbacks of known clients.

Listing a URI means trusting whoever controls that address to receive
authorization codes for your players. List the clients you want to
serve, not the whole table.

Vendors change callbacks. The log line `oauth: client registration
refused` shows the callback a client asked for.

## Hosted and mobile clients

| Client | Redirect URI | Source | Read |
|---|---|---|---|
| Claude: claude.ai, Desktop, mobile | `https://claude.ai/api/mcp/auth_callback` | [Claude docs, "Callback URLs"](https://claude.com/docs/connectors/building/authentication) | 2026-12-26 |
| Cursor: web and Cloud Agents | `https://www.cursor.com/agents/mcp/oauth/callback` | [Cursor docs, "Static redirect URL"](https://docs.grok.com/build/agents-window/mcp); [Cursor's client metadata](https://cursor.com/oauth/mcp-client.json) | 2026-12-26 |
| Cursor: bot | `https://www.cursor.com/bot/mcp/oauth/callback` | [Cursor's client metadata](https://cursor.com/oauth/mcp-client.json) | 2026-12-26 |
| Grok: connectors | `https://grok.com/connectors-oauth-exchange-code/` | [Cursor's client metadata](https://cursor.com/oauth/mcp-client.json) | 2026-12-26 |
| Cursor: iOS app; the desktop app in some cases | `cursor://anysphere.cursor-mcp/oauth/callback` | Cursor staff on the Cursor forum, threads [178416](https://forum.cursor.com/t/178416) and [165019](https://forum.cursor.com/t/165019). In no Cursor document | 2026-12-26 |
| ChatGPT | `https://chatgpt.com/connector_platform_oauth_redirect` | [OpenAI docs, "Redirect URL"](https://developers.openai.com/plugins/build/auth); [ChatGPT's client metadata](https://chatgpt.com/oauth/client.json) | 2026-12-26 |
| VS Code: remote windows and vscode.dev | `https://vscode.dev/redirect` | [VS Code source, `fetchDynamicRegistration`](https://github.com/microsoft/vscode/blob/bec937b615796a34883bad40427d3127aabb484d/src/vs/base/common/oauth.ts#L967-L976) | 2026-12-26 |
| VS Code Insiders | `https://insiders.vscode.dev/redirect` | same | 2026-12-26 |
| Perplexity | `https://www.perplexity.ai/rest/connections/oauth_callback` | [Perplexity help, "Custom connector OAuth redirect URL"](https://www.perplexity.ai/help-center/en/articles/13915507-adding-custom-remote-connectors) | 2026-12-26 |
| Perplexity Enterprise | `https://enterprise.perplexity.ai/rest/connections/oauth_callback` | same | 2026-12-26 |
| n8n Cloud | `https://oauth.n8n.cloud/oauth2/callback` | [n8n docs, "CIMD on n8n Cloud"](https://docs.n8n.io/administer/manage-credentials/automatic-oauth-client-registration); [n8n Cloud's client metadata](https://oauth.n8n.cloud/client-metadata.json) | 2026-12-26 |
| Gemini Enterprise | `https://vertexaisearch.cloud.google.com/oauth-redirect` | [Google Cloud docs, custom MCP server](https://docs.cloud.google.com/gemini/enterprise/docs/connectors/custom-mcp-server/set-up-custom-mcp-server) | 2026-12-26 |

All of them as one value:

```
EXTRA_REDIRECT_URIS=https://claude.ai/api/mcp/auth_callback,https://www.cursor.com/agents/mcp/oauth/callback,https://www.cursor.com/bot/mcp/oauth/callback,https://grok.com/connectors-oauth-exchange-code/,cursor://anysphere.cursor-mcp/oauth/callback,https://chatgpt.com/connector_platform_oauth_redirect,https://vscode.dev/redirect,https://insiders.vscode.dev/redirect,https://www.perplexity.ai/rest/connections/oauth_callback,https://enterprise.perplexity.ai/rest/connections/oauth_callback,https://oauth.n8n.cloud/oauth2/callback,https://vertexaisearch.cloud.google.com/oauth-redirect
```

## Local clients

These need no entry when `ALLOW_LOOPBACK_REDIRECTS` is `true`.

| Client | Callback it sends | Source | Read |
|---|---|---|---|
| Claude Code | `http://localhost:<port>/callback`, a random port | [Claude docs, "Callback URLs"](https://claude.com/docs/connectors/building/authentication) | 2026-12-26 |
| Codex CLI, the ChatGPT desktop app, the Codex IDE extension | `http://127.0.0.1:<port>/callback`, a random port | [Codex docs](https://learn.chatgpt.com/docs/extend/mcp) | 2026-12-26 |
| Cursor desktop | `http://localhost:8787/callback` | [Cursor docs, "Static redirect URL"](https://docs.grok.com/build/agents-window/mcp) | 2026-12-26 |
| VS Code desktop | `http://127.0.0.1:33418/`, another port when that one is taken | [VS Code source](https://github.com/microsoft/vscode/blob/bec937b615796a34883bad40427d3127aabb484d/src/vs/base/common/oauth.ts#L967-L976) | 2026-12-26 |
| LM Studio | `http://127.0.0.1:33389/mcp-oauth-callback` | [LM Studio docs](https://lmstudio.ai/docs/integrations/mcp-remote) | 2026-12-26 |

Without it a local client works only when its exact callback, port
included, is listed. That rules out the clients that pick a random port.

## Not in the table

- ChatGPT's per-connector callback, `https://chatgpt.com/connector/oauth/{callback_id}`,
  differs per connection and cannot be listed. ChatGPT uses it only with
  a server that does not return `iss`; this server returns it
  ([SPEC.md](SPEC.md) §3.1), so ChatGPT sends the URI in the table.
- `https://cursor.com/agents/mcp/oauth/callback`, without `www`, is in
  no Cursor document. A host who sees it refused in the log can list it.
