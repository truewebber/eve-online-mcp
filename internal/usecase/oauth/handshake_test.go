package oauth

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
)

func TestOpenHMACTooShort(t *testing.T) {
	t.Parallel()
	_, err := Open(Options{Host: testHost(t), HMACKey: make([]byte, 16)})
	if !errors.Is(err, ErrHMACTooShort) {
		t.Fatalf("got %v", err)
	}
}

func TestHMACStableAcrossOpen(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	s1 := testServer(t, db)
	s2 := testServer(t, db)
	const characterID int64 = 2112625428
	if err := characters(t, db).Upsert(context.Background(), character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	row, err := sessions(t, db).Create(context.Background(), dbsession.Session{
		CharacterID: characterID, RefreshToken: "rt", Scopes: []string{},
		MCPClientID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s1.issueAccess(int(characterID), row.ID)
	if err != nil {
		t.Fatal(err)
	}
	access, err := s2.parseAccess(tok)
	if err != nil || access.CharacterID != int(characterID) || access.SessionID != row.ID {
		t.Fatalf("cross-process jwt: %+v err %v", access, err)
	}
}

func TestATokenSignedWithAnotherKeyIsRefused(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	other := openMocked(t)
	other.server.hmacKey = []byte("ffffffffffffffffffffffffffffffff")
	tok, err := other.server.issueAccess(7, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.server.VerifyAccess(t.Context(), tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("got %v", err)
	}
	if _, err := m.server.VerifyAccess(t.Context(), "not-a-token"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("got %v", err)
	}
}

func TestAuthorizePersistsMCPLoginState(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	s := testServer(t, db)
	to, err := s.Authorize(t.Context(), AuthorizeRequest{
		ClientID: "mcp-client", RedirectURI: redirect, State: mcpState, CodeChallenge: pkceChallenge,
	})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := url.Parse(to)
	if err != nil {
		t.Fatal(err)
	}
	eveState := loc.Query().Get("state")
	if loc.Host != "login.eveonline.com" || eveState == "" {
		t.Fatalf("location %s", loc)
	}
	st, err := logins(t, db).Get(context.Background(), eveState)
	if err != nil {
		t.Fatal(err)
	}
	if st.MCPClientID != "mcp-client" ||
		st.RedirectURI != redirect || st.MCPState != mcpState ||
		st.CodeChallenge != pkceChallenge || st.PKCEVerifier == "" {
		t.Fatalf("login state %+v", st)
	}
}

func TestCompleteCallbackUnknownState(t *testing.T) {
	t.Parallel()
	s := testServer(t, openDB(t))
	_, err := s.CompleteCallback(context.Background(), "code", "missing")
	if !errors.Is(err, ErrUnknownLogin) {
		t.Fatalf("got %v", err)
	}
}

func TestARefusedCallbackAnswersWhoseItWasOnce(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	if _, err := m.server.RefuseCallback(t.Context(), ""); !errors.Is(err, ErrUnknownLogin) {
		t.Fatalf("no state: %v", err)
	}
	db := openDB(t)
	s := testServer(t, db)
	to, err := s.Authorize(t.Context(), AuthorizeRequest{ClientID: "c", RedirectURI: redirect, State: mcpState})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := url.Parse(to)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := s.RefuseCallback(t.Context(), loc.Query().Get("state"))
	if err != nil || pending.RedirectURI != redirect || pending.State != mcpState {
		t.Fatalf("pending %+v err %v", pending, err)
	}
	if _, err := s.RefuseCallback(t.Context(), loc.Query().Get("state")); !errors.Is(err, ErrUnknownLogin) {
		t.Fatalf("second look: %v", err)
	}
}

type exchangeCase struct {
	name  string
	setup func(t *testing.T) CodeExchange
	// refused: the exchange answers ErrInvalidGrant.
	refused bool
}

func TestExchangeAuthCodeAgainstStore(t *testing.T) { //nolint:tparallel // subtests share the parent's store lock
	t.Parallel()
	db := openDB(t)
	ctx := context.Background()
	const characterID int64 = 2112625428
	if err := characters(t, db).Upsert(ctx, character.Character{
		ID: characterID, Name: janeDoe, OwnerHash: "h",
	}); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, db)
	put := func(t *testing.T, code string, expires time.Time) {
		t.Helper()
		err := codes(t, db).Put(ctx, authcode.Code{
			Value: code, CharacterID: characterID, RefreshToken: "parked-rt",
			Scopes: []string{scopePublic}, MCPClientID: "c",
			RedirectURI: redirect, CodeChallenge: pkceChallenge, ExpiresAt: expires,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range exchangeCases(s, put) {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := s.Exchange(ctx, tc.setup(t))
			if tc.refused {
				if !errors.Is(err, ErrInvalidGrant) || tokens != (Tokens{}) {
					t.Fatalf("tokens %+v err %v", tokens, err)
				}

				return
			}
			if err != nil {
				t.Fatal(err)
			}
			access, err := s.parseAccess(tokens.Access)
			if err != nil || access.CharacterID != int(characterID) || access.SessionID == 0 {
				t.Fatalf("access %+v err %v", access, err)
			}
			checkRefresh(ctx, t, exchanged{server: s, tokens: tokens, access: access})
		})
	}
}

type exchanged struct {
	server *Server
	tokens Tokens
	access Access
}

// checkRefresh: only the refresh token of this session's character gives new tokens.
func checkRefresh(ctx context.Context, t *testing.T, in exchanged) {
	t.Helper()
	s, tokens, access := in.server, in.tokens, in.access
	again, err := s.Refresh(ctx, tokens.Refresh)
	if err != nil || again.Access == "" || again.Refresh == "" {
		t.Fatalf("refresh %+v err %v", again, err)
	}
	if _, err := s.Refresh(ctx, tokens.Access); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("an access token refreshed: %v", err)
	}
	if _, err := s.VerifyAccess(ctx, tokens.Refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("a refresh token opened the MCP endpoint: %v", err)
	}
	foreign, err := s.issueRefresh(access.CharacterID+1, access.SessionID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, foreign); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("a refresh token of another character refreshed this session: %v", err)
	}
}

func exchangeCases(s *Server, put func(*testing.T, string, time.Time)) []exchangeCase {
	parked := func(name, code, verifier, redirectURI string, expires time.Duration, refused bool) exchangeCase {
		return exchangeCase{
			name: name, refused: refused,
			setup: func(t *testing.T) CodeExchange {
				t.Helper()
				put(t, code, time.Now().Add(expires))

				return CodeExchange{Code: code, Verifier: verifier, RedirectURI: redirectURI}
			},
		}
	}

	return []exchangeCase{
		parked("good pkce", "good", pkceVerifier, redirect, 2*time.Minute, false),
		parked("no redirect_uri sent", "no-r", pkceVerifier, "", 2*time.Minute, false),
		parked("bad verifier", "bad-v", "nope", redirect, 2*time.Minute, true),
		parked("wrong redirect", "bad-r", pkceVerifier, "http://localhost:9/other", 2*time.Minute, true),
		parked("expired", "old", pkceVerifier, redirect, -time.Minute, true),
		{
			name: "a code never issued", refused: true,
			setup: func(*testing.T) CodeExchange {
				return CodeExchange{Code: "never", Verifier: pkceVerifier, RedirectURI: redirect}
			},
		},
		{
			name: "replay after take", refused: true,
			setup: func(t *testing.T) CodeExchange {
				t.Helper()
				put(t, "once", time.Now().Add(2*time.Minute))
				in := CodeExchange{Code: "once", Verifier: pkceVerifier, RedirectURI: redirect}
				if _, err := s.Exchange(t.Context(), in); err != nil {
					t.Fatalf("first take: %v", err)
				}

				return in
			},
		},
	}
}
