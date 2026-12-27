package session

const playerCorpIDFloor = 98_000_000

type Character struct {
	CharacterID   int
	CharacterName string
	OwnerHash     string
	Scopes        []string
}

type Corporation struct {
	Character       Character
	CorporationID   int
	CorporationName string
	Ticker          string
	Public          map[string]any
	Roles           map[string]struct{}
	RolesAtHQ       map[string]struct{}
	RolesAtBase     map[string]struct{}
	RolesAtOther    map[string]struct{}
}

func (c Corporation) IsNPC() bool { return c.CorporationID < playerCorpIDFloor }

func (c Corporation) HasRole(needed ...string) bool {
	if _, ok := c.Roles["Director"]; ok {
		return true
	}
	for _, role := range needed {
		if _, ok := c.Roles[role]; ok {
			return true
		}
	}

	return false
}
