package eve

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/truewebber/gopkg/log"
	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	characterpgx "github.com/truewebber/eve-online-mcp/internal/domain/character/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/confirm"
	confirmpgx "github.com/truewebber/eve-online-mcp/internal/domain/confirm/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/mutation"
	mutationpgx "github.com/truewebber/eve-online-mcp/internal/domain/mutation/pgx"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"
)

func mailAsks(args map[string]any, token string, scopes []string) writeAuthz {
	return writeAuthz{Tool: write.ToolMailSend, Capability: write.CapMailSend, Args: args, Token: token, Scopes: scopes}
}

type guardedSession struct {
	sessionID int64
	confirms  confirm.Repository
	mutations mutation.Repository
	logger    log.Logger
}

func (s guardedSession) guard() *writeGuard {
	return &writeGuard{
		confirms: s.confirms, mutations: s.mutations, characterID: 1, sessionID: s.sessionID, logger: s.logger,
	}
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
		mutations: pgtest.Repo(t, mutationpgx.New, pool), confirms: pgtest.Repo(t, confirmpgx.New, pool),
	}
}

func recordOK(t *testing.T, g *writeGuard, args map[string]any) {
	t.Helper()
	if err := g.Record(context.Background(), writeRecord{
		Tool: write.ToolMailSend, Capability: write.CapMailSend, Args: args, Outcome: mutation.OutcomeOK,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardMailCapUsesMutations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	g := openGuardedSession(t).guard()
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 5 {
		if _, err := g.Authorize(ctx, mailAsks(nil, "", scopes)); err != nil {
			t.Fatal(err)
		}
		recordOK(t, g, nil)
	}
	_, err := g.Authorize(ctx, mailAsks(nil, "", scopes))
	var blocked blockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.msg, "Mail budget exhausted") {
		t.Fatalf("sixth %v", err)
	}
}

func mailPreviewed(t *testing.T, g *writeGuard, scopes []string) string {
	t.Helper()
	out, err := g.Authorize(t.Context(), mailAsks(nil, "", scopes))
	if err != nil {
		t.Fatal(err)
	}
	token, ok := out.Required["confirm_token"].(string)
	if !ok || token == "" {
		t.Fatalf("preview %+v", out)
	}

	return token
}

func sendConfirmedMail(ctx context.Context, g *writeGuard, token string, scopes []string) error {
	if _, err := g.Authorize(ctx, mailAsks(nil, token, scopes)); err != nil {
		return err
	}

	return g.Record(ctx, writeRecord{
		Tool: write.ToolMailSend, Capability: write.CapMailSend, Outcome: mutation.OutcomeOK,
	})
}

func TestConcurrentFifthMailWriteBlocked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	opened := openGuardedSession(t)
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 4 {
		recordOK(t, opened.guard(), nil)
	}
	g1, g2 := opened.guard(), opened.guard()
	t1, t2 := mailPreviewed(t, g1, scopes), mailPreviewed(t, g2, scopes)
	var wg sync.WaitGroup
	errc := make(chan error, 2)
	wg.Go(func() { errc <- sendConfirmedMail(ctx, g1, t1, scopes) })
	wg.Go(func() { errc <- sendConfirmedMail(ctx, g2, t2, scopes) })
	wg.Wait()
	close(errc)
	var sent, blocked int
	for err := range errc {
		var wb blockedError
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
	if err := opened.guard().Record(ctx, writeRecord{
		Tool: "eve_ui_set_waypoint", Capability: "waypoint",
		Args:    map[string]any{"destination_id": 30000142},
		Outcome: mutation.OutcomeError, ESIStatus: 520, Error: "ESI 520 on /ui/autopilot/waypoint",
	}); err != nil {
		t.Fatal(err)
	}
	n, err := opened.mutations.CountMailCap(ctx, 1)
	if err != nil || n != 0 {
		t.Fatalf("waypoint counted as mail %d %v", n, err)
	}
}

func TestRefusalBeforeESINotRecorded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	opened := openGuardedSession(t)
	g := opened.guard()
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 5 {
		recordOK(t, g, nil)
	}
	_, err := g.Authorize(ctx, mailAsks(map[string]any{
		fSubject: "x", fBody: "should not be stored",
	}, "", scopes))
	if !errors.As(err, new(blockedError)) {
		t.Fatalf("want blocked, got %v", err)
	}
	n, err := opened.mutations.CountMailCap(ctx, 1)
	if err != nil || n != 5 {
		t.Fatalf("refusal inserted a row %d %v", n, err)
	}
}
