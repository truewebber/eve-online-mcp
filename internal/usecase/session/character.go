package session

type Character struct {
	CharacterID   int
	CharacterName string
	OwnerHash     string
	Scopes        []string
}
