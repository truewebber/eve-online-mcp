package oauth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
)

const (
	pkceVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	pkceChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

	liveRefreshTokenSQL = `SELECT refresh_token FROM sessions WHERE character_id = $1 AND revoked_at IS NULL`
	liveSessionIDSQL    = `SELECT id FROM sessions WHERE character_id = $1 AND revoked_at IS NULL`
	ageValidTilSQL      = `UPDATE sessions SET valid_til = now() - interval '1 day' WHERE id = $1`
	countCodesSQL       = `SELECT count(*) FROM auth_codes`
)

func exchangeOK(t *testing.T, s *Server, db *postgres.DB, characterID int64, code, refresh string) Access {
	t.Helper()
	ctx := context.Background()
	if err := codes(t, db).Put(ctx, authcode.Code{
		Value: code, CharacterID: characterID, RefreshToken: refresh,
		Scopes: []string{scopePublic}, MCPClientID: "c",
		RedirectURI: redirect, CodeChallenge: pkceChallenge,
		ExpiresAt: time.Now().Add(2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	tokens, err := s.Exchange(ctx, CodeExchange{Code: code, Verifier: pkceVerifier, RedirectURI: redirect})
	if err != nil {
		t.Fatalf("exchange %s: %v", code, err)
	}
	access, err := s.parseAccess(tokens.Access)
	if err != nil {
		t.Fatalf("access token of %s: %v", code, err)
	}

	return access
}

func TestConcurrentExchangesReplace(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 501
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	s := testServerSSO(t, db, ssoNotExpectingRevoke(t))

	var wg sync.WaitGroup
	errc := make(chan error, 2)
	for _, spec := range []struct{ code, rt string }{
		{"ex-a", "rt-a"},
		{"ex-b", "rt-b"},
	} {
		wg.Go(func() {
			if err := codes(t, db).Put(ctx, authcode.Code{
				Value: spec.code, CharacterID: characterID, RefreshToken: spec.rt,
				Scopes: []string{scopePublic}, MCPClientID: "c",
				RedirectURI: redirect, CodeChallenge: pkceChallenge,
				ExpiresAt: time.Now().Add(2 * time.Minute),
			}); err != nil {
				errc <- err

				return
			}
			_, err := s.Exchange(ctx, CodeExchange{Code: spec.code, Verifier: pkceVerifier, RedirectURI: redirect})
			errc <- err
		})
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			t.Fatal(err)
		}
	}
	live, err := sessions(t, db).LiveByID(ctx, liveSID(t, db, characterID))
	if err != nil {
		t.Fatal(err)
	}
	if live.RefreshToken != "rt-a" && live.RefreshToken != "rt-b" {
		t.Fatalf("live grant %q", live.RefreshToken)
	}
}

func TestRevokedSIDIsUnauthorized(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 502
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, db)
	ref := exchangeOK(t, s, db, characterID, "kick", "rt-kick")
	raw, err := s.IssueAccess(ref.CharacterID, ref.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sessions(t, db).Revoke(ctx, ref.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAccess(ctx, raw); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("after the revoke: %v", err)
	}
	if _, err := s.Attach(ctx, ref); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("attach after the revoke: %v", err)
	}
}

func TestExpiredUnrevokedDoesNotBlockSignIn(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 503
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	old, err := sessions(t, db).Create(ctx, dbsession.Session{
		CharacterID: characterID, RefreshToken: "old-rt", Scopes: []string{},
		MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool().Exec(ctx, ageValidTilSQL, old.ID); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, db)
	ref := exchangeOK(t, s, db, characterID, "day31", "new-rt")
	if ref.SessionID == old.ID {
		t.Fatal("new sign-in reused expired sid")
	}
	live, err := sessions(t, db).LiveByID(ctx, ref.SessionID)
	if err != nil || live.RefreshToken != "new-rt" {
		t.Fatalf("live %+v err %v", live, err)
	}
}

func TestRuntimeRebuildsGrantOnNewSID(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 504
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, db)
	a := exchangeOK(t, s, db, characterID, "sid-a", "rt-a")
	runtimeA := s.sessionFor(int(characterID), a.SessionID)
	if runtimeA.SessionID != a.SessionID {
		t.Fatalf("sid %d", runtimeA.SessionID)
	}
	b := exchangeOK(t, s, db, characterID, "sid-b", "rt-b")
	runtimeB := s.sessionFor(int(characterID), b.SessionID)
	if runtimeB.SessionID != b.SessionID {
		t.Fatalf("rebuilt sid %d want %d", runtimeB.SessionID, b.SessionID)
	}
	if runtimeA.SessionID != b.SessionID {
		t.Fatal("cached runtime must rebuild in place")
	}
}

func ssoNotExpectingRevoke(t *testing.T) *mocks.MockSSOClient {
	t.Helper()
	m := mocks.NewMockSSOClient(gomock.NewController(t))
	m.EXPECT().PrepareLogin(gomock.Any()).Return(&sso.PreparedLogin{}, nil).AnyTimes()
	m.EXPECT().AccessToken(gomock.Any(), gomock.Any()).Return(&sso.CharacterToken{AccessToken: "at"}, nil).AnyTimes()
	m.EXPECT().ForgetAccess(gomock.Any()).AnyTimes()

	return m
}

func TestAReplacedGrantIsForgottenAfterTheCommitAndNotRevokedAtCCP(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 505
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	m := mocks.NewMockSSOClient(gomock.NewController(t))
	m.EXPECT().ForgetAccess("rt-first").Do(func(string) {
		var live string
		if err := db.Pool().QueryRow(ctx, liveRefreshTokenSQL, characterID).Scan(&live); err != nil || live != "rt-second" {
			t.Errorf("forgotten before the commit: live %q err %v", live, err)
		}
	})
	s := testServerSSO(t, db, m)
	pred := exchangeOK(t, s, db, characterID, "first", "rt-first")
	exchangeOK(t, s, db, characterID, "second", "rt-second")
	if _, err := sessions(t, db).LiveByID(ctx, pred.SessionID); err == nil {
		t.Fatal("the predecessor is still live")
	}
}

func TestScopeDriftRevokesThen401(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 507
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	row, err := sessions(t, db).Create(ctx, dbsession.Session{
		CharacterID: characterID, RefreshToken: "rt", Scopes: []string{scopePublic},
		MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	s := testServer(t, db)
	tok, err := s.IssueAccess(int(characterID), row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAccess(ctx, tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("short stored scopes: %v", err)
	}
	if _, err := sessions(t, db).LiveByID(ctx, row.ID); err == nil {
		t.Fatal("short stored scopes must revoke")
	}
	if _, err := s.VerifyAccess(ctx, tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked sid: %v", err)
	}
}

func liveSID(t *testing.T, db *postgres.DB, characterID int64) int64 {
	t.Helper()
	var id int64
	err := db.Pool().QueryRow(context.Background(), liveSessionIDSQL, characterID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	return id
}
