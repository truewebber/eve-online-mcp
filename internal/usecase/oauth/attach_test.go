package oauth

import (
	"context"
	"errors"
	nhttp "net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	ssohttp "github.com/truewebber/eve-online-mcp/internal/adapter/sso/http"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	authcodepgx "github.com/truewebber/eve-online-mcp/internal/domain/authcode/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	characterpgx "github.com/truewebber/eve-online-mcp/internal/domain/character/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	loginstatepgx "github.com/truewebber/eve-online-mcp/internal/domain/loginstate/pgx"
	oauthclientpgx "github.com/truewebber/eve-online-mcp/internal/domain/oauthclient/pgx"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	redirect      = "http://localhost:1/cb"
	janeDoe       = "Jane Doe"
	newRT         = "new-rt"
	altName       = "Alt"
	testHMACKey   = "0123456789abcdef0123456789abcdef"
	scopePublic   = "publicData"
	testPublicURL = "http://127.0.0.1:8765"
	testMCPPath   = "/mcp"
	mcpState      = "mcp-state"
	exampleURL    = "https://eve.example.com"
)

func openDB(t *testing.T) *postgres.DB {
	t.Helper()

	return pgtest.Open(t, mocks.QuietLogger(gomock.NewController(t)))
}

func characters(t *testing.T, db *postgres.DB) character.Repository {
	t.Helper()

	return pgtest.Repo(t, characterpgx.New, db.Pool())
}

func sessions(t *testing.T, db *postgres.DB) dbsession.Repository {
	t.Helper()

	return pgtest.Repo(t, sessionpgx.New, db.Pool())
}

func logins(t *testing.T, db *postgres.DB) loginstate.Repository {
	t.Helper()

	return pgtest.Repo(t, loginstatepgx.New, db.Pool())
}

func codes(t *testing.T, db *postgres.DB) authcode.Repository {
	t.Helper()

	return pgtest.Repo(t, authcodepgx.New, db.Pool())
}

func testHost(t *testing.T) *Host {
	t.Helper()
	h, err := NewHost(testPublicURL, testMCPPath, "http://127.0.0.1:8765/auth/callback")
	if err != nil {
		t.Fatal(err)
	}

	return h
}

func testSSO(t *testing.T) sso.Client {
	t.Helper()
	ctrl := gomock.NewController(t)
	m := mocks.NewMockSSOClient(ctrl)
	login, err := ssohttp.New(sso.Options{
		ClientID:    "test-eve-client",
		CallbackURL: "http://127.0.0.1/auth/callback",
		UserAgent:   "eve-mcp-test",
	}, nhttp.DefaultClient, mocks.QuietLogger(ctrl))
	if err != nil {
		t.Fatal(err)
	}
	m.EXPECT().PrepareLogin(gomock.Any()).DoAndReturn(login.PrepareLogin).AnyTimes()
	m.EXPECT().ExchangeCode(gomock.Any(), gomock.Any(), gomock.Any()).Return(&sso.CharacterToken{
		CharacterID: 1, CharacterName: janeDoe, RefreshToken: "rt",
	}, nil).AnyTimes()
	m.EXPECT().AccessToken(gomock.Any(), gomock.Any()).Return(&sso.CharacterToken{
		AccessToken: "at", RefreshToken: "rt",
	}, nil).AnyTimes()
	m.EXPECT().Revoke(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	m.EXPECT().ForgetAccess(gomock.Any()).AnyTimes()

	return m
}

func seedJaneDoe(t *testing.T, db *postgres.DB, characterID int64) {
	t.Helper()
	if err := characters(t, db).Upsert(t.Context(), character.Character{ID: characterID, Name: janeDoe, OwnerHash: "h"}); err != nil {
		t.Fatal(err)
	}
}

// signInMCP finishes a sign-in of the character whose grant at CCP carries the refresh token.
func signInMCP(t *testing.T, s *Server, characterID int64, refreshToken string) {
	t.Helper()
	if err := s.finishMCP(t.Context(), signedIn(&loginstate.Login{
		MCPClientID: "c", RedirectURI: redirect,
	}, grantedToken(int(characterID), altName, refreshToken, "h"))); err != nil {
		t.Fatal(err)
	}
}

func testServer(t *testing.T, db *postgres.DB) *Server {
	t.Helper()

	return testServerSSO(t, db, testSSO(t))
}

func grantedToken(id int, name, refresh, hash string) *sso.CharacterToken {
	return &sso.CharacterToken{
		CharacterID: id, CharacterName: name, RefreshToken: refresh, OwnerHash: hash,
		Scopes: write.RequestedScopes(),
	}
}

func testServerSSO(t *testing.T, db *postgres.DB, ssoClient sso.Client) *Server {
	t.Helper()

	return testServerOver(t, db, ssoClient, codes(t, db))
}

func testServerOver(t *testing.T, db *postgres.DB, ssoClient sso.Client, codeRepo authcode.Repository) *Server {
	t.Helper()
	logger := mocks.QuietLogger(gomock.NewController(t))
	pool := db.Pool()
	runtime, err := session.Open(session.Options{
		Characters: characters(t, db),
		Sessions:   sessions(t, db),
		Codes:      codeRepo,
		SSO:        ssoClient,
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error {
			return postgres.WithinTx(ctx, pool, fn)
		},
		Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(Options{
		Host: testHost(t), HMACKey: []byte(testHMACKey), LoopbackRedirects: true, Runtime: runtime,
		Clients: pgtest.Repo(t, oauthclientpgx.New, pool), Logins: logins(t, db), Codes: codeRepo,
		Sessions: sessions(t, db), SSO: ssoClient, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestFinishMCPUpsertsCharacter(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const charID int64 = 2112625428
	chars := characters(t, db)
	if err := chars.Upsert(ctx, character.Character{
		ID: charID, Name: janeDoe, OwnerHash: "h1",
	}); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, db)
	in := signedIn(&loginstate.Login{
		MCPClientID: "c", RedirectURI: redirect,
		MCPState: "mcp", CodeChallenge: "x",
	}, grantedToken(int(charID), janeDoe, newRT, "h1"))
	if err := s.finishMCP(ctx, in); err != nil {
		t.Fatal(err)
	}
	row, err := chars.Get(ctx, charID)
	if err != nil || !row.Live() || row.OwnerHash != "h1" {
		t.Fatalf("row %+v err %v", row, err)
	}
	parked, err := codes(t, db).Get(ctx, in.Code)
	if err != nil || parked.RefreshToken != newRT {
		t.Fatalf("parked grant %+v err %v", parked, err)
	}
}

func TestFinishMCPCreatesCharacter(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	s := testServer(t, db)
	const charID int64 = 42
	if err := s.finishMCP(context.Background(), signedIn(&loginstate.Login{
		MCPClientID: "c", RedirectURI: redirect,
	}, grantedToken(int(charID), "New", "rt", ""))); err != nil {
		t.Fatal(err)
	}
	row, err := characters(t, db).Get(context.Background(), charID)
	if err != nil || !row.Live() {
		t.Fatalf("row %+v err %v", row, err)
	}
}

func TestOwnerHashChangeReplacesIdentity(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const charID int64 = 2112625428
	chars := characters(t, db)
	if err := chars.Upsert(ctx, character.Character{
		ID: charID, Name: janeDoe, OwnerHash: "old-hash",
	}); err != nil {
		t.Fatal(err)
	}
	ccp := mocks.NewMockSSOClient(gomock.NewController(t))
	ccp.EXPECT().ForgetAccess("old-rt")
	s := testServerSSO(t, db, ccp)
	pred, err := sessions(t, db).Create(ctx, dbsession.Session{
		CharacterID: charID, RefreshToken: "old-rt", Scopes: write.RequestedScopes(),
		MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.finishMCP(ctx, signedIn(&loginstate.Login{
		MCPClientID: "c", RedirectURI: redirect,
	}, grantedToken(int(charID), janeDoe, newRT, "new-hash"))); err != nil {
		t.Fatal(err)
	}
	row, err := chars.Get(ctx, charID)
	if err != nil || row.OwnerHash != "new-hash" {
		t.Fatalf("row %+v err %v", row, err)
	}
	if _, err := sessions(t, db).LiveByID(ctx, pred.ID); err == nil {
		t.Fatal("old session must be revoked")
	}
}

func TestLogoutSoftDeleteThenRelogin(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const charID int64 = 99
	s := testServer(t, db)
	signInMCP(t, s, charID, "rt-1")
	if err := characters(t, db).Delete(ctx, charID); err != nil {
		t.Fatal(err)
	}
	row, err := characters(t, db).Get(ctx, charID)
	if err != nil || row.Live() {
		t.Fatalf("want soft-deleted, got %+v %v", row, err)
	}
	signInMCP(t, s, charID, "rt-2")
	row, err = characters(t, db).Get(ctx, charID)
	if err != nil || !row.Live() {
		t.Fatalf("want revived, got %+v %v", row, err)
	}
	created, err := sessions(t, db).Create(ctx, dbsession.Session{
		CharacterID: charID, RefreshToken: "rt-2", Scopes: write.RequestedScopes(),
		MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.IssueAccess(int(charID), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	access, err := s.VerifyAccess(ctx, tok)
	if err != nil || access.CharacterID != 99 || access.SessionID != created.ID {
		t.Fatalf("access %+v err %v", access, err)
	}
}

func TestConcurrentFinishMCP(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const charID int64 = 77
	s := testServer(t, db)
	errc := make(chan error, 2)
	for range 2 {
		go func() {
			errc <- s.finishMCP(ctx, signedIn(&loginstate.Login{
				MCPClientID: "c", RedirectURI: redirect,
			}, grantedToken(int(charID), janeDoe, "rt", "h")))
		}()
	}
	for range 2 {
		if err := <-errc; err != nil {
			t.Fatal(err)
		}
	}
	row, err := characters(t, db).Get(ctx, charID)
	if err != nil || !row.Live() {
		t.Fatalf("row %+v err %v", row, err)
	}
}

func TestShortGrantWritesNoCode(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	s := testServer(t, db)
	err := s.finishMCP(ctx, signedIn(&loginstate.Login{
		MCPClientID: "c", RedirectURI: redirect,
	}, &sso.CharacterToken{
		CharacterID: 88, CharacterName: janeDoe, RefreshToken: "rt",
		Scopes: []string{scopePublic},
	}))
	short, ok := errors.AsType[ShortGrantError](err)
	if !ok {
		t.Fatalf("err %v", err)
	}
	if len(short.Missing) == 0 {
		t.Fatal("missing scopes empty")
	}
	var count int
	if err := db.Pool().QueryRow(ctx, countCodesSQL).Scan(&count); err != nil || count != 0 {
		t.Fatalf("auth_codes %d err %v", count, err)
	}
	if _, err := characters(t, db).Get(ctx, 88); err == nil {
		t.Fatal("short grant must not upsert a character")
	}
}
