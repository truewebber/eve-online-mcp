package mcp

import (
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerCharacter(s *mcp.Server, tools *eve.Tools) {
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_character_skills",
		Title:       "Skills",
		Description: "Trained skills with levels and skill points.\n\nPrefer `search` over dumping everything: to answer \"can I fly a Drake\" you want the handful of relevant skills, not all 118.\n\nOne subtlety worth surfacing to the user: `active_level` can be lower than `level`. That means the account is on an Alpha (free) clone. The result also carries `subscription` (`alpha` or `omega`) from that same signal.\n\nReturns: total_sp, unallocated_sp, skills_known, at_level_5, subscription, skills[].",
	}), call(tools.CharacterSkills))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_character_skill_queue",
		Title:       "Skill queue",
		Description: "The training queue: what is training now, what follows, and when it runs dry.\n\nAn empty queue means the character is accruing nothing — always worth telling the user.\n\nAlso carries `subscription` (`alpha` or `omega`), inferred from skill caps. Alpha does not train while offline; Omega does.\n\nReturns: queued_skills, training_now, queue_empty_in, queue_ends, subscription, queue[].",
	}), call(tools.CharacterSkillQueue))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_character_clones",
		Title:       "Clones and implants",
		Description: "Jump clones with their locations and implants, plus the active clone's implants.\n\nUseful for \"where can I jump to\" and \"what implants would I lose if I died right now\".\n\nReturns: home_station, last_clone_jump, active_implants[], jump_clones[].",
	}), call(tools.CharacterClones))
	addTool(s, reading(&mcp.Tool{
		Name:        "eve_character_standings",
		Title:       "Standings and loyalty points",
		Description: "NPC faction and corporation standings, plus loyalty point balances.\n\nStandings run -10 to +10 and gate agent access, broker fees and whether a faction's navy shoots you.\n\nReturns: loyalty_points[], standings[] sorted best-first.",
	}), call(tools.CharacterStandings))
}
