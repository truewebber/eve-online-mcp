package httpsvc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	// RFC 7636 appendix B.
	rfcVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	rfcChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

	tokenCharacterID int64 = 2112625428
	tokenSessionID   int64 = 41
	contentForm            = "application/x-www-form-urlencoded"
	parkedCode             = "parked"
)

type tokenDesk struct {
	mux      *http.ServeMux
	codes    *mocks.MockAuthcodeRepository
	clients  *mocks.MockOauthclientRepository
	sessions *mocks.MockSessionRepository
}

func openTokenDesk(t *testing.T) tokenDesk {
	t.Helper()
	ctrl := gomock.NewController(t)
	desk := tokenDesk{
		mux: http.NewServeMux(), codes: mocks.NewMockAuthcodeRepository(ctrl),
		clients: mocks.NewMockOauthclientRepository(ctrl), sessions: mocks.NewMockSessionRepository(ctrl),
	}
	api := apiOver(t, apiParts{
		publicURL: issuer, logger: mocks.QuietLogger(ctrl), logins: mocks.NewMockLoginstateRepository(ctrl),
		sso: mocks.NewMockSSOClient(ctrl), chars: mocks.NewMockCharacterRepository(ctrl),
		codes: desk.codes, clients: desk.clients, sessions: desk.sessions, loopback: true,
	})
	mountPublic(api, desk.mux)
	api.MountMCP(desk.mux, "test")

	return desk
}

func (d tokenDesk) post(t *testing.T, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)

	return rec
}

func (d tokenDesk) mcp(t *testing.T, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", contentJSON)
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)

	return rec
}

func codeGrant(code string) string {
	return url.Values{
		paramGrantType: {grantAuthCode}, paramCode: {code},
		paramCodeVerifier: {rfcVerifier}, paramRedirectURI: {clientCallback},
	}.Encode()
}

type tokenRefusal struct {
	name, path, contentType, body string
	stub                          func(tokenDesk)
	status                        int
	code                          string
}

func tokenRefusals() []tokenRefusal {
	return []tokenRefusal{
		{
			name: "a grant type it does not serve", path: exchangeEndpoint, contentType: contentForm,
			body: "grant_type=password", status: http.StatusBadRequest, code: codeUnsupported,
		},
		{
			name: "a code it never issued", path: exchangeEndpoint, contentType: contentForm, body: codeGrant("unknown"),
			stub: func(d tokenDesk) {
				d.codes.EXPECT().Get(gomock.Any(), "unknown").Return(nil, authcode.ErrNotFound)
			},
			status: http.StatusBadRequest, code: codeInvalidGrant,
		},
		{
			name: "a refresh token it did not sign", path: exchangeEndpoint, contentType: contentForm,
			body:   url.Values{paramGrantType: {grantRefresh}, grantRefresh: {"not-a-token"}}.Encode(),
			status: http.StatusBadRequest, code: codeInvalidGrant,
		},
		{
			name: "a store that is down", path: exchangeEndpoint, contentType: contentForm, body: codeGrant(parkedCode),
			stub: func(d tokenDesk) {
				d.codes.EXPECT().Get(gomock.Any(), parkedCode).Return(nil, errDialRefused)
			},
			status: http.StatusInternalServerError, code: codeServerError,
		},
		{
			name: "a registration that is not JSON", path: "/oauth/register", contentType: contentJSON, body: "{",
			status: http.StatusBadRequest, code: codeInvalidMetadata,
		},
	}
}

func TestTokenEndpointRefusesWithACodeAndNoDescription(t *testing.T) {
	t.Parallel()
	for _, tc := range tokenRefusals() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			desk := openTokenDesk(t)
			if tc.stub != nil {
				tc.stub(desk)
			}
			rec := desk.post(t, tc.path, tc.contentType, tc.body)
			if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != `{"error":"`+tc.code+`"}` {
				t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

type issuedTokens struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	Type      string `json:"token_type"`
	ExpiresIn int    `json:"expires_in"`
	Scope     string `json:"scope"`
}

// redeem exchanges a parked code for tokens; live is the session the exchange opens.
func (d tokenDesk) redeem(t *testing.T, live *dbsession.Session) issuedTokens {
	t.Helper()
	d.codes.EXPECT().Get(gomock.Any(), parkedCode).Return(&authcode.Code{
		Value: parkedCode, CharacterID: live.CharacterID, RefreshToken: live.RefreshToken, Scopes: live.Scopes,
		MCPClientID: testClientID, RedirectURI: clientCallback, CodeChallenge: rfcChallenge,
	}, nil)
	d.clients.EXPECT().Get(gomock.Any(), testClientID).Return(&oauthclient.Client{ID: testClientID, Name: cursorName}, nil)
	d.codes.EXPECT().Take(gomock.Any(), parkedCode).Return(&authcode.Code{}, nil)
	d.sessions.EXPECT().RevokeAllForCharacter(gomock.Any(), live.CharacterID).Return(dbsession.Revoked{}, nil)
	d.sessions.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ any, s dbsession.Session) (*dbsession.Session, error) {
			if s.ClientName != cursorName || s.IP != "192.0.2.1" || s.RefreshToken != live.RefreshToken {
				t.Errorf("session %+v", s)
			}

			return live, nil
		})
	rec := d.post(t, exchangeEndpoint, contentForm, codeGrant(parkedCode))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("answer %d, Cache-Control %q, body %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	var tokens issuedTokens
	if err := json.Unmarshal(rec.Body.Bytes(), &tokens); err != nil {
		t.Fatal(err)
	}

	return tokens
}

func TestACodeBecomesTokensThatOpenTheMCPEndpointUntilTheSessionIsRevoked(t *testing.T) {
	t.Parallel()
	desk := openTokenDesk(t)
	live := &dbsession.Session{
		ID: tokenSessionID, CharacterID: tokenCharacterID, RefreshToken: "eve-refresh",
		Scopes: write.RequestedScopes(), ValidTil: time.Now().Add(30 * 24 * time.Hour),
	}
	tokens := desk.redeem(t, live)
	if tokens.Access == "" || tokens.Refresh == "" {
		t.Fatalf("tokens %+v", tokens)
	}
	if tokens.Type != "Bearer" || tokens.ExpiresIn != 3600 || tokens.Scope != "eve" {
		t.Fatalf("tokens %+v", tokens)
	}

	found := desk.sessions.EXPECT().LiveByID(gomock.Any(), tokenSessionID).Return(live, nil).Times(3)
	if rec := desk.mcp(t, tokens.Access); rec.Code != http.StatusOK {
		t.Fatalf("with the access token: %d %s", rec.Code, rec.Body.String())
	}
	refreshed := desk.post(t, exchangeEndpoint, contentForm,
		url.Values{paramGrantType: {grantRefresh}, grantRefresh: {tokens.Refresh}}.Encode())
	if refreshed.Code != http.StatusOK || !strings.Contains(refreshed.Body.String(), `"access_token"`) {
		t.Fatalf("refresh: %d %s", refreshed.Code, refreshed.Body.String())
	}

	// The bearer check finds the session live; it is revoked before the call is attached to it.
	racing := desk.sessions.EXPECT().LiveByID(gomock.Any(), tokenSessionID).Return(live, nil).After(found)
	desk.sessions.EXPECT().LiveByID(gomock.Any(), tokenSessionID).Return(nil, dbsession.ErrNotFound).AnyTimes().After(racing)
	if rec := desk.mcp(t, tokens.Access); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked between the bearer check and the call: %d %s", rec.Code, rec.Body.String())
	}
	rec := desk.mcp(t, tokens.Access)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource") {
		t.Fatalf("after the revoke: %d, WWW-Authenticate %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if rec := desk.mcp(t, "not-a-token"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("with a token it did not sign: %d", rec.Code)
	}
}

func TestMetadataNamesTheEndpointsAndHasNoJWKS(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	var doc map[string]any
	body := s.get(t, "/.well-known/oauth-authorization-server", nil).Body.Bytes()
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	if v, ok := doc["jwks_uri"]; ok {
		t.Fatalf("jwks_uri %q: tokens are opaque, there is no JWKS to point at", v)
	}
	for field, want := range map[string]string{
		"authorization_endpoint": issuer + "/oauth/authorize",
		"token_endpoint":         issuer + exchangeEndpoint,
		"registration_endpoint":  issuer + "/oauth/register",
	} {
		if doc[field] != want {
			t.Fatalf("%s is %v, want %s", field, doc[field], want)
		}
	}
	var resource struct {
		Resource string `json:"resource"`
	}
	if err := json.Unmarshal(s.get(t, "/.well-known/oauth-protected-resource", nil).Body.Bytes(), &resource); err != nil {
		t.Fatal(err)
	}
	if resource.Resource != issuer+"/mcp" {
		t.Fatalf("resource %q", resource.Resource)
	}
}
