package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerAccount(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_server_status",
		Title:       "Server status",
		Description: "Tranquility server status: player count, build version, uptime, VIP mode.\n\nAlso the cheapest way to confirm this server can reach ESI at all. EVE has a daily downtime around 11:00 UTC; a low player count right after it is normal, not a bug.\n\nReturns: server_version, players, vip, start_time, data_age.",
	}), call(tools.ServerStatus))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_auth_status",
		Title:       "Connection status",
		Description: "Who this connection is, and which in-game changes it can make.\n\nCall this before anything else when you do not know the setup, and always before promising the user an in-game change. This connection is signed in as exactly one character and acts only as that character; there is no way to add or switch to another one from here — that is a second server entry in the client, signed in separately.\n\nReturns: character, corporation, capabilities, capability_reference, outward_facing_capabilities, mails_last_hour, mails_remaining_this_hour, mail_cap_per_hour, pending_confirmations, confirm_ttl_seconds, confirm, session_expires_at.",
	}), call(tools.AuthStatus))
	addTool(s, changing(&mcp.Tool{
		Name:        "eve_auth_logout",
		Title:       "Sign out",
		Description: "Sign this connection out and revoke the server's access to its character.\n\nEnds the connection: the stored EVE authorization is revoked at CCP and every following call fails until the user signs in again through the browser. Destroys nothing in game. There is no argument — a connection can only log out the character it is.\n\nReturns: removed, character_id, character.",
	}, effect{Destructive: true, OpenWorld: false}), call(tools.AuthLogout))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_character_overview",
		Title:       "Character overview",
		Description: "Everything you would glance at on logging in: corp, ISK, location, ship, training, Alpha/Omega.\n\nThe best first call for almost any question about how the character is doing — it fuses eight ESI endpoints into roughly 200 tokens and tells you what to drill into next. It already includes the wallet balance, what is training, and subscription. ESI has no account-level flag: Alpha means at least one skill's active level is below its trained level; otherwise Omega. A new Alpha who never trained past the free caps looks like Omega.\n\nPartial results are normal: if one underlying endpoint fails, the rest still come back rather than the whole call erroring.\n\nReturns: name, corporation, alliance, security_status, wallet_isk, online, solar_system, docked_at, ship_type, training_now, queue_ends, remaps_available, subscription.",
	}), call(tools.CharacterOverview))
}
