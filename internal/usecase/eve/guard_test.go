package eve

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/truewebber/gopkg/log"

	characterpgx "github.com/truewebber/eve-online-mcp/internal/domain/character/pgx"
	confirmpgx "github.com/truewebber/eve-online-mcp/internal/domain/confirm/pgx"
	mutationpgx "github.com/truewebber/eve-online-mcp/internal/domain/mutation/pgx"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"
)

func authz(args map[string]any, token string, scopes []string) write.Authz {
	return write.Authz{Tool: write.ToolMailSend, Capability: write.CapMailSend, Args: args, Token: token, Scopes: scopes}
}

type guardedSession struct {
	sessionID int64
	persist   guardPersist
	logger    log.Logger
}

func (s guardedSession) guard(t *testing.T) *write.Guard {
	t.Helper()
	g, err := write.NewGuard(s.persist, 1, s.sessionID, s.logger)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func openGuardedSession(t *testing.T) guardedSession {
	t.Helper()
	ctx := context.Background()
	logger := mocks.QuietLogger(gomock.NewController(t))
	pool := pgtest.Open(t, logger).Pool()
	if err := pgtest.Repo(t, characterpgx.New, pool).Upsert(ctx, character.Character{ID: 1, Name: "P", OwnerHash: "h"}); err != nil {
		t.Fatal(err)
	}
	row, err := pgtest.Repo(t, sessionpgx.New, pool).Create(ctx, dbsession.Session{
		CharacterID: 1, RefreshToken: "rt", Scopes: []string{}, MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}

	return guardedSession{
		sessionID: row.ID, logger: logger,
		persist: guardPersist{
			mutations: pgtest.Repo(t, mutationpgx.New, pool), confirms: pgtest.Repo(t, confirmpgx.New, pool),
		},
	}
}

func recordOK(t *testing.T, g *write.Guard, args map[string]any) {
	t.Helper()
	if err := g.Record(context.Background(), write.Record{
		Tool: write.ToolMailSend, Capability: write.CapMailSend, Args: args, Outcome: write.OutcomeOK,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardMailCapUsesMutations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	g := openGuardedSession(t).guard(t)
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 5 {
		if _, err := g.Authorize(ctx, authz(nil, "", scopes)); err != nil {
			t.Fatal(err)
		}
		recordOK(t, g, nil)
	}
	_, err := g.Authorize(ctx, authz(nil, "", scopes))
	var blocked write.BlockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.Msg, "Mail budget exhausted") {
		t.Fatalf("sixth %v", err)
	}
}

func TestConcurrentFifthMailWriteBlocked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	opened := openGuardedSession(t)
	g := opened.guard(t)
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 4 {
		recordOK(t, g, nil)
	}
	preview := func(g *write.Guard) string {
		t.Helper()
		out, err := g.Authorize(ctx, authz(nil, "", scopes))
		if err != nil {
			t.Fatal(err)
		}
		token, ok := out.Required["confirm_token"].(string)
		if !ok || token == "" {
			t.Fatalf("preview %+v", out)
		}

		return token
	}
	g1, g2 := opened.guard(t), opened.guard(t)
	t1, t2 := preview(g1), preview(g2)
	var wg sync.WaitGroup
	errc := make(chan error, 2)
	send := func(g *write.Guard, token string) {
		defer wg.Done()
		_, err := g.Authorize(ctx, authz(nil, token, scopes))
		if err != nil {
			errc <- err

			return
		}
		errc <- g.Record(ctx, write.Record{
			Tool: write.ToolMailSend, Capability: write.CapMailSend, Outcome: write.OutcomeOK,
		})
	}
	wg.Add(2)
	go send(g1, t1)
	go send(g2, t2)
	wg.Wait()
	close(errc)
	var sent, blocked int
	for err := range errc {
		var wb write.BlockedError
		switch {
		case err == nil:
			sent++
		case errors.As(err, &wb):
			blocked++
		default:
			t.Fatal(err)
		}
	}
	if sent != 1 || blocked != 1 {
		t.Fatalf("sent %d blocked %d", sent, blocked)
	}
}

func TestFailedESIWriteRecorded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	opened := openGuardedSession(t)
	if err := opened.guard(t).Record(ctx, write.Record{
		Tool: "eve_ui_set_waypoint", Capability: "waypoint",
		Args:    map[string]any{"destination_id": 30000142},
		Outcome: write.OutcomeError, ESIStatus: 520, Error: "ESI 520 on /ui/autopilot/waypoint",
	}); err != nil {
		t.Fatal(err)
	}
	n, err := opened.persist.mutations.CountMailCap(ctx, 1)
	if err != nil || n != 0 {
		t.Fatalf("waypoint counted as mail %d %v", n, err)
	}
}

func TestRefusalBeforeESINotRecorded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	opened := openGuardedSession(t)
	g := opened.guard(t)
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 5 {
		recordOK(t, g, nil)
	}
	_, err := g.Authorize(ctx, authz(map[string]any{
		"subject": "x", "body": "should not be stored",
	}, "", scopes))
	if !errors.As(err, new(write.BlockedError)) {
		t.Fatalf("want blocked, got %v", err)
	}
	n, err := opened.persist.mutations.CountMailCap(ctx, 1)
	if err != nil || n != 5 {
		t.Fatalf("refusal inserted a row %d %v", n, err)
	}
}
