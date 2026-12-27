package character

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("character: not found")

type Character struct {
	ID        int64
	Name      string
	OwnerHash string
	CreatedAt time.Time
	DeletedAt *time.Time
}

func (c Character) Live() bool { return c.DeletedAt == nil }

//go:generate go tool go.uber.org/mock/mockgen -destination=../../mocks/character.go -package=mocks -mock_names=Repository=MockCharacterRepository github.com/truewebber/eve-online-mcp/internal/domain/character Repository
type Repository interface {
	Upsert(ctx context.Context, c Character) error
	Get(ctx context.Context, id int64) (*Character, error)
	Delete(ctx context.Context, id int64) error
}
