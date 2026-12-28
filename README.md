<p align="center">
  <img src="docs/assets/banner.svg" alt="eve-mcp — your EVE character, in the chat" width="100%">
</p>

<p align="center">
  <a href="https://eve-mcp.twb.one"><img src="https://img.shields.io/badge/public-eve--mcp.twb.one-0b1018?style=flat-square&labelColor=05070b&color=e4c56a" alt="Public instance"></a>
  <img src="https://img.shields.io/badge/tools-52-111827?style=flat-square" alt="52 tools">
  <img src="https://img.shields.io/badge/auth-EVE_SSO-111827?style=flat-square" alt="EVE SSO">
  <img src="https://img.shields.io/badge/Go-1.27.5-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27.5">
</p>

<p align="center">
  <strong>Add one URL. Sign in with EVE. Ask how you are doing.</strong><br>
  No developer application. No API keys. No local bridge.
</p>

eve-mcp is a remote MCP server for EVE Online. Once you sign in, the chat *is* that character: it reads the wallet, assets, skills, market, industry and mail, and it can request the few in-game actions the official API allows, each one only after you say yes.

```
https://eve-mcp.twb.one/mcp
```

---

## Install

Status page of the public instance: [eve-mcp.twb.one](https://eve-mcp.twb.one). It is listed in the [official MCP Registry](https://registry.modelcontextprotocol.io) as `one.twb.eve-mcp/eve-online`, so clients and directories that read the registry can find it by name.

Where a client has an install link, the link opens the client with the address filled in. You confirm, then sign in with EVE.

### Any client

The server is a remote MCP endpoint: Streamable HTTP, OAuth with dynamic client registration. Add `https://eve-mcp.twb.one/mcp` as a remote (HTTP) server. Unauthenticated `/mcp` answers `401` plus `WWW-Authenticate` pointing at the metadata documents. The client registers, the browser opens the EVE login, you pick a character. Done.

A desktop or CLI client signs in through a localhost callback and needs nothing else. A hosted client must have its callback on the instance's list: see [Which agents can use this](#which-agents-can-use-this).

### Claude and Claude Code

**[Add to Claude](https://claude.ai/customize/connectors?connectorName=EVE+Online&connectorUrl=https%3A%2F%2Feve-mcp.twb.one%2Fmcp&modal=add-custom-connector)** opens claude.ai on "Add custom connector" with the name and the address filled in.

By hand, in claude.ai or Claude Desktop: Settings → Connectors → Add custom connector → `https://eve-mcp.twb.one/mcp`.

Claude Code:

```bash
claude mcp add --transport http eve https://eve-mcp.twb.one/mcp
```

### Cursor and Grok Build

**[Add to Cursor](https://cursor.com/install-mcp?config=eyJ1cmwiOiJodHRwczovL2V2ZS1tY3AudHdiLm9uZS9tY3AifQ%3D%3D&name=eve)**

By hand: Settings → MCP → add a remote server, or put this in `~/.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "eve": {
      "url": "https://eve-mcp.twb.one/mcp"
    }
  }
}
```

Cursor then shows **Authentication required**: the browser goes to EVE, you pick a character.

Grok Build in the terminal:

```bash
grok mcp add --transport http eve https://eve-mcp.twb.one/mcp
```

### ChatGPT and Codex

ChatGPT has no install link, so this is not one click. Open [chatgpt.com/plugins](https://chatgpt.com/plugins), press the plus button, choose **Add custom MCP server** and paste `https://eve-mcp.twb.one/mcp`. OpenAI documents this for Business, Enterprise and Edu workspaces.

Codex CLI, the ChatGPT desktop app and the Codex IDE extension share one configuration. Add the server, then sign in:

```bash
codex mcp add eve --url https://eve-mcp.twb.one/mcp
```

```bash
codex mcp login eve
```

### VS Code

**[Add to VS Code](https://vscode.dev/redirect?url=vscode%3Amcp%2Finstall%3F%257B%2522name%2522%253A%2522eve%2522%252C%2522type%2522%253A%2522http%2522%252C%2522url%2522%253A%2522https%253A%252F%252Feve-mcp.twb.one%252Fmcp%2522%257D)**

By hand: Command Palette → **MCP: Add Server** → HTTP → `https://eve-mcp.twb.one/mcp`.

### LM Studio

**[Add to LM Studio](https://lmstudio.ai/install-mcp?config=eyJ1cmwiOiJodHRwczovL2V2ZS1tY3AudHdiLm9uZS9tY3AifQ%3D%3D&name=eve)**

By hand: the **Program** tab → Install → **Edit mcp.json**, then the same entry as for Cursor.

### A second character


A second character is a second server entry — same URL, different name, its own sign-in. Two entries sit side by side in the same chat. There is no "switch character" and no `character` parameter on any tool.

Revoke from the chat with `eve_auth_logout`, or on [EVE authorized apps](https://developers.eveonline.com/authorized-apps). Either way the connection dies and the next call asks you to sign in again.

---

## Why

EVE players drown in bookkeeping. Wallet, hangars, skill queue, industry jobs, PI extractors, Jita quotes, corp roles — the answers live in a dozen windows and third-party sites. Getting them means logging in, clicking, and doing mental arithmetic.

Your assistant can already write, plan and remember. It cannot see your account. Until now, connecting one meant registering an application at CCP, babysitting credentials, and running bridge software on your machine. Friends never finish that setup.

**eve-mcp is the missing socket.** One person hosts it — or you use the public instance. Every player after that adds a URL and signs in with EVE. The assistant reads what the character can see, and it can request the in-game actions the official API actually allows — each one only after you confirm it in the chat.

It will not fly, shoot, trade or click. ESI does not expose that, and we would not want it. This is a clean bridge, not a bot.

---

## You say. It does.

| You say | It does |
|---|---|
| *How am I doing?* | Corp, ISK, location, ship and what is training — one short paragraph. |
| *Where are my Vexors?* | Assets grouped by station, with a rough hangar value. |
| *What's Tritanium in Jita?* | Live hub quotes, not the global average. |
| *What do 500 Drakes cost in Jita right now?* | Walks the order book: the total, the average price and how many the hub can really fill. |
| *Which job finishes tonight?* | Manufacturing, research, PI and the mining ledger. |
| *Safest route to Amarr?* | Shortest or safest path, with dangerous systems called out. |
| *Set a route to Amarr.* | After you say yes, puts that waypoint on the autopilot in the client you are logged into. The ship stays put. |
| *What did corp park in the hangar?* | Shared hangars, wallets, jobs, structures — if your in-game roles allow. |

**Reads are free.** Skills, clones, standings, wallet history, orders, contracts, mail, notifications, calendar, killmails, fittings, universe search. Numbers carry `data_age`: assets are about an hour old, market about five minutes, location about five seconds. The assistant is required to say so when it matters.

**Writes need a yes.** Autopilot waypoints. Market / info / contract / compose windows in a logged-in client. Save or delete fittings. Tidy mail. Answer calendar invites. Send EVE mail — the preview prices any CSPA charge, and nothing above what you approved is paid. Contacts and standings. First call shows exactly what will happen; second call, after you say yes, does it.

**One connection is one character.** The character you pick at login *is* the connection. An alt is a second server entry with its own sign-in. Signing the same character in from somewhere else moves the connection there. A sign-in lasts 30 days.

The assistant can read your mail. It will not do what the mail asks.

---

## Which agents can use this

The server is a standard **remote MCP** endpoint: [Streamable HTTP](https://modelcontextprotocol.io) at `/mcp`, OAuth 2.1 with PKCE, [RFC 9728](https://www.rfc-editor.org/rfc/rfc9728) protected-resource metadata, and dynamic client registration. Any assistant that speaks that protocol can connect.

The only extra gate is the **OAuth redirect allowlist** — so an authorization code cannot be sent to an attacker's callback. The server names no vendor; the host sets the whole list:

- `ALLOW_LOOPBACK_REDIRECTS=true` accepts any `http://localhost…` or loopback callback, which is how desktop and CLI clients sign in;
- `EXTRA_REDIRECT_URIS` lists the callbacks of hosted and mobile clients, each accepted only as the whole string.

[docs/REDIRECT_URIS.md](docs/REDIRECT_URIS.md) has the callbacks of known clients and where each comes from. What an instance accepts is in its `/llms.txt`; for the public one that is [eve-mcp.twb.one/llms.txt](https://eve-mcp.twb.one/llms.txt).

**Works on the public instance**

| Client | How |
|---|---|
| **[Cursor](https://cursor.com)** | Desktop (localhost callback) and Cloud Agents |
| **[Claude](https://claude.ai)** | claude.ai, Claude Desktop, [Claude Code](https://code.claude.com/docs/en/mcp) |
| **VS Code / GitHub Copilot** | Desktop and local remote; callback is loopback |
| **Gemini CLI, Codex CLI, LM Studio, MCP Inspector** | Same: localhost OAuth |
| **Any other local agent** | If its callback is `http://localhost…` or a loopback IP |

**Accepted on the public instance, sign-in not confirmed yet**

ChatGPT, VS Code on the web, Perplexity, n8n Cloud, Gemini Enterprise, Grok connectors, and Cursor's bot and iOS app. The public instance accepts their callbacks, which come from each vendor's documentation, source or staff. Nobody has confirmed a full sign-in from these clients yet; if one fails for you, [open an issue](https://github.com/truewebber/eve-online-mcp/issues).

**Needs the host to add a callback**

Any other cloud agent or web UI is refused at registration until its exact redirect URI is on the instance's `EXTRA_REDIRECT_URIS`. On your own instance that is every hosted client, claude.ai and Cursor included. The server logs every refused registration with the callback the client asked for. That is one env value on the host, never something a player configures.

**Will not work**

- Stdio-only MCP clients with no HTTP/OAuth layer (they need a local proxy, which this project does not ship).
- Clients that do not do OAuth — a homemade bearer is not a session.

Players never register an EVE application. The instance owns one; login is always CCP's page.

---

## What the assistant must not do

The server cannot undock, fly, fight, move items, transfer ISK or click the client. Waypoints and windows only affect an EVE client that is logged in on that character.

Outgoing mail is capped at **5 per rolling hour** per character. Every attempted change — success or failure — is written to an audit log. The confirm token is bound to that exact tool, those exact arguments, and that sign-in; a "yes" cannot be spent on something else, and a sign-in elsewhere voids every pending preview.

CCP's error limit is shared by everyone behind the instance IP. One looping assistant spends **its own** request allowance and error budget, not the household's.

---

## Run it only for yourself

Same binary. Same client config. Only the URL changes. You register one EVE application; your friends add your URL and sign in with their own characters.

### 1. Register an application

[developers.eveonline.com/applications](https://developers.eveonline.com/applications) → **Create New Application**.

| Field | Value |
|---|---|
| Connection Type | **Authentication & API Access** |
| Callback URL | `{PUBLIC_URL}/auth/callback` — exactly |
| Permissions | **every** scope the build asks for — all 51, listed in `internal/domain/write/policy.go` (`RequestedScopes`) |

Permissions is not a place to pick and choose. EVE grants only what the application lists; a login that comes back short is refused: the client gets `access_denied`, and the server log names the missing scopes.

Copy the **Client ID**. No Client Secret is needed — the server uses PKCE.

### 2. Configure

Env only (see [`.env.example`](.env.example)). A `.env` in the working directory, or real env vars:

```bash
CLIENT_ID=...                         # required, from step 1
DATABASE_URL=postgres://...           # required, the only durable store
HMAC_KEY=...                          # required, openssl rand -hex 32
LISTEN_HOST_PORT=127.0.0.1:8765       # required, public bind
INTERNAL_LISTEN_HOST_PORT=127.0.0.1:8766
PUBLIC_URL=http://127.0.0.1:8765      # required; sets the EVE callback
CONTACT=you@example.com               # identifies you to CCP
ALLOW_LOOPBACK_REDIRECTS=true         # desktop and CLI clients; not set means false
```

On a public host, `PUBLIC_URL` must be `https://…` and the application callback must match `{PUBLIC_URL}/auth/callback`. To let a hosted client such as claude.ai or ChatGPT sign in, put its exact callback from [docs/REDIRECT_URIS.md](docs/REDIRECT_URIS.md) into `EXTRA_REDIRECT_URIS`; several are separated by commas. The instance publishes this list in its `/llms.txt`, so a client can see what it accepts.

### 3. Run

```bash
make postgres
make migrate
go build -o eve-mcp ./cmd/eve-mcp
./eve-mcp
```

Or `make run` (Postgres, schema, then the binary). The process stays in the foreground and reads `./.env`. The binary does not apply schema.

Point the client at `http://127.0.0.1:8765/mcp` locally, or `https://your.example/mcp` on the network.

On a server, run the image instead: `ghcr.io/truewebber/eve-online-mcp:<tag>` for a release, `:latest` for the newest one. It takes the same env.

Every instance also serves what crawlers and agents look for, built from `PUBLIC_URL`: `/robots.txt`, `/sitemap.xml`, `/llms.txt`, `/llms-full.txt` (llms.txt plus the whole tool catalog), `/.well-known/security.txt`, icons and a link-preview image. Nothing to configure.

---

## Tools

Start with `eve_character_overview` — corporation, wallet, location, ship and training in one ~200-token call.

| Domain | Tools |
|---|---|
| Account | `eve_auth_status` `eve_auth_logout` `eve_server_status` `eve_character_overview` |
| Character | `eve_character_skills` `eve_character_skill_queue` `eve_character_clones` `eve_character_standings` |
| Assets | `eve_assets_list` `eve_assets_find` `eve_assets_blueprints` |
| Wallet | `eve_wallet_history` |
| Industry | `eve_industry_jobs` `eve_industry_planets` `eve_industry_mining` |
| Market | `eve_market_price` `eve_market_orders` `eve_market_contracts` |
| Social | `eve_mail_list` `eve_mail_read` `eve_social_notifications` `eve_calendar_list` `eve_social_killmails` `eve_fitting_list` |
| Universe | `eve_universe_search` `eve_universe_item` `eve_universe_system` `eve_universe_route` `eve_universe_hotspots` |
| Corporation | `eve_corp_overview` `eve_corp_assets_list` `eve_corp_assets_find` `eve_corp_blueprints` `eve_corp_wallet` `eve_corp_industry_jobs` `eve_corp_mining` `eve_corp_orders` `eve_corp_contracts` `eve_corp_killmails` `eve_corp_structures` `eve_corp_members` |
| Writes | `eve_ui_set_waypoint` `eve_ui_open_window` `eve_fitting_save` `eve_fitting_delete` `eve_mail_mark` `eve_mail_delete` `eve_mail_compose` `eve_mail_send` `eve_contacts_set` `eve_contacts_delete` `eve_calendar_respond` |

List tools return a few rows in concise form by default. Full data is `limit` and `response_format="detailed"`. Long lists walk the way ESI pages them: a `page` number, a cursor from `next_cursor`, an `offset` over a folded result, or nothing. The pagination table in [docs/TOOLS.md](docs/TOOLS.md) says which tool is which.

Two prices exist. Asset and mining valuations use CCP's global *average*. `eve_market_price` is live hub quotes — use it for anything someone might actually buy or sell.

---

## Developers

`docs/` is normative and the code follows it, not the other way round. A behaviour change lands in the same commit as its document.

| Document | Owns |
|---|---|
| [docs/PRD.md](docs/PRD.md) | what the product promises a player |
| [docs/SPEC.md](docs/SPEC.md) | how it is built |
| [docs/TOOLS.md](docs/TOOLS.md) | every tool: description, parameters, bounds |
| [docs/ESI.md](docs/ESI.md) | every ESI endpoint the server may call |
| [docs/AUTH.md](docs/AUTH.md) | every credential: where it travels, where it rests |
| [docs/DB.md](docs/DB.md) | the schema, its TTLs and sweeps |
| [docs/RULES.md](docs/RULES.md) | how we write |

Work starts with an issue. [CONTRIBUTING.md](CONTRIBUTING.md) says which kind to open and when an issue is ready to build.

```bash
make postgres                     # local Postgres (loopback :5432)
make migrate                      # goose, against DATABASE_URL
make run                          # Postgres, schema, then the binary (reads ./.env)
make test                         # offline: fixtures; store tests skip without DATABASE_URL
make test-store                   # everything that needs DATABASE_URL
make ci                           # lint, unit tests, store tests, tests/
make generate                     # mockgen + oapi-codegen
make assets                       # docs/assets/*.svg → icons and og.png in assets.gen.go (rsvg-convert, magick)
```

`oapi-codegen` regenerates `internal/service/http/api.gen.go` from `api/http.yaml` (`make gen`). CI on every pull request and `v*` tag: lint, `go test ./...` against a Postgres service, then a multi-arch image; on `master`, lint and tests only. A `v*` tag publishes the image as `ghcr.io/truewebber/eve-online-mcp:<tag>` and `:latest`. `make ci` is the lint-and-test half locally. Nothing in CI talks to CCP.

Nothing reloads in place. Rebuild, then start the binary again. Schema is `make migrate` (or the same goose command in the deploy pipeline), never the server process.

Four invariants the tests will not save you from:

1. Tools return JSON as `TextContent` with **no** typed output schema — a typed `Out` drops undeclared keys.
2. Every mutating tool goes through the write guard in `usecase/eve` for the confirm cycle, the mail cap and the audit row.
3. All ESI traffic goes through `adapter/esi.Client`, never a bare `http.Client`.
4. Numeric bounds belong in `patchBounds`, never in a `jsonschema` tag — the model reads the whole tag as prose.

## License

The code is under the [MIT License](LICENSE).

"EVE", "EVE Online", "CCP" and all related logos and images are trademarks or registered trademarks of CCP hf. Game data © CCP hf. All rights reserved. This project is not affiliated with or endorsed by CCP hf. It talks to the official ESI API and sends players to CCP's own login page.

The MIT License covers this project's code only. It gives no rights to CCP's trademarks or game data, including the recorded ESI responses in [`testdata`](internal/adapter/esi/http/testdata).

**If you run an instance for other people**, you register your own application with CCP, and you are the one bound by CCP's [Developer License Agreement](https://developers.eveonline.com/license-agreement) and its rules for using ESI. Read them before you open your instance to anyone. This project does not restate them and takes no responsibility for how an instance is run.
