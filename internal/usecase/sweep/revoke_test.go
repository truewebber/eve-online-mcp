package sweep

import (
	nhttp "net/http"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	ssohttp "github.com/truewebber/eve-online-mcp/internal/adapter/sso/http"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso/http/ssotest"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	authcodepgx "github.com/truewebber/eve-online-mcp/internal/domain/authcode/pgx"
	confirmpgx "github.com/truewebber/eve-online-mcp/internal/domain/confirm/pgx"
	loginstatepgx "github.com/truewebber/eve-online-mcp/internal/domain/loginstate/pgx"
	mutationpgx "github.com/truewebber/eve-online-mcp/internal/domain/mutation/pgx"
	oauthclientpgx "github.com/truewebber/eve-online-mcp/internal/domain/oauthclient/pgx"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"
	sweeplockpgx "github.com/truewebber/eve-online-mcp/internal/domain/sweeplock/pgx"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"
)

const sweptPilot = 90000037

type runnerAtCCP struct {
	runner *Runner
	db     *postgres.DB
	ccp    *ssotest.CCP
	client *ssohttp.Client
}

func openRunnerAtCCP(t *testing.T) runnerAtCCP {
	t.Helper()
	logger := mocks.QuietLogger(gomock.NewController(t))
	db := pgtest.Open(t, logger)
	pool := db.Pool()
	ccp, err := ssotest.New()
	if err != nil {
		t.Fatal(err)
	}
	client, err := ssohttp.New(sso.Options{
		ClientID: "eve-app", ClientSecret: "s3cret", CallbackURL: "https://mcp.test/auth/callback", UserAgent: "eve-mcp-test",
	}, &nhttp.Client{Transport: ccp}, logger)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := sweeplockpgx.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	runner, err := New(Options{
		Lock:      lock,
		Logins:    pgtest.Repo(t, loginstatepgx.New, pool),
		Codes:     pgtest.Repo(t, authcodepgx.New, pool),
		Confirms:  pgtest.Repo(t, confirmpgx.New, pool),
		Sessions:  pgtest.Repo(t, sessionpgx.New, pool),
		Mutations: pgtest.Repo(t, mutationpgx.New, pool),
		Clients:   pgtest.Repo(t, oauthclientpgx.New, pool),
		SSO:       client,
		Logger:    logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	seedCharacter(t, db, sweptPilot)

	return runnerAtCCP{runner: runner, db: db, ccp: ccp, client: client}
}

func (a runnerAtCCP) refreshTokenOfNewGrant(t *testing.T) string {
	t.Helper()
	code := a.ccp.LogInCode(ssotest.Pilot{CharacterID: sweptPilot, Name: "P", Owner: "h", Scopes: []string{}})
	tok, err := a.client.ExchangeCode(t.Context(), code, "verifier")
	if err != nil {
		t.Fatal(err)
	}

	return tok.RefreshToken
}

func (a runnerAtCCP) session(t *testing.T, expired bool) {
	t.Helper()
	row, err := a.runner.sessions.Create(t.Context(), dbsession.Session{
		CharacterID: sweptPilot, RefreshToken: a.refreshTokenOfNewGrant(t), Scopes: []string{}, MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !expired {
		return
	}
	if _, err := a.db.Pool().Exec(t.Context(), ageValidTilSQL, row.ID); err != nil {
		t.Fatal(err)
	}
}

func (a runnerAtCCP) code(t *testing.T, value string, expiresIn time.Duration) {
	t.Helper()
	if err := a.runner.codes.Put(t.Context(), authcode.Code{
		Value: value, CharacterID: sweptPilot, RefreshToken: a.refreshTokenOfNewGrant(t),
		MCPClientID: "c", RedirectURI: "r", CodeChallenge: "h", ExpiresAt: time.Now().Add(expiresIn),
	}); err != nil {
		t.Fatal(err)
	}
}

// When a code expires: a parked one is still waiting for its exchange, an abandoned one is past it.
const (
	parked    = 2 * time.Minute
	abandoned = -time.Minute
)

type sweptSignIns struct {
	name       string
	seed       func(*testing.T, runnerAtCCP)
	requests   int
	grantsLeft int
}

func signInsToSweep() []sweptSignIns {
	return []sweptSignIns{
		{name: "an expired session and nothing else", requests: 1, grantsLeft: 0, seed: func(t *testing.T, a runnerAtCCP) {
			t.Helper()
			a.session(t, true)
		}},
		{name: "an expired session and an unexpired code", requests: 0, grantsLeft: 2, seed: func(t *testing.T, a runnerAtCCP) {
			t.Helper()
			a.session(t, true)
			a.code(t, "parked", parked)
		}},
		{name: "an expired session and an expired code", requests: 2, grantsLeft: 0, seed: func(t *testing.T, a runnerAtCCP) {
			t.Helper()
			a.session(t, true)
			a.code(t, "abandoned", abandoned)
		}},
		{name: "an expired code and nothing else", requests: 1, grantsLeft: 0, seed: func(t *testing.T, a runnerAtCCP) {
			t.Helper()
			a.code(t, "abandoned", abandoned)
		}},
		{name: "an expired code and a live session", requests: 0, grantsLeft: 2, seed: func(t *testing.T, a runnerAtCCP) {
			t.Helper()
			a.code(t, "abandoned", abandoned)
			a.session(t, false)
		}},
		{name: "an expired code and an unexpired code", requests: 0, grantsLeft: 2, seed: func(t *testing.T, a runnerAtCCP) {
			t.Helper()
			a.code(t, "abandoned", abandoned)
			a.code(t, "parked", parked)
		}},
	}
}

func TestTheSweepsRevokeAtCCPOnlyWhenNoSignInOfTheCharacterIsLeft(t *testing.T) { //nolint:tparallel // subtests share the parent's store lock
	t.Parallel()
	for _, tc := range signInsToSweep() {
		t.Run(tc.name, func(t *testing.T) {
			a := openRunnerAtCCP(t)
			tc.seed(t, a)
			a.runner.Once(t.Context())
			sent := a.ccp.Revokes()
			if len(sent) != tc.requests {
				t.Fatalf("revoke requests %d, want %d: %+v", len(sent), tc.requests, sent)
			}
			for _, req := range sent {
				if !req.Accepted {
					t.Error("CCP did not accept the revoke")
				}
			}
			if left := a.ccp.LiveGrants(sweptPilot); left != tc.grantsLeft {
				t.Errorf("grants left at CCP %d, want %d", left, tc.grantsLeft)
			}
		})
	}
}
