package httpsvc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	issuer           = "https://eve-mcp.example"
	clientCallback   = "http://127.0.0.1:3118/callback"
	clientState      = "client-state-1"
	eveState         = "eve-state-1"
	testClientID     = "client-1"
	testChallenge    = "challenge"
	cursorName       = "Cursor"
	exchangeEndpoint = "/oauth/token"
	authorizePath    = "/oauth/authorize"
	eveCode          = "eve-code-1"
	eveVerifier      = "eve-verifier-1"
	mailScope        = "esi-mail.send_mail.v1"
	ccpDescription   = "The resource owner denied the request <b>now</b>"

	qCode, qState, qIss, qError = "code", "state", "iss", "error"
	accessDenied                = "access_denied"
	serverError                 = "server_error"
)

type signIn struct {
	mux     *http.ServeMux
	logins  *mocks.MockLoginstateRepository
	sso     *mocks.MockSSOClient
	chars   *mocks.MockCharacterRepository
	codes   *mocks.MockAuthcodeRepository
	clients *mocks.MockOauthclientRepository
	record  loginstate.Login
}

func startSignIn(t *testing.T, extra ...string) *signIn {
	t.Helper()

	return startSignInLogging(t, mocks.QuietLogger(gomock.NewController(t)), extra...)
}

func startSignInLogging(t *testing.T, logger *mocks.MockLogger, extra ...string) *signIn {
	t.Helper()
	ctrl := gomock.NewController(t)
	s := &signIn{
		logins: mocks.NewMockLoginstateRepository(ctrl), sso: mocks.NewMockSSOClient(ctrl),
		chars: mocks.NewMockCharacterRepository(ctrl), codes: mocks.NewMockAuthcodeRepository(ctrl),
		clients: mocks.NewMockOauthclientRepository(ctrl),
		record: loginstate.Login{
			State: eveState, PKCEVerifier: eveVerifier, MCPClientID: testClientID,
			RedirectURI: clientCallback, MCPState: clientState, CodeChallenge: testChallenge,
		},
	}
	s.mux = http.NewServeMux()
	mountPublic(apiOver(t, apiParts{
		publicURL: issuer, logger: logger, logins: s.logins, sso: s.sso, chars: s.chars, codes: s.codes, clients: s.clients,
		extra: extra, loopback: true,
	}), s.mux)

	return s
}

func (s *signIn) recordFound() {
	first := s.logins.EXPECT().Take(gomock.Any(), eveState).Return(&s.record, nil)
	s.logins.EXPECT().Take(gomock.Any(), eveState).Return(nil, loginstate.ErrNotFound).AnyTimes().After(first)
}

func (s *signIn) ccpReturnsCode(token *sso.CharacterToken, err error) {
	s.sso.EXPECT().ExchangeCode(gomock.Any(), eveCode, eveVerifier).Return(token, err)
}

func (s *signIn) characterIsNew() {
	s.chars.EXPECT().Get(gomock.Any(), int64(1)).Return(nil, character.ErrNotFound)
	s.chars.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil)
}

func pilot(scopes []string) *sso.CharacterToken {
	return &sso.CharacterToken{CharacterID: 1, CharacterName: pilotName, OwnerHash: "h", RefreshToken: "rt", Scopes: scopes}
}

func (s *signIn) get(t *testing.T, path string, query url.Values) *httptest.ResponseRecorder {
	t.Helper()
	target := url.URL{Path: path, RawQuery: query.Encode()}
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target.String(), nil))

	return rec
}

func (s *signIn) callback(t *testing.T, query url.Values) *httptest.ResponseRecorder {
	t.Helper()

	return s.get(t, "/auth/callback", query)
}

func sentToClient(t *testing.T, rec *httptest.ResponseRecorder) url.Values {
	t.Helper()

	return sentTo(t, rec, clientCallback)
}

func sentTo(t *testing.T, rec *httptest.ResponseRecorder, callback string) url.Values {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if got := loc.Scheme + "://" + loc.Host + loc.Path; got != callback {
		t.Fatalf("redirected to %s", got)
	}

	return loc.Query()
}

func wantQuery(t *testing.T, got url.Values, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("query %v, want exactly %v", got, want)
	}
	for key, value := range want {
		if values := got[key]; len(values) != 1 || values[0] != value {
			t.Fatalf("%s is %v, want %q (query %v)", key, values, value, got)
		}
	}
}

func wantPage(t *testing.T, rec *httptest.ResponseRecorder, title string, status int) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String(), "<h1>"+title+"</h1>") {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("Location %s", loc)
	}
}

func TestMetadataAnnouncesIssuerIdentification(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	var meta struct {
		Issuer    string `json:"issuer"`
		Supported bool   `json:"authorization_response_iss_parameter_supported"`
	}
	if err := json.Unmarshal(s.get(t, "/.well-known/oauth-authorization-server", nil).Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if !meta.Supported || meta.Issuer != issuer {
		t.Fatalf("%+v", meta)
	}
	var resource struct {
		Servers []string `json:"authorization_servers"`
	}
	if err := json.Unmarshal(s.get(t, "/.well-known/oauth-protected-resource", nil).Body.Bytes(), &resource); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resource.Servers, []string{issuer}) {
		t.Fatalf("authorization_servers %v", resource.Servers)
	}
}

func TestSuccessfulSignInReturnsTheIssuerWithTheCode(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	s.recordFound()
	s.ccpReturnsCode(pilot(write.RequestedScopes()), nil)
	s.characterIsNew()
	s.codes.EXPECT().Put(gomock.Any(), gomock.Any()).Return(nil)
	got := sentToClient(t, s.callback(t, url.Values{qCode: {eveCode}, qState: {eveState}}))
	if got.Get(qCode) == "" || got.Get(qCode) == eveCode {
		t.Fatalf("code %q", got.Get(qCode))
	}
	wantQuery(t, got, map[string]string{qCode: got.Get(qCode), qState: clientState, qIss: issuer})
}

func TestRedirectURIWithItsOwnQueryKeepsIt(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	s.record.RedirectURI = clientCallback + "?tab=7&iss=https://other.example"
	s.recordFound()
	s.ccpReturnsCode(pilot(write.RequestedScopes()), nil)
	s.characterIsNew()
	s.codes.EXPECT().Put(gomock.Any(), gomock.Any()).Return(nil)
	got := sentToClient(t, s.callback(t, url.Values{qCode: {eveCode}, qState: {eveState}}))
	wantQuery(t, got, map[string]string{"tab": "7", qCode: got.Get(qCode), qState: clientState, qIss: issuer})
}

func TestSignInRefusedAtEVEIsReportedToTheClient(t *testing.T) {
	t.Parallel()
	logger := mocks.NewMockLogger(gomock.NewController(t))
	logger.EXPECT().Info("http: callback", "err", gomock.Any(), "title", titleRefused,
		qError, accessDenied, "error_description", ccpDescription)
	s := startSignInLogging(t, logger)
	s.recordFound()
	rec := s.callback(t, url.Values{qError: {accessDenied}, "error_description": {ccpDescription}, qState: {eveState}})
	wantQuery(t, sentToClient(t, rec), map[string]string{qError: accessDenied, qState: clientState, qIss: issuer})
	if strings.Contains(rec.Header().Get("Location")+rec.Body.String(), "resource owner") {
		t.Fatalf("CCP's text in the response: %s %s", rec.Header().Get("Location"), rec.Body.String())
	}
}

func TestAnotherCCPErrorIsAServerError(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	s.recordFound()
	rec := s.callback(t, url.Values{qError: {"invalid_scope"}, qState: {eveState}})
	wantQuery(t, sentToClient(t, rec), map[string]string{qError: serverError, qState: clientState, qIss: issuer})
}

func TestTheSameFailedCallbackOpenedTwiceIsAPage(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	s.recordFound()
	refused := url.Values{qError: {accessDenied}, qState: {eveState}}
	sentToClient(t, s.callback(t, refused))
	wantPage(t, s.callback(t, refused), titleRefused, http.StatusBadRequest)
}

func TestSignInThatFailsAfterCCPReturnedACodeIsReportedToTheClient(t *testing.T) {
	t.Parallel()
	withoutMail := slices.DeleteFunc(write.RequestedScopes(), func(scope string) bool { return scope == mailScope })
	cases := []struct {
		name    string
		failure func(s *signIn)
		want    string
	}{
		{"CCP rejects the code as invalid_grant", func(s *signIn) { s.ccpReturnsCode(nil, sso.ErrInvalidGrant) }, accessDenied},
		{"CCP's token fails validation", func(s *signIn) { s.ccpReturnsCode(nil, sso.Err(errCCPBody.Error())) }, accessDenied},
		{"the EVE grant lacks " + mailScope, func(s *signIn) { s.ccpReturnsCode(pilot(withoutMail), nil) }, accessDenied},
		{"the store fails while saving the authorization code", func(s *signIn) {
			s.ccpReturnsCode(pilot(write.RequestedScopes()), nil)
			s.characterIsNew()
			s.codes.EXPECT().Put(gomock.Any(), gomock.Any()).Return(errDialRefused)
		}, "temporarily_unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := startSignIn(t)
			s.recordFound()
			tc.failure(s)
			rec := s.callback(t, url.Values{qCode: {eveCode}, qState: {eveState}})
			wantQuery(t, sentToClient(t, rec), map[string]string{qError: tc.want, qState: clientState, qIss: issuer})
			leaked := []string{errCCPBody.Error(), "connection refused", mailScope}
			for _, text := range leaked {
				if strings.Contains(rec.Header().Get("Location")+rec.Body.String(), text) {
					t.Fatalf("%q in the response", text)
				}
			}
		})
	}
}

func TestClientThatSentNoStateGetsNone(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	s.record.MCPState = ""
	s.recordFound()
	rec := s.callback(t, url.Values{qError: {accessDenied}, qState: {eveState}})
	wantQuery(t, sentToClient(t, rec), map[string]string{qError: accessDenied, qIss: issuer})
}

func (s *signIn) registered(t *testing.T, callbacks ...string) string {
	t.Helper()
	var stored oauthclient.Client
	s.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, c oauthclient.Client) error {
		stored = c

		return nil
	})
	got := register(t, s.mux, callbacks...)
	if got.Status != http.StatusCreated || got.ClientID == "" || !slices.Equal(got.RedirectURIs, callbacks) {
		t.Fatalf("registration of %v: answer %d %q, client %q, registered %v", callbacks, got.Status, got.Error, got.ClientID, got.RedirectURIs)
	}
	s.clients.EXPECT().Get(gomock.Any(), got.ClientID).Return(&stored, nil).AnyTimes()

	return got.ClientID
}

func authorizeQuery(clientID, redirect string) url.Values {
	return url.Values{
		"response_type": {qCode}, "client_id": {clientID}, "redirect_uri": {redirect},
		qState: {clientState}, "code_challenge": {testChallenge}, "code_challenge_method": {"S256"},
	}
}

func TestServerThatCannotStartTheEVELoginTellsTheClient(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	client := s.registered(t, clientCallback)
	s.sso.EXPECT().PrepareLogin(gomock.Any()).Return(&sso.PreparedLogin{
		URL: "https://login.eveonline.com/v2/oauth/authorize", State: eveState, Verifier: eveVerifier,
	}, nil)
	s.logins.EXPECT().Put(gomock.Any(), gomock.Any()).Return(errDialRefused)
	rec := s.get(t, authorizePath, authorizeQuery(client, clientCallback))
	wantQuery(t, sentToClient(t, rec), map[string]string{qError: serverError, qState: clientState, qIss: issuer})
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Fatalf("inner error in the response: %s", rec.Body.String())
	}
}

func TestRedirectURIOffTheAllowListIsNeverRedirectedTo(t *testing.T) {
	t.Parallel()
	s := startSignIn(t)
	rec := s.get(t, authorizePath, authorizeQuery(testClientID, "https://evil.example/callback"))
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
		t.Fatalf("status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestCallbackTheServerCannotTieToAClientStaysAPage(t *testing.T) {
	t.Parallel()
	const unknown = "state-no-record-has"
	cases := []struct {
		name   string
		query  url.Values
		lookup bool
		title  string
	}{
		{"a code and a state no login record has", url.Values{qCode: {eveCode}, qState: {unknown}}, true, titleFailed},
		{"error=access_denied and a state no login record has", url.Values{qError: {accessDenied}, qState: {unknown}}, true, titleRefused},
		{"error=access_denied and no state", url.Values{qError: {accessDenied}}, false, titleRefused},
		{"a state and neither code nor error", url.Values{qState: {eveState}}, false, errBadCallback.title},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := startSignIn(t)
			if tc.lookup {
				s.logins.EXPECT().Take(gomock.Any(), unknown).Return(nil, loginstate.ErrNotFound)
			}
			wantPage(t, s.callback(t, tc.query), tc.title, http.StatusBadRequest)
		})
	}
}
