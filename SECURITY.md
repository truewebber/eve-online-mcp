# Security policy

eve-mcp holds EVE SSO refresh tokens and can request in-game actions on a
character's behalf, so a vulnerability here is a vulnerability in someone's
EVE account. Please report it privately.

## Reporting

Open a private advisory:
<https://github.com/truewebber/eve-online-mcp/security/advisories/new>.

Do not open a public issue, and do not test against other players'
characters on the public instance (`eve-mcp.twb.one`) — use your own
characters or run your own instance (see the README).

Useful to include: the route or tool, the request, what you expected, what
happened, and whether a token, another character's data, or an unconfirmed
write was reachable.

## Scope

In scope: the OAuth flow (`/oauth/*`, `/auth/*`, `/.well-known/*`), the MCP
endpoint, session and token handling, the write-confirmation cycle, rate and
error-budget limits, and anything that leaks one character's data to another
connection.

Out of scope: CCP's ESI and SSO themselves, denial of service by volume, and
reports that need a compromised client machine.

Only the latest commit on `master` and the public instance are supported.
