package pgx

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"

	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

func openRepo(t *testing.T) *Repo {
	t.Helper()
	db := pgtest.Open(t, mocks.QuietLogger(gomock.NewController(t)))

	return pgtest.Repo(t, New, db.Pool())
}

func TestTakeOnce(t *testing.T) {
	t.Parallel()
	repo := openRepo(t)
	ctx := context.Background()
	const characterID int64 = 2112000001
	if err := repo.Put(ctx, authcode.Code{
		Value: "abc", CharacterID: characterID, MCPClientID: "c",
		RedirectURI: "http://localhost/cb", CodeChallenge: "ch",
		ExpiresAt: time.Now().Add(2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Take(ctx, "abc")
	if err != nil || got.CharacterID != characterID {
		t.Fatalf("take %+v err %v", got, err)
	}
	if _, err := repo.Take(ctx, "abc"); !errors.Is(err, authcode.ErrNotFound) {
		t.Fatalf("second take %v", err)
	}
}

func TestTakeExpired(t *testing.T) {
	t.Parallel()
	repo := openRepo(t)
	ctx := context.Background()
	if err := repo.Put(ctx, authcode.Code{
		Value: "old", CharacterID: 1, MCPClientID: "c",
		RedirectURI: "r", CodeChallenge: "h",
		ExpiresAt: time.Now().Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Take(ctx, "old"); !errors.Is(err, authcode.ErrNotFound) {
		t.Fatalf("expired take %v", err)
	}
}

func TestSweepExpired(t *testing.T) {
	t.Parallel()
	repo := openRepo(t)
	ctx := context.Background()
	if err := repo.Put(ctx, authcode.Code{
		Value: "oldc", CharacterID: 7, RefreshToken: "parked",
		MCPClientID: "c", RedirectURI: "r", CodeChallenge: "h",
		ExpiresAt: time.Now().Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Put(ctx, authcode.Code{
		Value: "live", CharacterID: 1, RefreshToken: "keep",
		MCPClientID: "c", RedirectURI: "r", CodeChallenge: "h",
		ExpiresAt: time.Now().Add(2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	swept, err := repo.SweepExpired(ctx)
	if err != nil || swept.Count != 1 {
		t.Fatalf("sweep %+v %v", swept, err)
	}
	if !slices.Equal(swept.Cleared, []authcode.Cleared{{CharacterID: 7, RefreshToken: "parked"}}) {
		t.Fatalf("cleared %+v", swept.Cleared)
	}
	if _, err := repo.Get(ctx, "live"); err != nil {
		t.Fatalf("live code gone: %v", err)
	}
	if _, err := repo.Get(ctx, "oldc"); !errors.Is(err, authcode.ErrNotFound) {
		t.Fatalf("expired still there: %v", err)
	}
}

func TestHasUnexpiredIsACodeOfThatCharacterTheSweepWouldKeep(t *testing.T) {
	t.Parallel()
	repo := openRepo(t)
	ctx := context.Background()
	put := func(value string, characterID int64, expiresIn time.Duration) {
		if err := repo.Put(ctx, authcode.Code{
			Value: value, CharacterID: characterID, RefreshToken: "rt",
			MCPClientID: "c", RedirectURI: "r", CodeChallenge: "h",
			ExpiresAt: time.Now().Add(expiresIn),
		}); err != nil {
			t.Fatal(err)
		}
	}
	put("parked", 8, 2*time.Minute)
	put("abandoned", 9, -time.Minute)
	for characterID, want := range map[int64]bool{8: true, 9: false, 10: false} {
		got, err := repo.HasUnexpired(ctx, characterID)
		if err != nil || got != want {
			t.Errorf("character %d: unexpired %v err %v, want %v", characterID, got, err, want)
		}
	}
	if _, err := repo.Take(ctx, "parked"); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.HasUnexpired(ctx, 8); err != nil || got {
		t.Fatalf("after the exchange took the code: unexpired %v err %v", got, err)
	}
}

func TestNewRefusesNoPool(t *testing.T) {
	t.Parallel()
	if repo, err := New(nil); !errors.Is(err, errPoolRequired) || repo != nil {
		t.Fatalf("repo %v err %v", repo, err)
	}
}
