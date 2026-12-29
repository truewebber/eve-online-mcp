# eve-mcp — Technical Specification

Companion to [PRD.md](PRD.md). The PRD says what the product does; this
document says how to build it. Where the current code differs, the delta
is listed in §12 — the spec describes the target.

§12 is the remaining work. The board in [plan/README.md](plan/README.md)
slices it into Composer-sized tasks: T01–T10 are history, T11–T30 are
§12 items 0–15 in dependency order plus five tasks that answer to
[RULES.md](RULES.md) and to no §12 item, because how the code is written
is not a delta this document can see. This file stays the contract
either way — a task that disagrees with it is wrong, and a task that
disagrees with RULES.md is wrong too.

## 1. Runtime topology

One Go binary, one container image, **N identical replicas behind one
public address**. All durable state lives in **PostgreSQL**; a pod holds
only losable caches (ESI responses, id→name, reference prices, EVE
access tokens, rate buckets, error accounting), so any pod can serve any
request — including an OAuth callback for a handshake another pod
started, or a tool call from a session another pod created.

**Correct at any replica count**, because it is enforced in Postgres and
not in memory: one live session per character (partial unique index plus
the exchange transaction, §3.1), confirm tokens, the EVE token refresh
(`FOR UPDATE` plus post-lock re-read, §3.2), the mail cap (counted and
recorded under one lock, §5.4), the audit log, and sweeps
(advisory locks, DB.md). Schema apply is outside the binary
(RULES.md §14).

**Per pod, and therefore approximate when N > 1:** the ESI response
cache, the per-character request allowance and the per-character error
budget (§5). None of them is a correctness boundary; a character served
by three pods gets up to three times its allowance and warms three
copies of the cache.

The mitigation, when N > 1 and that matters, is routing rather than
shared state: hash the request onto a pod by the `Authorization` header
(nginx ingress `upstream-hash-by: "$http_authorization"`). Note what it
does and does not buy. The access token lives one hour (§3.1), so the
header is stable for an hour, not for the 30 days of the session: every
rotation re-hashes that character onto a possibly different pod, and
across the changeover two pods can each hold a bucket for them. So
affinity turns "approximate always" into "exact within an hour, with a
cache that is warm for the same hour" — worth the annotation, not a
correctness fix. Exactness would mean hashing on `sid`, which is inside
the JWT and therefore invisible to the ingress without parsing it
there; at this size that is not worth the moving part. Pod churn
reshuffles the mapping the same way, costing a cold cache and a reset
counter, nothing more.

Scaling caveat: replicas do not add ESI headroom when they share an
egress IP. CCP's error limit is 100 errors per 60 s **per IP**, and
every response carries the shared remainder in
`X-Esi-Error-Limit-Remain`, so each pod reads the true global state off
its own traffic (§5.1) — that protection needs no coordination. What
more replicas buy is rolling updates, failover and CPU, not API
bandwidth. Beyond a handful of pods, add the affinity above or the cache
duplication stops paying for itself.

Each pod runs two HTTP listeners:

| Listener | Env | Serves | Exposure |
|---|---|---|---|
| Public | `LISTEN_HOST_PORT` | `/mcp`, OAuth endpoints, human pages | Ingress / Cloudflare tunnel |
| Internal | `INTERNAL_LISTEN_HOST_PORT` | `/healthz`, `/readyz`, `/metrics` | Cluster-only. Never routed publicly |

Both binds are required env. A laptop `.env` sets loopback; Kubernetes
must set `0.0.0.0:<port>` or the kubelet cannot reach `/healthz` and the
Service cannot reach `/mcp` (§10). The binary does not invent a host.

## 2. Configuration

Env only. Read from the process environment, or from `./.env` in the
working directory (godotenv; the file wins if present). No config file,
nothing written back at runtime. Config lives in `cmd/eve-mcp/config.go`
(`package main`) and is never imported by inner layers; `main` maps it
into per-module `Options`.

| Env | Required | Meaning |
|---|---|---|
| `CLIENT_ID` | **yes** | The instance EVE application (developers.eveonline.com). Its registration must carry **every** scope in `RequestedScopes()` (§4.2): a scope the application does not list is a scope EVE will never grant, and §3.2 refuses such a login at the callback |
| `CLIENT_SECRET` | no | Only for confidential applications; empty means PKCE without a secret |
| `CONTACT` | no | Operator email for the User-Agent; empty means no extra contact in the UA |
| `LISTEN_HOST_PORT` | **yes** | Public bind (host and port) |
| `INTERNAL_LISTEN_HOST_PORT` | **yes** | Internal bind (host and port) |
| `PUBLIC_URL` | **yes** | Public base URL; also fixes the EVE callback to `{PUBLIC_URL}/auth/callback` |
| `ALLOW_LOOPBACK_REDIRECTS` | no | `true` accepts any loopback redirect URI (§3.1), which is how desktop and CLI clients sign in; not set means `false` |
| `EXTRA_REDIRECT_URIS` | no | Comma-separated redirect URIs accepted as whole strings (§3.1) and listed in `/llms.txt`; the callbacks of known clients are in [REDIRECT_URIS.md](REDIRECT_URIS.md). Empty means none |
| `MCP_REGISTRY_AUTH` | no | Comma-separated MCP Registry proof records (`v=MCPv1; k=ed25519; p=<base64 public key>`) served at `/.well-known/mcp-registry-auth`; empty means that path is 404. Public keys only, at most 4096 bytes in all |
| `MCPTRY_VERIFY` | no | The line mcptry.com gives to verify who maintains the instance listed there (`mcptry-verify=<value>`), served at `/.well-known/mcptry-verify.txt`; empty means that path is 404 |
| `DATABASE_URL` | **yes** | PostgreSQL DSN; sole durable store (see DB.md) |
| `HMAC_KEY` | **yes** | MCP JWT signing key, min 32 bytes (`openssl rand -hex 32`). Rotation = new secret + restart → all clients re-authenticate |

Validation at boot, fatal on failure:

- listeners are `host:port` and both are set;
- `PUBLIC_URL` is set, is an absolute URL, and its scheme is `https`
  unless the host is loopback — authorization codes travel in browser
  URLs (AUTH.md, standing requirement 1). It is the `iss` of every token
  we sign, the `resource` of the PRM document and the EVE callback, and
  none of the three may vary between requests;
- every entry of `EXTRA_REDIRECT_URIS` is an absolute URL with no
  wildcard and no fragment; `ALLOW_LOOPBACK_REDIRECTS` is a boolean;
- `HMAC_KEY` decodes to at least 32 bytes.

The base URL is `PUBLIC_URL` — **never** the request's `Host` header,
which is attacker-controlled and would let a caller mint metadata
pointing anywhere. The callback URL is `{PUBLIC_URL}/auth/callback`.
User-Agent is `eve-mcp/{version} {CONTACT}`. `{version}` is the git tag
the binary was built from — Go stamps it at build time (`v0.4.0`, a
pseudo-version between tags, `+dirty` for an unclean tree); the source
holds no version number of its own. Tags stay `v0.x.y` / `v1.x.y`: Go
ignores a `v2+` tag unless the module path gains a `/v2` suffix, and the
binary would report a pseudo-version.

**Deliberately not configurable** (constants in code, per PRD "clean
bridge, no host policy"):

| Constant | Value | Rationale |
|---|---|---|
| Compatibility date | `2026-08-18` | Changing it is a code change: every response shape must be re-verified (§9) |
| Session lifetime | 30 days | Re-login in the browser; no sliding renewal (§3.1) |
| Confirm token TTL | 300 s | Consent window for one mutation |
| Mail cap | 5 / rolling hour / character | Anti-spam toward other players (§5.4) |
| Per-character ESI allowance | bucket 400, refill 2/s | §5.2 |
| Per-character ESI error budget | min(20, ⅕ of the shared remainder) / 60 s window | §5.3 |
| ESI concurrency | 8 in flight per character | Politeness |
| HTTP timeout | 30 s | — |
| ESI response cache | 256 MiB, 2000 entries per pod, bodies > 8 MiB not cached | §5.1 |
| id→name cache | 50 000 ids per pod, a name kept 24 h | §5.1 |
| Reference price cache | 1 h | §5.1 |
| Public OAuth endpoint limit | 60 requests / min / IP / pod | §5.5 |
| Audit retention | 90 days | §8, DB.md |
| Write capabilities | all registered, always | Full API, consent per call |
| Corp scopes | always requested | In-game roles are the only gate |
| Write mode | confirm, always | No `off`/`on` modes |

## 3. Identity and auth

Two OAuth layers, deliberately separate. The full channel-by-channel
map — every secret, where it travels, where it rests, and the leak
audit — is **[AUTH.md](AUTH.md)**; changing an auth flow means changing
that file in the same commit.

### 3.1 MCP OAuth (this server is the authorization server)

- `GET /.well-known/oauth-protected-resource` (+ `/mcp` suffix variants) —
  RFC 9728 PRM: resource = `{base}/mcp`, AS = `{base}`, scope `eve`.
- `GET /.well-known/oauth-authorization-server` — AS metadata:
  authorization/token/registration endpoints, `code` + PKCE S256,
  grants `authorization_code` and `refresh_token`,
  `authorization_response_iss_parameter_supported: true`. Its `issuer`
  and the PRM's only `authorization_servers` entry are both `{base}`.
- `POST /oauth/register` — dynamic client registration. Redirect URIs are
  filtered against the allowlist; empty result → `invalid_redirect_uri`.
  A body over 64 KiB, not a JSON object, or without `redirect_uris` →
  `invalid_client_metadata`. Every refusal is logged with its reason,
  the metadata the client sent, and the caller (IP, `User-Agent`,
  `Origin`, `Content-Type`, body size) — that line is how the host
  learns which callback to add to `EXTRA_REDIRECT_URIS`. Fields that
  hold a secret (`client_secret`, `software_statement`, any `…token`)
  are logged as `[redacted]`, long values are cut, a body that is not
  JSON is not logged, and the `Authorization` header never is.
- `GET /oauth/authorize?client_id&redirect_uri&state&code_challenge` —
  starts a sign-in only for a registered client and only to a redirect
  URI that client registered, then **302 straight to EVE SSO** with the
  instance application. No intermediate form. Without OAuth params —
  human hint page. Three checks run in this order. The first that fails
  is a 400 in plain text: it redirects nowhere, writes no login record,
  and is logged as `oauth: authorize refused` with its reason, the
  request and the caller, like a refused registration.

  | Check | Logged reason |
  |---|---|
  | the instance accepts `redirect_uri` (the allowlist) | `the redirect_uri is not on the allow-list` |
  | `client_id` names a registration that is not soft-deleted | `the client_id is not registered` |
  | `redirect_uri` is one that client registered | `the redirect_uri is not registered for this client` |

  A registered URI matches as a whole string. A loopback callback
  matches a registered loopback callback with the same host, path and
  query; the port is not compared
  ([RFC 8252 §7.3](https://www.rfc-editor.org/rfc/rfc8252#section-7.3)),
  and `localhost` and `127.0.0.1` are different hosts. The second and
  third refusals tell the player to remove the server in the client and
  add it again. A store failure while the registration is read is a 500
  `server_error` sent to nobody: the client is not known yet.
- **Authorization responses name the issuer (RFC 9207).** Every 302 back
  to the client's `redirect_uri` carries `iss={base}` next to the
  client's `state`; an `iss` already in the client's query is replaced.
  Success adds `code`. A failure after the redirect was accepted adds
  `error` instead, with no `error_description`:

  | What failed | `error` |
  |---|---|
  | CCP answered the callback with `error=access_denied` | `access_denied` |
  | CCP answered with any other `error` | `server_error` |
  | CCP did not accept the code, or its token failed validation | `access_denied` |
  | The EVE grant lacks a required scope (§3.2) | `access_denied` |
  | The store failed after the login record was read | `temporarily_unavailable` |
  | Anything else after the login record was read | `server_error` |
  | `/oauth/authorize` could not prepare or store the login | `server_error` |

  The client is known only while the server holds an accepted
  `redirect_uri`: after the three checks of `/oauth/authorize`, and
  after `/auth/callback` has read the login record by CCP's `state`.
  Without one — no `state`, a `state` no record has, a store failure
  while reading it — nothing is sent to a client and the player sees the
  static page (§6). A CCP error consumes the login record like a success.
- `POST /oauth/token` — `authorization_code` (verify PKCE, one-time code,
  2 min TTL) and `refresh_token` grants. A request names its client in
  the form field `client_id`, or without it as the user name of an
  `Authorization: Basic` header; `client_secret` is ignored. A request
  that names another client than the one the code was issued to, or the
  one that opened the session, is `invalid_grant`: the code is not
  consumed and the session is not touched. A request that names no
  client is served. Registrations are not read here, so one that is
  soft-deleted later does not end a session.
- Tokens: JWT HS256, signed with the `HMAC_KEY` env secret (§2), never
  stored in the database. Access: `sub` = **character id**, `sid` =
  session id, `aud` = resource URL, `iss` = base, 1 h. Refresh:
  `typ: refresh`, same `sub` + `sid`, `exp` = the session's `valid_til`.
- **Single active session per character.** The token exchange creates a
  `sessions` row (which also carries the EVE grant of that sign-in) and
  revokes the character's previous one. Both grants verify that the
  token's `sid` is a live session: `revoked_at IS NULL AND now() <
  valid_til` — the per-request Postgres lookup already exists, this is
  the same query. A kicked or expired client gets `401` /
  `invalid_grant` and shows Authentication required. Moving a character
  from Cursor to Claude is just signing in from Claude.
- **Revocation is by `revoked_at IS NULL` alone, never by liveness.** A
  session whose `valid_til` has passed is not live, but it still
  occupies the partial unique index (DB.md); a sign-in that only
  revoked *live* predecessors would collide with it on the 31st day.
- **CCP is asked to revoke only when the character is left with no
  sign-in.** One revoke at CCP ends every grant the application holds
  for the character, not one token (§3.2). A character has one session
  at a time, so the grant a revoke can hurt is always that of another
  sign-in of the same character. The request is sent only when, after
  the transaction that ended a session or deleted an authorization
  code, the character has no live session and no unexpired `auth_codes`
  row — a sign-in between the EVE login and the token exchange:

  | Event | Sent to CCP |
  |---|---|
  | a sign-in replaces the previous session; the `owner_hash` changed | never: it would end the token the new session has just received |
  | `eve_auth_logout`; the sweep of expired sessions | unless the character has an unexpired code: it would end the parked grant, and the new session would fail on its first call |
  | the sweep of abandoned `auth_codes` rows | unless the character has a live session or an unexpired code: it would end that grant |
  | CCP answered `invalid_grant`; the session lacks a required scope (§3.5) | never |

  When the rule holds, one request is sent for each token that was
  cleared. The token is cleared from its row and the pod drops the
  access token cached for it in every case, also when nothing is sent.
  A token cleared without a revoke stays valid at CCP until the next
  revoke for that character, at sign-out or when its session expires;
  the server no longer has it and never gave it to anyone.

  The rule sees a sign-in from the moment its code is in `auth_codes`,
  and only at the moment it asks. Two gaps are left open:

  - Between CCP's answer to the EVE login and the character lock the
    callback takes (below). The character is not known until CCP
    answers, so the lock cannot be taken earlier, and verifying the
    answer may fetch CCP's keys over the network.
  - Between the two questions the rule asks and its request to CCP. A
    code parked in between is not seen.

  A revoke that lands in either gap ends the grant of the sign-in in
  progress. Its session takes `invalid_grant` on the first call and is
  revoked (§3.5), and the player signs in once more. Closing the gaps
  takes the character lock held across the request to CCP and a check
  of the new grant at CCP before the callback redirects; neither is
  done.
- **The CCP revoke happens after the commit.** The database work — in
  the exchange: consume the code, revoke the predecessor row, insert
  the new session — is one transaction. The request to CCP is a network
  call and runs after that transaction commits, best effort: a failure
  is logged with the status, never with the token, and is not retried.
  A revoke inside the transaction would hold row locks for the length
  of an HTTP round trip and, on rollback, would leave a live session
  row whose grant is already dead.
- **The exchange serialises on the character.** Its first statement is
  `pg_advisory_xact_lock` keyed by `character_id`; logout takes the same
  lock, and so does the callback, which writes the `characters` row and
  the `auth_codes` row in one transaction. A sign-out therefore sees
  either nothing of a sign-in or its code, never the character revived
  and the code still missing — it would soft-delete the character under
  a session that is about to exist. Two exchanges for one character arriving together would
  otherwise each revoke the predecessors *their* snapshot can see and
  then both insert, so the second collides with the first's fresh row on
  the partial unique index (DB.md) — a `500` on a sign-in, reachable by
  double-clicking the browser button or signing in from two clients at
  once. The lock makes the second exchange wait and then correctly
  replace the first.
- Sessions live 30 days (`valid_til`, no sliding renewal) — after that
  the player re-logs via the browser.
- Session metadata, captured once at creation: DCR `client_id` +
  `client_name`, IP, `created_at`. Nothing is updated per request. The
  IP comes from `CF-Connecting-IP` only when the public listener is
  unreachable except through the tunnel (§10); otherwise the header is
  attacker-controlled and the socket address is used.
- Handshake state (MCP pending authorizations, EVE PKCE verifiers,
  one-time codes) lives in Postgres, so the callback and the token
  exchange may land on any pod and a restart mid-sign-in is recoverable.
- Unauthenticated `/mcp` → `401` + `WWW-Authenticate: Bearer
  resource_metadata="…", scope="eve"`.

Redirect URI allowlist, all of it the host's configuration (§2):
a URI in `EXTRA_REDIRECT_URIS`, compared as a whole string, any scheme;
and, with `ALLOW_LOOPBACK_REDIRECTS=true`, any `http` URI whose host is
`localhost` or a loopback IP, any port, with a path. Nothing else: the
code names no vendor and accepts no pattern. A client whose callback is
not on that list cannot connect at all, and only the host can widen it —
that is the one piece of per-client setup the product keeps (PRD §5).

### 3.2 EVE SSO (CCP is the authorization server)

Authorization-code + PKCE against `login.eveonline.com/v2/oauth/…` with
the instance `CLIENT_ID`. Callback is exactly
`{PUBLIC_URL}/auth/callback` and must match the CCP
application registration. Access JWTs are verified against CCP JWKS
(RS256/ES256, issuer + audience `EVE Online`); refresh is handled per
**session** with a 60 s expiry margin — the grant belongs to the sign-in
(§3.3), so the request's `sid` says which row to refresh. Refreshing
takes a row lock on that session (`SELECT … FOR UPDATE`): CCP may rotate
the refresh token on every exchange, and two concurrent tool calls
racing the same token — in one pod or two — would otherwise invalidate
the character's login. After acquiring the lock the holder re-reads the
row and skips the refresh if someone already rotated it.

**The granted scope set is checked at the callback, before anything is
written.** CCP returns the scopes it actually granted in the access
token's `scp`; if that set does not cover what the build requires
(`ReadScopes` ∪ `CorpReadScopes` ∪ write scopes, §4.2) the callback does
not create an authorization code. It renders a page naming the missing
scopes and the single place they are fixed — the instance application at
developers.eveonline.com — and the sign-in ends there. Without this
check the login would succeed, §3.5 would revoke the session on its
first tool call, and the client would loop through the browser forever
with no error a player could act on: a host who forgot one scope in the
application registration would have a service that can never be signed
into and never says why.

Several grants of one character coexist at CCP: a new sign-in does not
end the previous one, and each refresh token keeps working. A revoke
does not keep them apart: revoking one refresh token ends every grant
the application holds for that character. CCP's documentation says
neither; both were measured on 2026-12-27 with three logins of one
character from one browser, with the same scopes, on an application
with a secret. That is why a predecessor's token is never revoked at
CCP (§3.1). If a revoke somewhere ends one token only, the cost is a
replaced token that stays valid at CCP until the player removes the
application there.

The revoke request carries the client credentials once: HTTP Basic with
`CLIENT_SECRET`, `client_id` in the form without one. CCP answers `400`
when it gets both, and `200` for a token it does not know. Any status
but `200` is a failure.

### 3.3 Identity model — the character is the user

- There is no `users` table and no invented user id. **The identity is
  CCP's `character_id`** (PRD: "one connection, one character"); JWT
  `sub` carries it directly. Re-login by the same character is the same
  identity by construction — no dedupe logic exists.
- Proof of identity is always a successful EVE SSO login. A `characters`
  row appears at the callback, when CCP has already verified the player
  and the grant is parked in `auth_codes` (which references it). An
  abandoned token exchange therefore leaves an identity row with no
  session and no grant — harmless, and it holds no secret.
- The row is soft-deleted by logout; a later login revives it.
- **The EVE grant belongs to the sign-in, not the character.** Each
  browser login yields a fresh refresh token + scope set; they live on
  the `sessions` row of that sign-in and are revoked with it. The
  character row holds only identity (name, `owner_hash`).
- `owner_hash` change on login = the character was sold to another EVE
  account: previous sessions are revoked, the row is re-owned. Whoever
  can log into the character's EVE account is the owner — the EVE
  account is the root of trust.
- **There is no alt flow.** No `eve_auth_login_url`, no tool-started
  EVE logins, no `character` parameter anywhere: a session always reads
  and acts as its one character. Another character = another MCP server
  entry in the client, its own sign-in, its own identity.
- Logout: `eve_auth_logout` (no arguments) revokes the session,
  soft-deletes the character row and, after the commit, asks CCP to
  revoke the refresh token (§3.1). The connection is dead until a fresh
  sign-in. While another sign-in of the character is parked in
  `auth_codes`, the row is not soft-deleted and CCP is not asked: that
  sign-in becomes a session at its token exchange, and a session of a
  soft-deleted character answers nothing.

### 3.4 Session resolution

`ProtectMCP` middleware: bearer → verify JWT → `sid` must be a live
session of `sub` in Postgres → runtime (cached in pod memory) injected
into the request context. Tools call `session.From(ctx)`; a missing
session is an auth error, never a fallback to another character. The MCP
client that presented the bearer partitions nothing: two clients holding
bearers of the same session share everything below.

That runtime holds two kinds of state with two different lifetimes, and
keying both the same way is the bug this paragraph exists to prevent:

- **Per character** (`sub`): the request allowance and the error budget,
  next to the pod-wide HTTP client and response cache every runtime
  shares. They describe the character's traffic, not their
  authorization, so they survive a re-sign-in — a new browser login must
  not hand anybody a fresh allowance.
- **Per sign-in** (`sid`): everything derived from the EVE grant — the
  refresh token, the granted scope set, and the cached access token
  (20 min, re-derived from the session's refresh token under `FOR
  UPDATE`). The grant belongs to the sign-in (§3.3), so it is keyed by
  `sid` and never by `sub`.

The runtime therefore records the `sid` it was built from, and a request
carrying a different one rebuilds the grant half before doing anything
else. Skipping that is how a successful sign-in kills itself: the
character signs in from Claude, a pod still holding Cursor's grant
serves the next call with it — the grant of a session the exchange has
revoked and whose token it has cleared (§3.1) — and the verdict on that
dead grant, by §3.5, revokes a session. The player lands back in the
browser, and the next pod does it again.

Which session that revoke lands on is not a choice either: an
authorization verdict is charged to the `sid` of the request that
produced it, read from the verified JWT, never to "the character's live
session".

### 3.5 Re-authentication — the only way back in

There is exactly one path to a new grant: the MCP client sees `401` on
`/mcp` and runs the OAuth flow, which ends at EVE SSO. No tool can mint
a login URL (§3.3), so **any state where the session's EVE grant is
unusable must be turned into a dead session**, or the connection hangs
in a state the model cannot describe its way out of.

The server revokes the session — after which the next call gets `401` —
whenever:

- refreshing the EVE token returns `invalid_grant` (the player revoked
  the application on CCP's "authorized apps" page, or CCP dropped the
  stream);
- the login's `owner_hash` differs from the stored one (§3.3);
- the session's stored `scopes` no longer cover the set the build
  requires (`ReadScopes` ∪ `CorpReadScopes` ∪ write scopes, §4.2);
- the session passed its `valid_til` and the expiry sweep reached it
  (DB.md). Expiry is what ends a connection on day 30; the sweep is what
  makes the EVE grant stop existing at the same time instead of resting
  in the table until the player happens to come back.

The scope rule means that adding a scope to the code signs everybody
out once, at their next call. That is intended: the alternative is
tools failing one by one with an error the player cannot act on. It only
ever fires on a build change, because a login that came back short never
becomes a session in the first place (§3.2) — the two checks are halves
of one invariant, the set verified once where a human can still be told
what to fix, and forever after where the only available answer is `401`.
The second half runs where the bearer token is verified, before any
tool. A tool and the write guard therefore check no scope: the session
they run in holds every one.

Transient ESI failures (5xx, timeouts, `420`) never revoke anything —
only an authorization verdict does.

## 4. MCP surface

Transport: MCP Streamable HTTP (JSON-RPC) at `/mcp`, stateless mode,
implementation name `eve-online`. Client flow: `initialize` →
`tools/list` → `tools/call`.

Tool contract (enforced by the catalogue check in `tests/`):

- Names: `eve_<domain>_<action>`. Renaming is a breaking change.
- Every input field carries a `jsonschema` tag — the whole tag is the
  model-facing description (jsonschema-go does not parse `minimum=`).
  **Descriptions never contain bound syntax**: numeric bounds are
  patched onto the schema centrally in `patchBounds` (`limit` 1–500,
  `items` 1–200, `division` 1–7, `history_days` 0–365, `approved_cost`
  ≥ 0, `mail_id`/`event_id`/`fitting_id` ≥ 1, `min_value` ≥ 0,
  `standing` −10–10, `page` ≥ 1, `offset` ≥ 0, every cursor ≥ 1 — the
  Bounds column of TOOLS.md is the list). A `,minimum=` left in tag text
  is a lint failure: the model reads it as prose.
- List tools: small default `limit` + `response_format:
  "concise"|"detailed"`, concise default.
- **Every tool carries a `title` and `annotations`** with
  `readOnlyHint`, `destructiveHint` and `openWorldHint` always present
  as booleans; the values and the rules behind them are in TOOLS.md.
  They are hints: a client may use them to decide when to ask the
  player, and MCP tells clients not to trust them from an unknown
  server. Nothing in this server depends on them — the confirm cycle
  (§4.1) runs for every mutation whatever a client does with the hints.
- **Every enumerated parameter is validated against its list**, and an
  unknown value is an error naming the accepted ones. Falling through to
  a default branch is forbidden: `eve_ui_open_window` with an
  unrecognised `window` used to open Show Info instead, which is a
  mutation doing something the preview never described.
- **Pagination mirrors ESI, one class per tool** (the Pagination column
  of TOOLS.md is the assignment):
  - the endpoint pages by **cursor** → the tool takes the same cursor
    parameter under the same name and returns `next_cursor` when more
    rows exist (`eve_mail_list` `last_mail_id`, wallet transactions
    `from_id`, `eve_calendar_list` `from_event`);
  - the endpoint pages by **number**, one endpoint row is one tool row,
    and the tool keeps the endpoint's order → the tool takes `page` and
    returns `total_pages`. Its header counts then describe the page it
    returned, and the result says which page of how many;
  - the tool **folds or re-sorts** many endpoint rows (assets grouped by
    location, ore by type, a wallet summary over the whole window) → the
    ESI page number describes nothing the caller asked for, so the tool
    reads every page up to its cap (§4.2) and pages its own assembled,
    sorted output with `offset`, returning `total`;
  - the endpoint returns **everything in one response** → the tool grows
    no pagination parameter at all, and completeness comes from filters.
    Inventing one here would misplace the truncation.

  `limit` bounds one page, never the query, and any truncated result
  says so. A tool must never silently drop rows the caller has no
  parameter to reach.
- Results: JSON as `TextContent`, `nil` structured output. **Never** add
  typed output schemas (they drop undeclared keys).
- No tool takes a `character` parameter: the session is bound to exactly
  one character (§3.3) and always acts as it.
- Every ESI-backed result carries `data_age`, a human-readable age of
  the underlying response (`"12s old"`, `"7m old"`, `"1.4h old"`). A
  result fused from several endpoints reports the oldest of them.
- Errors are actionable sentences naming the next tool. Kinds:

| `kind` | Meaning | Extra fields |
|---|---|---|
| `AuthError` | the session is over or its EVE grant is; the client must re-authenticate (§3.5) | — |
| `WriteBlocked` | confirm cycle or mail cap refusal | — |
| `EsiRateLimited` | CCP error-limit / 420 / 429 | `retry_at`, `retry_after_seconds`, `error_limit_*` |
| `UserRateLimited` | this character's allowance or error budget spent (§5.2, §5.3) | `retry_at`, `retry_after_seconds` |
| `EsiError` | other ESI 4xx/5xx | `status` |
| `Error` | anything else, including a name that resolved to nothing | — |

A name the server cannot resolve (item, system, contact) is an `Error`
whose sentence points at `eve_universe_search`; the name itself is
echoed in a `names` field, not spliced into the sentence. There is no
`CharacterNotFound` kind, because nothing takes a character any more.

The transport is the only place an error becomes a response (RULES.md
§9). Inner layers return real Go errors for the log; the user-visible
sentence and kind come from a fixed catalog. CCP's `error` /
`error_description` are logged, never rendered.

Domains: account/auth, character, assets, wallet, industry, market,
social (mail, notifications, killmails, fittings, calendar), universe,
corp (unlocked by in-game roles), writes (waypoint, openwindow,
fittings, mail_organize, calendar, mail_send, contacts). All tools are
always registered; there is no host-side capability gate. The
`openwindow` capability covers `eve_mail_compose` as well: handing the
player a pre-filled compose window is the same ESI scope and the same
"nothing happens until they act" shape as opening market details.

### 4.1 Mutation flow

Every mutating tool, no exceptions:

1. `Guard.Authorize(tool, capability, args, preview, confirmToken)` —
   checks the per-character mail cap and the confirm cycle:
   - no token → returns `status: confirmation_required`, `will_do`
     preview, single-use `confirm_token` (TTL 300 s), bound to the
     **session** that asked;
   - token → must match tool, exact args digest **and** the caller's
     `sid`, single use. Consent dies with the session: a sign-in that
     replaces the session voids every pending confirmation, and the new
     conversation starts from its own preview.
2. Execute the ESI write.
3. `Guard.Record(...)` — append the audit row (§8) with the outcome.
   The mail cap counts successful `eve_mail_send` rows in that log.

A mutation that never reached ESI (refused at step 1) is not recorded.
A mutation that reached ESI and failed is recorded with its error: the
question "did the assistant send that mail" must be answerable.

**Previews that need their own ESI read fail as a whole.**
`eve_mail_send` prices the CSPA charge (`/characters/{id}/cspa`),
`eve_mail_delete` names the mail it would destroy, `eve_fitting_delete`
names the fitting. When that read fails, no `confirm_token` is minted and
the error says which read failed and that nothing was attempted. A
preview that cannot state the cost is not a preview: assuming zero for a
CSPA charge would put the player's ISK behind a confirmation that never
mentioned it. For the same reason, when the priced charge exceeds
`approved_cost` the preview refuses there — before consent — instead of
letting the player approve a send that CCP will reject.

### 4.2 Functional reference

Facts every rebuild needs; the per-tool catalog itself is §4.3.

**Write capabilities → EVE scopes** (all always enabled):

| Capability | Scope | Does |
|---|---|---|
| waypoint | `esi-ui.write_waypoint.v1` | autopilot waypoints |
| openwindow | `esi-ui.open_window.v1` | market/info/contract/mail windows |
| fittings | `esi-fittings.write_fittings.v1` | save/delete fittings |
| calendar | `esi-calendar.respond_calendar_events.v1` | respond to invites |
| mail_organize | `esi-mail.organize_mail.v1` | labels, read-flags, delete |
| mail_send | `esi-mail.send_mail.v1` | mail to other players |
| contacts | `esi-characters.write_contacts.v1` | contacts + standings |

**Read scopes** (requested at every login): assets, calendar,
characters.{agents_research, blueprints, contacts, corporation_roles,
fatigue, fw_stats, loyalty, medals, notifications, standings, titles},
clones{,.implants}, contracts, fittings.read, fleets.read,
industry.{jobs, mining}, killmails, location.{location, online, ship},
mail.read, markets.{orders, structure_markets}, planets.manage,
search.structures, skills.{queue, skills}, universe.structures,
wallet.read — the exact v1 identifiers live in
`internal/domain/write/policy.go` (`ReadScopes`, 33 entries).

Seven of those have no endpoint in [ESI.md](ESI.md) today:
`read_agents_research`, `read_fatigue`, `read_fw_stats`, `read_medals`,
`read_titles`, `fleets.read_fleet`, `markets.structure_markets`. They
are requested deliberately, so that the tools that will use them ship
without signing the whole friend group out (§3.5 revokes on scope
drift). Removing one is as breaking as adding one.

**Corp read scopes** (11, same file) unlock `eve_corp_*`, gated by
in-game roles granted *everywhere* (HQ/base/other grants do not count;
Director passes every check):

| Corp tool area | Scope | Role required |
|---|---|---|
| assets, blueprints, killmails, divisions | assets/blueprints/killmails/divisions.v1 | Director |
| wallets (journal, transactions) | `esi-wallet.read_corporation_wallets.v1` | Accountant / Junior_Accountant |
| industry jobs | `esi-industry.read_corporation_jobs.v1` | Factory_Manager |
| orders | `esi-markets.read_corporation_orders.v1` | Accountant / Trader |
| structures | `esi-corporations.read_structures.v1` | Station_Manager |
| mining ledger / extractions | `esi-industry.read_corporation_mining.v1` | Accountant / Station_Manager |
| contracts | `esi-contracts.read_corporation_contracts.v1` | any member |
| members | `esi-corporations.read_corporation_membership.v1` | any member (roles column: Director) |

A character in an **NPC corporation** holds no roles at all, so every
`eve_corp_*` endpoint answers `403` — and each of those costs that
character error budget (§5.3), not the instance's. `eve_corp_overview` is
therefore required to say so: it reports the corporation as NPC and
returns an empty `available_tools`, which is the only thing that gives
the model a reason not to try the other twelve tools one by one.

**Resolution and market constants:**

- `/universe/names` resolves ids in batches of 900; `/universe/ids`
  (name → id) in batches of 500. Ids ≥ 10¹² are player structures and
  resolve via authenticated `/universe/structures/{id}` instead.
- `/universe/names` answers `404` to a whole request that holds one
  id it does not know. The resolver halves such a request until that
  id is alone, shows it as `Unknown #id` and does not ask for it again
  within a day; the other ids keep their names. One lookup spends at
  most ten such `404`s, since each is an error against the character's
  budget at ESI; names it did not get to stay `Unknown #id` for that
  call.
- `/universe/ids` gives one item type for a name. On 2026-12-28 the
  game had 54,147 types and 1,074 names carried by two or more of
  them; ESI resolved 46 of those names to one type each and the rest
  to none. An item name is therefore not ambiguous, and
  `eve_market_price` and `eve_universe_item` say nothing about other
  types of the same name. A name is ambiguous between kinds, a
  station and a character for one, and the tools that take such a
  name say so.
- A ship flown in space is not among the character's assets. On
  2026-12-28 ESI listed what was aboard such a ship with the ship as
  its location, and did not list the ship. When listed items sit in
  the ship `/characters/{id}/ship` names and ESI does not list it,
  `eve_assets_list` and `eve_assets_find` add its hull in the solar
  system `/characters/{id}/location` gives. If either endpoint fails,
  the items keep the ship's id as their place.
- Reference prices: `/markets/prices` (average/adjusted), cached 1 h;
  asset valuations use them, never live orders.
- Live quotes are for one of five trade hub stations, known by id:
  Jita 4-4 (`60003760`, The Forge), Amarr 8 (`60008494`, Domain),
  Dodixie 9-20 (`60011866`, Sinq Laison), Rens 6-8 (`60004588`,
  Heimatar), Hek 8-12 (`60005686`, Metropolis). The default is Jita;
  `hub` or a `region` that has a hub picks another; a region without
  one, and `whole_region`, are priced whole (TOOLS.md, Conventions).
  A hub quote holds the sell orders at that station and the buy orders
  that reach it: placed there, or placed elsewhere with a `range` that
  covers the station. A range in jumps is measured by `POST /route`
  with preference `Shorter`; the count is kept with other static data,
  and one call measures the way from at most 25 systems. When the hub
  has no orders for a side, that side is empty, never filled from the
  region, and the answer carries a note that points at `whole_region`.
  Volumes count the orders within `price_band_pct` percent of the best
  price of their side, 10 unless given; `beyond_band` says what lies
  outside. With `quantity` the orders in the band are walked, best
  price first, into `buy_now` and `sell_now` (TOOLS.md, Conventions).
  Station and region names shown come from ESI by id, never from code.
  PLEX (type `44992`) trades only in region `19000001`. Its orders and
  price history are always read there, with no hub filter; `hub`,
  `region` and `whole_region` are ignored, and the answer's note says so.
- Wallet transactions page by cursor (`from_id` / `transaction_id`),
  2500 rows per page, ≤ 4 pages — internal to the fold, because
  `eve_wallet_history` summarises the window it read (§4).
- CSPA charges are priced with `/characters/{id}/cspa` (≤ 100 recipient
  ids per call) at preview time, never assumed (§4.1).
- **Page caps bound the folding tools**, the ones that read everything
  before answering: assets 80, most others 40, wallet journal 10, mining
  observer detail 10. A tool that passes `page` through fetches exactly
  the page it was asked for, so the cap does not apply to it — the
  caller's own page number is the bound.

### 4.3 Tool catalog — source of truth

The normative per-tool contract lives in two companion documents:

- **[TOOLS.md](TOOLS.md)** — every tool with its model-facing
  description and parameter schema. It is written by hand and the
  implementation follows it: a tool change lands in the same commit as
  its TOOLS.md change, and the catalogue check in `tests/` compares the
  running server's `tools/list` against it (names, required/optional
  fields, types, descriptions, bounds).
- **[ESI.md](ESI.md)** — every EVE Online endpoint the server may call,
  with scope, page caps, the repo call site and the official CCP
  documentation link. Calling an endpoint not listed there is a bug.

The `addTool` blocks in `internal/service/mcp/tools_*.go` announce the
catalog and `internal/usecase/eve` implements it; where they disagree
with TOOLS.md, the code is wrong.

## 5. Rate limiting

Four layers below a tool call, plus one in front of the public
listener. Every counter here lives in pod memory: exact with one pod,
approximate across N unless requests are pinned by bearer (§1). Nothing
that must be exact is in this section — that is all in Postgres.

### 5.1 Upstream ESI protection

- ETag + **in-memory** HTTP cache, bounded LRU: 256 MiB and 2000
  entries per pod, whichever binds first; a body over 8 MiB is served
  but not stored (one corp-assets sweep must not evict everything else).
  No cache tables in Postgres — DB.md "what is deliberately not in the
  database". Fresh hits never touch the network; TTL honours
  `Expires`/`Cache-Control`, capped at 24 h. Restarts and cross-pod
  misses are cheap: revalidation with the stored ETag costs a 304, not
  an error, and 304s cost nothing against CCP's error limit. Memory
  budget is per pod, so N pods hold up to N copies of the hot set.
- Id→name (bounded at 50 000 ids) and reference prices (one blob, 1 h)
  are in-memory the same way. Names are not immutable: owners rename
  structures and CCP renames items and stations, so a name is fetched
  again 24 h after it was fetched. When that fetch fails, the last
  known name is shown and the next call tries again.
- Error-limit accounting from `X-Esi-Error-Limit-Remain/Reset` on every
  response. When remain < 15 → fail fast with `EsiRateLimited` carrying
  `retry_at` (no sleeping inside tool calls). This is the last line of
  defence and it is shared by everyone, which is why §5.3 exists to
  keep one character from getting us there.
- `420`/`429`: at most one short retry (≤ 2 s) on 429, then
  `EsiRateLimited` from `Retry-After` / reset headers (the longer wins).
- GET 5xx: up to 2 retries with jittered backoff, then serve stale cache
  if present.

### 5.2 Per-character ESI allowance

Purpose (PRD): one looping assistant must not monopolise the shared
pipe. Not meant to be felt in normal use.

- Token bucket per character, counting **network requests to ESI only**
  (cache hits and 304 revalidations that serve from cache are free).
- Capacity 400, refill 2 requests/second (≈ 7200/h sustained). A worst
  case tool call (80-page corp assets) costs ~85 tokens; a heavy
  conversation stays comfortably inside.
- On empty bucket: `kind: UserRateLimited` with `retry_after_seconds`
  computed from the deficit; the server instructions tell the model to
  wait, not loop.
- Lives in the per-character ESI client next to the concurrency
  semaphore, i.e. in pod memory. Without bearer affinity (§1) a
  character served by N pods holds N buckets. Accepted: the allowance is
  deliberately generous, and the layer that actually protects CCP is the
  error budget below, which self-scales.

### 5.3 Per-character ESI error budget

The allowance above counts successful traffic, and CCP's scarce
resource is the opposite: an error limit of 100 responses per 60 s
window **for the whole IP**. Without attribution, one player whose
assistant hammers an endpoint their roles do not allow spends everyone's
budget and §5.1 shuts the instance down for the household — exactly
what PRD §5 promises will not happen.

- Every ESI response with status ≥ 400 is charged to the character
  whose tool call produced it (`420` and `429` included: they mean the
  budget is already gone).
- Budget: **the lesser of 20 errors and one fifth of the shared
  remainder** last reported by `X-Esi-Error-Limit-Remain`, per rolling
  60 s window per character. On a healthy window that is 20 — a fifth of
  CCP's 100. As the shared budget drains it tightens everywhere at once,
  which is what makes the rule survive N pods without a shared counter:
  each pod reads the same global remainder off its own responses, so
  three pods serving one greedy character all clamp together instead of
  each granting a private 20.
- Over budget → `kind: UserRateLimited` with `retry_at` at the end of
  the window, and no request leaves the pod. Other characters are
  unaffected.
- The global fail-fast in §5.1 stays as the backstop for the case the
  attribution misses (e.g. errors caused by CCP itself).

### 5.4 Mail cap (per character)

5 outgoing mails per rolling hour, counted from the audit log (§8) at
`Guard.Record` time, refused at `Guard.Authorize` time with
`WriteBlocked`. Only successful sends count. Constant.

Unlike everything else in §5 this one is exact, because it is a database
count and not a memory counter — but only if the count and the insert
happen under one lock. That lock is `pg_advisory_xact_lock` keyed by
character id, the same primitive the sign-in exchange uses (§3.1) under
a different key namespace. Not `FOR UPDATE` on `characters`: the row
lock people reach for lives on `sessions` now (§3.2), and a second,
differently-scoped row lock on the identity table is how two unrelated
paths end up waiting on each other. Two concurrent sends that both read
"4 this hour" would otherwise both go out, and that is reachable with
two goroutines in one pod, never mind two pods.

There is no general write budget: self-affecting mutations are limited
only by confirmation and the request allowance (PRD §5).

### 5.5 Public endpoint protection

Every route on the public listener that a caller can reach without a
bearer is covered: `/oauth/register`, `/oauth/authorize`, `/oauth/token`,
`/auth/callback`, `/auth/login`, both `/.well-known/oauth-*` documents,
`GET /` and the discovery documents (`/robots.txt`, `/sitemap.xml`,
`/llms.txt`, `/llms-full.txt`, `/.well-known/security.txt`,
`/.well-known/mcp-registry-auth`, `/.well-known/mcptry-verify.txt`,
the icons and `/og.png`). Each caller IP gets 60 requests per minute
across all of them; over
that, `429` with `Retry-After`. Combined with the sweeps in DB.md
(`login_states` 15 min, `auth_codes` 2 min, registrations that never
produced a session 30 days) this bounds what an anonymous caller can
accumulate in the database.

Two of those routes write rows, which is the reason the limit exists.
`GET /` is on the list for a different reason: it reports whether ESI is
reachable, so it is the one unauthenticated route that can cause ESI
traffic. That traffic is bounded anyway — the reachability answer comes
from the same response cache as everything else (§5.1) and `/status` is
cached by CCP for 30 s — but it belongs to no character, so neither the
allowance nor the error budget (§5.2, §5.3) can meter it. The per-IP
limit is the only thing that does.

The caller IP is resolved exactly as in §3.1 — `CF-Connecting-IP` when
the listener is only reachable through the tunnel, the socket address
otherwise. Behind a tunnel every request shares one socket address, so
using it would turn a per-IP limit into a per-household one and the
first friend to open their laptop would lock out the rest.

Like the rest of §5 this counter is per pod, so the effective ceiling is
the limit times the number of pods an attacker's requests spray across.
That is fine for what it defends: the point is bounding row growth, and
the sweeps behind it are what actually keep the tables finite.

## 6. HTTP API (public listener)

Source of truth: `api/http.yaml` (OpenAPI 3.0). Generated server:
`make gen` → oapi-codegen (std-http, embedded spec) →
`internal/service/http/api.gen.go`. `/mcp` is deliberately **not** in the
YAML — it is mounted manually next to the generated mux so oapi-codegen
cannot steal the route.

| Route | Purpose |
|---|---|
| `GET /` | Human status page: version, whether ESI is reachable, how to connect. Lists install links that open Claude, Cursor, VS Code and LM Studio with this instance's endpoint filled in, all `https`, and the steps for ChatGPT, which has no such link. Lists the redirect URIs this instance accepts (§3.1): the loopback rule when it is on and every `EXTRA_REDIRECT_URIS` entry. No images or scripts from other hosts. No character data, no counts — it is world-readable |
| `GET /robots.txt` | Crawler rules: everything open except `/auth/`, `/oauth/` and the MCP path; names `/sitemap.xml` |
| `GET /sitemap.xml` | The indexable pages: `/` and `/llms.txt`, absolute URLs from `PUBLIC_URL` |
| `GET /llms.txt` | [llms.txt](https://llmstxt.org) summary for language models: this instance's MCP endpoint, whether loopback callbacks are allowed and the redirect URIs it lists (`EXTRA_REDIRECT_URIS` verbatim), how to connect, what it can and cannot do, links to the docs |
| `GET /llms-full.txt` | `/llms.txt`, then `docs/TOOLS.md` and `docs/AUTH.md` as compiled in (`docs/docs.gen.go`, `make generate`; a test fails when they drift from the files) |
| `GET /.well-known/security.txt` | RFC 9116: GitHub private advisories as `Contact`, `Expires` one calendar month after today's UTC date (clamped to the month's last day), `SECURITY.md` as `Policy` |
| `GET /.well-known/mcp-registry-auth` | MCP Registry HTTP domain proof from `MCP_REGISTRY_AUTH` (§2); `404` when unset |
| `GET /.well-known/mcptry-verify.txt` | mcptry.com domain proof: the line from `MCPTRY_VERIFY` (§2) as plain text; `404` when unset |
| `GET /favicon.ico`, `/favicon.svg`, `/icon.svg`, `/icon.png`, `/apple-touch-icon.png`, `/og.png` | Icons and the 1200×630 link-preview image. The SVGs in `docs/assets` are the only sources: `make assets` renders the PNG and ICO files into the git-ignored `.build/assets` and compiles them, with the two SVGs, into string constants in `internal/service/http/assets.gen.go`. Tests fail when an SVG constant drifts from its file or a PNG/ICO constant has the wrong size. `/` carries Open Graph and Twitter card tags pointing at `/og.png` |
| `GET /auth/login` | Redirect to `/oauth/authorize` |
| `GET /auth/callback` | EVE SSO callback → 302 back to the MCP client with `code` or `error`, and `iss` (§3.1). A callback that cannot be tied to a client renders a static catalog page. CCP query strings and Go errors stay in the log |
| `GET /.well-known/oauth-protected-resource` | PRM |
| `GET /.well-known/oauth-authorization-server` | AS metadata |
| `POST /oauth/register` | DCR |
| `GET /oauth/authorize` | Check the client and its redirect URI, then 302 to EVE SSO; 302 back to the client with `error=server_error` if the login cannot be started |
| `POST /oauth/token` | Code / refresh exchange |
| `POST\|GET /mcp` | MCP Streamable HTTP (outside OpenAPI) |

Internal listener:

| Route | Purpose |
|---|---|
| `GET /healthz` | Liveness: the process is up and serving. `{"status":"ok"}`, no dependency touched |
| `GET /readyz` | Readiness: liveness plus a Postgres ping under a short timeout; `503` when the ping fails |
| `GET /metrics` | Prometheus — see §11 |

The split is what keeps a pod with an unreachable database out of the
Service without restarting it in a loop: it can serve nothing, but
killing it fixes nothing either. Readiness answers the first, liveness
declines to answer the second.

## 7. Go layout

```
api/                    http.yaml + http.cfg.yaml (oapi-codegen)
cmd/eve-mcp/            package main: main.go (composition root),
                        config.go (env, no prefix)
internal/
  adapter/              external systems; each package owns its Options
    esi/                ESI contract (Client, Resolver, Result, name
                        types); http/ implements it (resolver, name
                        cache, bucket)
    sso/                SSO contract (Client, CharacterToken);
                        http/ implements it (PKCE, token, revoke, JWKS)
  postgres/             pool only (Open, Pool, Close); pgtest/ for tests
  domain/               entity + contract; implementation nested
    character/          identity + repository; pgx/ implements it
    oauthclient/        MCP DCR client + repository; pgx/
    loginstate/         in-flight SSO handshake + repository; pgx/
    authcode/           one-time MCP code + repository; pgx/
    confirm/            one-shot consent token + repository; pgx/
    session/            MCP connection + EVE grant; pgx/
    mutation/           audit log + mail cap; pgx/
    sweeplock/          the lock one sweeping pod holds; pgx/
    write/              capability and scope catalog
  j/                    map[string]any helpers, above the layer split
  usecase/              business logic; a package exports its own types
    session/            a character's identity and EVE grant
    oauth/              MCP authorization server: clients, sign-in,
                        tokens, access check
    eve/                the tools, one function per tool, the write
                        guard (confirm cycle, mail cap, audit row)
                        and how a failure is classified
    grant/              when CCP is asked to revoke a grant (§3.1)
    sweep/              expiry, client purge, abandoned grants
  service/              transport; depends on usecase only
    http/               generated OpenAPI, OAuth and page handlers,
                        bearer check, both listeners
    mcp/                tool announcements, the answer of a tool call
                        and its error sentences, instructions
tests/                  everything that is not a unit test: tool-
                        definition rules, read-tool smoke, protocol;
                        the catalogue check lands here later.
                        Recorded ESI fixtures live with the esitest
                        transport (`adapter/esi/http/esitest`); the
                        fake CCP login host is `adapter/sso/http/ssotest`
```

Import direction: `service → usecase → adapter | domain`; domain imports
nothing above stdlib. Process config maps to `Options` in `main` only.

Dependencies: `modelcontextprotocol/go-sdk`, `golang-jwt/jwt/v5`,
`jackc/pgx/v5`, `pressly/goose` (migrations), `caarlos0/env`,
`joho/godotenv`, `oapi-codegen` (tool + runtime).

## 8. Data model (PostgreSQL)

The full normative schema — every column, constraint, index, TTL and
sweep rule — is **[DB.md](DB.md)**; a schema change lands in the same
commit as its DB.md change and migration (goose SQL, applied by
CI/CD or by hand — not at process start, RULES.md §14).

Shape in one breath: `characters` (identity = CCP id, soft-deleted) →
`sessions` (one live per character; carries the sign-in's EVE grant,
`valid_til` 30 d, `FOR UPDATE` around refresh) → consumables
(`login_states`, `auth_codes`, `confirm_tokens` — deleted on use) +
`oauth_clients`, `mutations`. **No cache tables and no secrets tables**:
ESI responses, names and reference prices live in pod memory (§5.1);
the JWT key is the `HMAC_KEY` env. No migrations from earlier layouts —
players re-authenticate once.

`mutations` is the audit log: one append-only row per in-game change the
server attempted, with the character, the session, the tool, the
arguments digest, a short summary and the outcome. It answers "what did
the assistant actually do" (PRD §8 success criterion) and it is where
the mail cap counts from (§5.4). It stores no message bodies.

## 9. ESI usage rules

- Every request: identifying `User-Agent` (with `CONTACT`, per CCP's
  developer guidelines — no contact means no warning before a ban) and
  the pinned `X-Compatibility-Date`. A request without one is served the
  oldest compatibility date CCP still keeps, which is not what any of
  this is written against.
- **Moving the pinned date is a re-verification, not a bump.** CCP
  publishes a new compatibility date precisely for the changes that
  break readers: removing response fields, changing their types,
  dropping enum values, adding required parameters. So every response
  shape this server parses has to be re-checked against
  `esi.evetech.net/meta/openapi.json` on the new date — the endpoint
  table in ESI.md is the checklist, and the diff is mechanical enough to
  script. The `/route/` change (GET `flag` → POST `preference`) is what
  this looks like when it happens. The mechanism is
  `CONTACT=you@example.com go test ./tests -run TestFixtures -update`
  on the new date, then a review of the `testdata` diff: that flag is
  the only path in the tree that talks to CCP, and it never runs in CI.
  It records nothing without `CONTACT`, and a fixture is not written
  when ESI answers with a status the catalog does not expect. What
  ESI tells only a signed-in character is never recorded: those
  fixtures are written by hand (`Written` in `esitest.Catalog`).
  Order books are the exception to re-recording: a test quotes the
  prices in them, so a recorded book (`Snapshot` in `esitest.Catalog`)
  is kept by `-update`. Delete its file to record that market again,
  then read the new numbers into the tests.
- `/route/` is POST with `preference` in the body.
- ESI search is prefix-only; `eve_universe_search` shortens the prefix
  and retries.
- `/universe/names` is one shared id space; group ids resolve via
  `Resolver.GroupName`, never through `/universe/names`. Planets and
  moons are not in it either, and one id it does not know answers
  `404` for the whole request: they are named at
  `/universe/planets/{id}` and `/universe/moons/{id}`.
- Respect cache timers: never re-fetch before expiry (the cache layer
  guarantees this).
- Every response, success or failure, updates the error-limit state and
  charges the calling character's error budget when it is ≥ 400 (§5.3).

## 10. Deployment

- **Releases:** a `v*` tag is the release. CI builds it into
  `ghcr.io/truewebber/eve-online-mcp:{tag}` (and `:latest`); nothing
  else is published. The Docker build context keeps `.git` so the
  binary carries the tag. How an instance is deployed — chart, values,
  rollout, its MCP Registry listing — belongs to that instance, not to
  this repository.
- **Kubernetes:** a Deployment, `replicas >= 1`, rolling updates, no
  volumes; env (`DATABASE_URL`,
  `CLIENT_ID`, `HMAC_KEY`, …) from a Secret; `LISTEN_HOST_PORT` and
  `INTERNAL_LISTEN_HOST_PORT` set to `0.0.0.0:{port}` so the kubelet
  and the Service can reach them; `PUBLIC_URL` set (§2); liveness →
  `GET /healthz` and readiness → `GET /readyz` on the internal port;
  internal port has no Ingress exposure. Postgres is a cluster service,
  provisioned separately. Goose stays outside the deployment (rollout
  below).
- **Above one replica:** hash `/mcp` onto pods by the `Authorization`
  header (nginx ingress `upstream-hash-by: "$http_authorization"`) so a
  character keeps its cache and its counters for as long as its access
  token lives — an hour, not the session (§1). Without it the service
  still works, with each character's allowance multiplied by the number
  of pods it lands on. Size the pool: every pod opens its own
  pgx pool, so `pool_max_conns × replicas` must stay inside Postgres's
  `max_connections`, and past a few dozen pods that means PgBouncer.
- **Reaching the public listener:** the Cloudflare tunnel is the only
  intended path in. If the tunnel runs as a sidecar in the same pod,
  keep `LISTEN_HOST_PORT` on loopback and treat `CF-Connecting-IP` as
  trusted (§3.1); if it terminates elsewhere, the Service must not be
  reachable from anywhere but the tunnel, and until that is true the
  header is ignored in favour of the socket address.
- **Local dev:** any reachable Postgres (e.g. `docker run postgres`),
  `DATABASE_URL` in `./.env`, `./eve-mcp` in the foreground.
- **Image:** CI builds `linux/amd64` and `linux/arm64` on every pull
  request and `v*` tag, and pushes it only for the tag. Each
  architecture builds on a runner of its own, without emulation. The
  pipeline is lint, tests against a throwaway Postgres (goose in the
  job, not in the binary), then the image; a push to `master` runs lint
  and tests only. No CI step talks to CCP or needs a character.
- **Rollout:** migrations are forward-only and run in the deploy
  pipeline (or by hand) before the new image serves traffic — never
  inside `Open` (RULES.md §14). A migration must therefore be
  compatible with the pods still serving the previous image; anything
  that is not gets split across two deploys.

## 11. Observability

- Now: `/healthz`, `/readyz`, structured process logs to stdout,
  the `mutations` audit log (§8), which is queryable with SQL and is
  the only durable record of in-game changes, and Prometheus `/metrics`
  on the internal listener — RED for the ESI client and for the public
  HTTP listener (request count and duration by method, status, and a
  path *template*). ESI path labels are the route pattern set on the
  outbound request (`http.Request.Pattern`) when `esi.Path` is
  assembled; parameters become `{id}`. Public path labels are the mux
  pattern, or `other`. Never a raw id or an unmatched URL. Series are per pod and must be summed
  across replicas. The internal listener itself is not counted.

## 12. Deltas vs current code (implementation checklist)

Done and holding: PostgreSQL as the durable store (T03–T07); write and
corp tools always registered, confirm 300 s and mail cap 5/h as
constants, no write budget (T08); per-character ESI token bucket 400 /
2 per s with `UserRateLimited` (T09). The alt-add ownership refuse (T10)
went away with item 1.

Landed since, ahead of the board: **item 5** in full — the ESI response
cache, id→name cache and reference prices are bounded pod memory and the
cache tables are dropped — and the half of item 4 that swaps the
boot-time migrator for goose applied from outside the binary; **item 0**
(recorded ESI fixtures and a throwaway Postgres); and **item 1** — there
is no `users` table, JWT `sub` is the character id, no tool takes a
`character` parameter, and there is no alt-add path.

Remaining, in dependency order:

2. **Sessions own the EVE grant** (§3.1, §3.2, §8, DB.md): `sessions`
   table (BIGINT identity ids, a nullable `refresh_token` and `scopes`
   on the session, `valid_til` 30 d, creation-only metadata, partial
   unique "one live per character"); `sid` claim in access + refresh
   tokens; the exchange takes `pg_advisory_xact_lock` on the character
   first, revokes every predecessor with `revoked_at IS NULL` and clears
   their token, which is not revoked at CCP (§3.1); confirm tokens
   carry `session_id` with `ON DELETE CASCADE` (§4.1). `FOR UPDATE`
   moves from `characters` to `sessions`, with the post-lock re-read.
3. **The runtime is keyed by both** (§3.4): per-character state under
   `sub` (response cache, allowance, error budget), per-sign-in state
   under `sid` (refresh token, granted scopes, cached access token), and
   a request whose `sid` differs from the cached one rebuilds the grant
   half before doing anything. Every authorization verdict is charged to
   the `sid` that produced it. Small, and the only thing standing between
   items 1–2 and a sign-in that revokes itself on the next pod.
4. **Schema per DB.md**: the migrator becomes goose, applied by CI/CD
   or by hand (not at boot), with a first migration that creates the
   target schema outright
   — nothing transforms the `users` era, that database is dropped once by
   hand; soft deletes on entities; drop `users`, `http_cache`, `names`,
   `blobs` and `app_secrets`; add `sessions` and `mutations`; the JWT
   key moves to the required `HMAC_KEY` env (§2).
5. **In-memory caches** (§5.1): ESI responses (256 MiB / 2000 entries /
   8 MiB body cap), id→name (50 000), reference prices (1 h) become
   bounded structures in `adapter/esi`.
6. **Both scope checks** (§3.2, §3.5): compare the granted `scp` against
   the required set at the callback and end the sign-in there, with
   `access_denied` to the client and the missing scopes in the log; and revoke the
   session on `invalid_grant`, on `owner_hash` change and on scope
   drift, so a client is forced through `401` → OAuth. The second is
   what makes the product recoverable — items 1–5 without it leave
   connections whose only cure is deleting the server entry in the
   client. The first is what stops the second from becoming an endless
   browser loop the day a host forgets one scope in the application
   registration.
7. **Audit log** (§8, §4.1, §5.4): `mutations` table, `Guard.Record`
   writes outcome rows, the mail cap counts from it under an advisory
   lock keyed by character, `mail_log` goes away, `eve_auth_status`
   reports remaining sends from it.
8. **Per-character error budget** (§5.3): attribute every ≥ 400 ESI
   response to its character, min(20, ⅕ of the shared remainder) per
   60 s, `UserRateLimited`.
9. **Sweeps** (DB.md): the runner under `pg_try_advisory_lock`, and the
   three rules that did not exist before — expiring sessions past
   `valid_til` (set `revoked_at`, clear the token, ask CCP to revoke it
   on the terms of §3.1), hard deletion of long-soft-deleted
   `oauth_clients`, and deleting an abandoned `auth_codes` row with a
   revoke of its parked grant on the same terms.
   Without the first, a player who signs in once leaves a usable EVE
   grant in the database forever and the 30-day lifetime is a claim
   about our JWTs only.
10. **Config and edges** (§2, §5.5, §6, §10): `EXTRA_REDIRECT_URIS`;
    `PUBLIC_URL` required, HTTPS-validated, and the base
    URL never taken from `Host`; `HMAC_KEY` length check; the per-IP
    limit widened to every unauthenticated public route, `GET /`
    included; the `CF-Connecting-IP` trust rule; `/readyz` with its
    Postgres ping; the `0.0.0.0` binds and — above one replica — the
    bearer-hash affinity annotation (§1, hour-scale stickiness, not
    exactness).
11. **Catalog conformance** (§4, §4.2, §4.3): TOOLS.md as written — 52
    tools, no `character`, no bound syntax in descriptions, enums
    validated instead of falling through, `eve_calendar_list`,
    `eve_mail_compose`, the CSPA-priced `eve_mail_send` preview, and
    `eve_corp_overview` answering NPC corporations — plus the
    `instructions` string as its Server instructions section spells it
    out.
12. **Pagination** (§4, TOOLS.md): the class per tool — cursor
    passthrough, `page` passthrough, `offset` over a folded result, or
    nothing — across 19 list tools, the matching `next_cursor` /
    `total_pages` / `total` response fields, and `page`/`offset` in
    `patchBounds`.
13. **The catalogue check** — its own item because it is a parser,
    not a flag: read TOOLS.md's per-tool tables (names,
    required/optional, types, descriptions, bounds, pagination
    parameters) and diff them against a running server's `tools/list`;
    then the same for `instructions`, and for ESI.md's call-site column
    in both directions, so a row naming a call site that does not exist
    fails the build.
14. Update `.env.example` and the `api/http.yaml` description to the env
    set and topology above (`README.md` is already in step).
15. Metrics endpoint (§11) — the rest of `/metrics` after everything else
    lands.
