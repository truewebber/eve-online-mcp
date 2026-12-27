package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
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

func postToken(ctx context.Context, s *Server, vals url.Values) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/oauth/token", strings.NewReader(vals.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.ServeToken(rec, req)

	return rec
}

func tokenPayload(t *testing.T, payload map[string]any) string {
	t.Helper()
	raw, ok := payload["access_token"].(string)
	if !ok || raw == "" {
		t.Fatalf("access_token %+v", payload)
	}

	return raw
}

func exchangeOK(t *testing.T, s *Server, db *postgres.DB, characterID int64, code, refresh string) map[string]any {
	t.Helper()
	ctx := context.Background()
	if err := codes(db).Put(ctx, authcode.Code{
		Value: code, CharacterID: characterID, RefreshToken: refresh,
		Scopes: []string{scopePublic}, MCPClientID: "c",
		RedirectURI: redirect, CodeChallenge: pkceChallenge,
		ExpiresAt: time.Now().Add(2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	rec := postToken(ctx, s, url.Values{
		paramGrantType:    {grantAuthCode},
		paramCode:         {code},
		paramCodeVerifier: {pkceVerifier},
		paramRedirectURI:  {redirect},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("exchange %s: %d %s", code, rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}

	return payload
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
	errc := make(chan int, 2)
	for i, spec := range []struct{ code, rt string }{
		{"ex-a", "rt-a"},
		{"ex-b", "rt-b"},
	} {
		wg.Add(1)
		go func(code, rt string) {
			defer wg.Done()
			if err := codes(db).Put(ctx, authcode.Code{
				Value: code, CharacterID: characterID, RefreshToken: rt,
				Scopes: []string{scopePublic}, MCPClientID: "c",
				RedirectURI: redirect, CodeChallenge: pkceChallenge,
				ExpiresAt: time.Now().Add(2 * time.Minute),
			}); err != nil {
				errc <- 0

				return
			}
			rec := postToken(ctx, s, url.Values{
				paramGrantType:    {grantAuthCode},
				paramCode:         {code},
				paramCodeVerifier: {pkceVerifier},
				paramRedirectURI:  {redirect},
			})
			errc <- rec.Code
		}(spec.code, spec.rt)
		_ = i
	}
	wg.Wait()
	close(errc)
	for code := range errc {
		if code != http.StatusOK && code != 0 {
			t.Fatalf("status %d", code)
		}
		if code == 0 {
			t.Fatal("put failed")
		}
	}
	live, err := s.runtime.Sessions.LiveByID(ctx, liveSID(t, db, characterID))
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
	payload := exchangeOK(t, s, db, characterID, "kick", "rt-kick")
	raw := tokenPayload(t, payload)
	access1, err := s.verifyAccess(raw)
	info, ref := access1.info, access1.ref
	if err != nil || info == nil {
		t.Fatalf("verify %v", err)
	}
	if _, err := s.runtime.Sessions.Revoke(ctx, ref.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAccess(ctx, raw, nil); err == nil {
		t.Fatal("want 401 after revoke")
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
	payload := exchangeOK(t, s, db, characterID, "day31", "new-rt")
	access2, err := s.verifyAccess(tokenPayload(t, payload))
	ref := access2.ref
	if err != nil {
		t.Fatal(err)
	}
	if ref.SessionID == old.ID {
		t.Fatal("new sign-in reused expired sid")
	}
	live, err := s.runtime.Sessions.LiveByID(ctx, ref.SessionID)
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
	first := exchangeOK(t, s, db, characterID, "sid-a", "rt-a")
	access3, err := s.verifyAccess(tokenPayload(t, first))
	a := access3.ref
	if err != nil {
		t.Fatal(err)
	}
	runtimeA := s.SessionFor(int(characterID), a.SessionID)
	if runtimeA.SessionID != a.SessionID {
		t.Fatalf("sid %d", runtimeA.SessionID)
	}
	second := exchangeOK(t, s, db, characterID, "sid-b", "rt-b")
	access4, err := s.verifyAccess(tokenPayload(t, second))
	b := access4.ref
	if err != nil {
		t.Fatal(err)
	}
	runtimeB := s.SessionFor(int(characterID), b.SessionID)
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
	first := exchangeOK(t, s, db, characterID, "first", "rt-first")
	access5, err := s.verifyAccess(tokenPayload(t, first))
	pred := access5.ref
	if err != nil {
		t.Fatal(err)
	}
	exchangeOK(t, s, db, characterID, "second", "rt-second")
	if _, err := s.runtime.Sessions.LiveByID(ctx, pred.SessionID); err == nil {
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
	if _, err := s.VerifyAccess(ctx, tok, nil); err == nil {
		t.Fatal("short stored scopes must 401")
	}
	if _, err := s.runtime.Sessions.LiveByID(ctx, row.ID); err == nil {
		t.Fatal("short stored scopes must revoke")
	}
	if _, err := s.VerifyAccess(ctx, tok, nil); err == nil {
		t.Fatal("revoked sid must stay 401")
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
