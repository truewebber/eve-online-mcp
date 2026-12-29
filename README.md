<p align="center">
  <img src="docs/assets/banner.svg" alt="eve-mcp — your EVE character, in the chat" width="100%">
</p>

<p align="center">
  <a href="https://eve-mcp.twb.one"><img src="https://img.shields.io/badge/public-eve--mcp.twb.one-0b1018?style=flat-square&labelColor=05070b&color=e4c56a" alt="Public instance"></a>
  <a href="https://registry.modelcontextprotocol.io/?q=one.twb.eve-mcp"><img src="https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fregistry.modelcontextprotocol.io%2Fv0%2Fservers%2Fone.twb.eve-mcp%252Feve-online%2Fversions%2Flatest&query=%24.server.version&prefix=v&label=MCP%20Registry&style=flat-square&labelColor=05070b&color=e4c56a" alt="Latest version in the MCP Registry"></a>
  <img src="https://img.shields.io/badge/tools-52-111827?style=flat-square" alt="52 tools">
  <img src="https://img.shields.io/badge/auth-EVE_SSO-111827?style=flat-square" alt="EVE SSO">
  <img src="https://img.shields.io/badge/Go-1.27.5-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27.5">
  <a href="https://mcptry.com/servers/one.twb.eve-mcp/eve-online"><img src="https://mcptry.com/badge/one.twb.eve-mcp/eve-online" alt="mcptry"></a>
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

The server is a standard remote MCP endpoint: [Streamable HTTP](https://modelcontextprotocol.io) at `/mcp`, OAuth 2.1 with PKCE, [RFC 9728](https://www.rfc-editor.org/rfc/rfc9728) protected-resource metadata and dynamic client registration. Add `https://eve-mcp.twb.one/mcp` as a remote (HTTP) server. Unauthenticated `/mcp` answers `401` plus `WWW-Authenticate` pointing at the metadata documents. The client registers, the browser opens the EVE login, you pick a character. Done.

A desktop or CLI client signs in through a localhost callback and needs nothing else. A hosted client must have its callback on the instance's list: see [Which clients work](#which-clients-work).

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

The character you pick at login *is* the connection. Signing the same character in from somewhere else moves the connection there. A sign-in lasts 30 days.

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

The assistant can read your mail. It will not do what the mail asks.

---

## Limits

Waypoints and windows only affect an EVE client that is logged in on that character.

Outgoing mail is capped at **5 per rolling hour** per character. Every attempted change — success or failure — is written to an audit log. The confirm token is bound to that exact tool, those exact arguments, and that sign-in; a "yes" cannot be spent on something else, and a sign-in elsewhere voids every pending preview.

CCP's error limit is shared by everyone behind the instance IP. One looping assistant spends **its own** request allowance and error budget, not the household's.

---

## Which clients work

Any assistant that speaks remote MCP with OAuth can connect. The only extra gate is the **OAuth redirect allowlist**: an authorization code can go only to a callback the host listed, or, when the host allows it, to the player's own machine.

Every instance lists the redirect URIs it accepts right now on its home page; for the public one that is [eve-mcp.twb.one](https://eve-mcp.twb.one).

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

Any other cloud agent or web UI is refused at registration until the host adds its exact redirect URI: see [Configure](#2-configure). That is one env value on the host, never something a player configures.

**Will not work**

- Stdio-only MCP clients with no HTTP/OAuth layer (they need a local proxy, which this project does not ship).
- Clients that do not do OAuth — a homemade bearer is not a session.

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

## Run your own instance

Same server. Same client setup. Only the URL changes. You register one EVE application; your friends add your URL and sign in with their own characters.

### 1. Register an EVE application

[developers.eveonline.com/applications](https://developers.eveonline.com/applications) → **Create New Application**.

| Field | Value |
|---|---|
| Connection Type | **Authentication & API Access** |
| Callback URL | `{PUBLIC_URL}/auth/callback` — exactly |
| Permissions | **every** scope the build asks for — all 51, listed in `internal/domain/write/policy.go` (`RequestedScopes`) |

Permissions is not a place to pick and choose. EVE grants only what the application lists; a login that comes back short is refused: the client gets `access_denied`, and the server log names the missing scopes.

Copy the **Client ID**. No Client Secret is needed — the server uses PKCE.

### 2. Configure

Configuration is env only. The server reads `./.env` when that file is there, and the process environment otherwise. [`.env.example`](.env.example) has every variable with its comment.

| Variable | Required | What it is |
|---|---|---|
| `CLIENT_ID` | yes | the Client ID from step 1 |
| `DATABASE_URL` | yes | PostgreSQL, the only durable store |
| `HMAC_KEY` | yes | signs the tokens the server gives to clients: `openssl rand -hex 32` |
| `LISTEN_HOST_PORT` | yes | the public bind: MCP, OAuth and the pages |
| `INTERNAL_LISTEN_HOST_PORT` | yes | `/healthz`, `/readyz` and `/metrics`; never route it publicly |
| `PUBLIC_URL` | yes | the address players use; `https://…` unless the host is loopback. The application callback must be `{PUBLIC_URL}/auth/callback` |
| `CONTACT` | no | your email in the User-Agent sent to CCP; strongly recommended |
| `ALLOW_LOOPBACK_REDIRECTS` | no | `true` accepts any `http://localhost…` or loopback callback, which is how desktop and CLI clients sign in; not set means false |
| `EXTRA_REDIRECT_URIS` | no | the callbacks of hosted and mobile clients, separated by commas, each accepted only as the whole string |
| `CLIENT_SECRET` | no | only for a confidential EVE application |
| `MCP_REGISTRY_AUTH` | no | the domain proof for publishing the instance in the MCP Registry |
| `MCPTRY_VERIFY` | no | the line [mcptry.com](https://mcptry.com) gives to verify who maintains the instance listed there |

The server names no vendor: the redirect allowlist is those two variables and nothing else. On your own instance every hosted client is refused until its callback is in `EXTRA_REDIRECT_URIS`, claude.ai and Cursor included. The ones the public instance accepts are on [its home page](https://eve-mcp.twb.one). Listing a callback trusts whoever controls that address with authorization codes for your players, so list the clients you want to serve. The server logs every refused registration with the callback the client asked for, and shows the list it accepts on its home page and in `/llms.txt`.

### 3. Run

Either way, point the client at `{PUBLIC_URL}/mcp`: `http://127.0.0.1:8765/mcp` in the examples below.

The server never applies the schema. It is applied with [goose](https://github.com/pressly/goose) from [`sql/`](sql), before the server starts and again before every upgrade.

#### From the Docker image

Every release is published as `ghcr.io/truewebber/eve-online-mcp:<tag>` and as `:latest`, for `linux/amd64` and `linux/arm64`. The image holds the server and nothing else: you bring PostgreSQL, and the schema comes from `sql/` of the same release. Replace `v0.9.0` below with the [newest release](https://github.com/truewebber/eve-online-mcp/releases).

A network and a database:

```bash
docker network create eve-mcp
```

```bash
docker run -d --name eve-mcp-pg --network eve-mcp \
  -e POSTGRES_USER=eve -e POSTGRES_PASSWORD=eve -e POSTGRES_DB=eve_mcp \
  -v eve-mcp-pg:/var/lib/postgresql postgres:19-alpine
```

The schema of the release, once Postgres accepts connections:

```bash
git clone --depth 1 --branch v0.9.0 https://github.com/truewebber/eve-online-mcp
```

```bash
docker run --rm --network eve-mcp -v "$PWD/eve-online-mcp/sql:/migrations" \
  -e GOOSE_DRIVER=postgres \
  -e GOOSE_DBSTRING="postgres://eve:eve@eve-mcp-pg:5432/eve_mcp?sslmode=disable" \
  ghcr.io/pressly/goose:v3.30.2 up
```

The configuration, in a file named `eve-mcp.env`. Docker takes each line whole, so the file has no quotes and no comments after a value:

```
CLIENT_ID=your-client-id
HMAC_KEY=the-output-of-openssl-rand-hex-32
DATABASE_URL=postgres://eve:eve@eve-mcp-pg:5432/eve_mcp?sslmode=disable
LISTEN_HOST_PORT=0.0.0.0:8765
INTERNAL_LISTEN_HOST_PORT=0.0.0.0:8766
PUBLIC_URL=http://127.0.0.1:8765
CONTACT=you@example.com
ALLOW_LOOPBACK_REDIRECTS=true
```

The server:

```bash
docker run -d --name eve-mcp --network eve-mcp -p 127.0.0.1:8765:8765 \
  --env-file eve-mcp.env ghcr.io/truewebber/eve-online-mcp:v0.9.0
```

Port 8766 is not published: `/healthz`, `/readyz` and `/metrics` stay inside the Docker network. On a public host, put TLS in front of port 8765 and set `PUBLIC_URL` to the `https://…` address.

To upgrade, apply `sql/` of the new release with the same goose command, then start the new image.

#### From source

Needs Go 1.27.5, and Docker for the local Postgres.

```bash
git clone https://github.com/truewebber/eve-online-mcp
```

```bash
cd eve-online-mcp && cp .env.example .env
```

Set `CLIENT_ID` and `HMAC_KEY` in `.env`; the rest of the example fits a laptop. Then:

```bash
make run
```

`make run` starts Postgres from [`docker-compose.yml`](docker-compose.yml), applies the schema, builds `./eve-mcp` and runs it in the foreground. Nothing reloads in place: after a change, stop it and run `make run` again. `make down` stops Postgres and keeps its data.

### What every instance serves

Built from `PUBLIC_URL`, with nothing to configure: `/robots.txt`, `/sitemap.xml`, `/llms.txt`, `/llms-full.txt` (llms.txt plus the whole tool catalog), `/.well-known/security.txt`, icons and a link-preview image.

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
make test                         # offline: fixtures; store tests skip without DATABASE_URL
make test-store                   # everything that needs DATABASE_URL
make ci                           # lint, unit tests, store tests, tests/
make generate                     # mockgen + oapi-codegen
make assets                       # docs/assets/*.svg → icons and og.png in assets.gen.go (rsvg-convert, magick)
```

CI runs lint and the tests against a Postgres service on every pull request and on `master`, and builds the image on a pull request. A `v*` tag publishes it. Nothing in CI talks to CCP.

## License

The code is under the [MIT License](LICENSE).

"EVE", "EVE Online", "CCP" and all related logos and images are trademarks or registered trademarks of CCP hf. Game data © CCP hf. All rights reserved. This project is not affiliated with or endorsed by CCP hf. It talks to the official ESI API and sends players to CCP's own login page.

The MIT License covers this project's code only. It gives no rights to CCP's trademarks or game data, including the recorded ESI responses in [`testdata`](internal/adapter/esi/http/testdata).

**If you run an instance for other people**, you register your own application with CCP, and you are the one bound by CCP's [Developer License Agreement](https://developers.eveonline.com/license-agreement) and its rules for using ESI. Read them before you open your instance to anyone. This project does not restate them and takes no responsibility for how an instance is run.
