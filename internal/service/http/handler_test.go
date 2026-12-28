package httpsvc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/truewebber/gopkg/log"
	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	testHMACKey       = "0123456789abcdef0123456789abcdef"
	testRegistryProof = "v=MCPv1; k=ed25519; p=dGVzdC1wdWJsaWMta2V5"
	pilotName         = "Pilot"
)

var (
	errDialRefused = errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")
	errUnexpected  = errors.New("pgx: unexpected")
	errCCPBody     = errors.New("ccp-alert-payload")
)

func TestCallbackCCPErrorIsStatic(t *testing.T) {
	t.Parallel()
	payload := "<script>alert(1)</script>"
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"/auth/callback?error=access_denied&error_description="+payload, nil)
	plainAPI(t).GetAuthCallback(rec, req, GetAuthCallbackParams{})
	assertStaticPage(t, rec, errLoginRefused)
	if strings.Contains(rec.Body.String(), payload) || strings.Contains(rec.Body.String(), "access_denied") {
		t.Fatalf("ccp string rendered: %s", rec.Body.String())
	}
	for k, vs := range rec.Result().Header {
		for _, v := range vs {
			if strings.Contains(v, payload) {
				t.Fatalf("ccp string in header %s: %s", k, v)
			}
		}
	}
}

func TestCallbackMissingCodeIsBadCallback(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/callback?state=st", nil)
	plainAPI(t).GetAuthCallback(rec, req, GetAuthCallbackParams{})
	assertStaticPage(t, rec, errBadCallback)
}

func TestCallbackUnknownLogin(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	logins := mocks.NewMockLoginstateRepository(ctrl)
	logins.EXPECT().Take(gomock.Any(), "st").Return(nil, loginstate.ErrNotFound)
	h := callbackAPI(t, mocks.QuietLogger(ctrl), logins, mocks.NewMockSSOClient(ctrl), mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	rec := callCallback(t, h)
	assertStaticPage(t, rec, errUnknownLogin)
}

func TestCallbackDatabaseFailureIsGenericAndLogged(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	logger := mocks.NewMockLogger(ctrl)
	logger.EXPECT().Error("http: callback", "err", gomock.Any(), "title", errUnavailable.title).
		Do(func(_ string, args ...any) {
			if !strings.Contains(fmt.Sprint(args...), "connection refused") {
				t.Fatalf("real error missing: %v", args)
			}
		})
	logins := mocks.NewMockLoginstateRepository(ctrl)
	logins.EXPECT().Take(gomock.Any(), "st").Return(nil, errDialRefused)
	h := callbackAPI(t, logger, logins, mocks.NewMockSSOClient(ctrl), mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	rec := callCallback(t, h)
	assertStaticPage(t, rec, errUnavailable)
	if strings.Contains(rec.Body.String(), "connection refused") || strings.Contains(rec.Body.String(), errDialRefused.Error()) {
		t.Fatalf("inner error rendered: %s", rec.Body.String())
	}
}

func TestCallbackClientMismatch(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	logins := mocks.NewMockLoginstateRepository(ctrl)
	logins.EXPECT().Take(gomock.Any(), "st").Return(&loginstate.Login{PKCEVerifier: "v"}, nil)
	ssoC := mocks.NewMockSSOClient(ctrl)
	ssoC.EXPECT().ExchangeCode(gomock.Any(), "x", "v").Return(nil, sso.ErrInvalidGrant)
	h := callbackAPI(t, mocks.QuietLogger(ctrl), logins, ssoC, mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	rec := callCallback(t, h)
	assertStaticPage(t, rec, errClientMismatch)
	if strings.Contains(rec.Body.String(), sso.ErrInvalidGrant.Error()) {
		t.Fatalf("inner error rendered: %s", rec.Body.String())
	}
}

func TestCallbackLoginRefused(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	logins := mocks.NewMockLoginstateRepository(ctrl)
	logins.EXPECT().Take(gomock.Any(), "st").Return(&loginstate.Login{PKCEVerifier: "v"}, nil)
	ssoC := mocks.NewMockSSOClient(ctrl)
	ssoC.EXPECT().ExchangeCode(gomock.Any(), "x", "v").Return(nil, sso.Err(errCCPBody.Error()))
	h := callbackAPI(t, mocks.QuietLogger(ctrl), logins, ssoC, mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	rec := callCallback(t, h)
	assertStaticPage(t, rec, errLoginRefused)
	if strings.Contains(rec.Body.String(), errCCPBody.Error()) {
		t.Fatalf("ccp string rendered: %s", rec.Body.String())
	}
}

func TestCallbackShortGrant(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	logins := mocks.NewMockLoginstateRepository(ctrl)
	logins.EXPECT().Take(gomock.Any(), "st").Return(&loginstate.Login{PKCEVerifier: "v"}, nil)
	ssoC := mocks.NewMockSSOClient(ctrl)
	ssoC.EXPECT().ExchangeCode(gomock.Any(), "x", "v").Return(&sso.CharacterToken{
		CharacterID: 1, CharacterName: pilotName,
	}, nil)
	h := callbackAPI(t, mocks.QuietLogger(ctrl), logins, ssoC, mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	rec := callCallback(t, h)
	assertStaticPage(t, rec, errShortGrant)
	if !strings.Contains(rec.Body.String(), "esi-") {
		t.Fatalf("missing identifiers: %s", rec.Body.String())
	}
}

func TestCallbackGenericOnBadRedirect(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	logins := mocks.NewMockLoginstateRepository(ctrl)
	logins.EXPECT().Take(gomock.Any(), "st").Return(&loginstate.Login{
		PKCEVerifier: "v", RedirectURI: "://bad",
	}, nil)
	ssoC := mocks.NewMockSSOClient(ctrl)
	ssoC.EXPECT().ExchangeCode(gomock.Any(), "x", "v").Return(&sso.CharacterToken{
		CharacterID: 1, CharacterName: pilotName, OwnerHash: "h",
		Scopes: write.RequestedScopes(),
	}, nil)
	chars := mocks.NewMockCharacterRepository(ctrl)
	chars.EXPECT().Get(gomock.Any(), int64(1)).Return(nil, character.ErrNotFound)
	chars.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil)
	codes := mocks.NewMockAuthcodeRepository(ctrl)
	codes.EXPECT().Put(gomock.Any(), gomock.Any()).Return(nil)
	h := callbackAPI(t, mocks.QuietLogger(ctrl), logins, ssoC, chars, codes)
	rec := callCallback(t, h)
	assertStaticPage(t, rec, errLoginFailed)
}

func TestLookupCoversCatalog(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err   error
		entry pageError
	}{
		{oauth.ErrUnknownLogin, errUnknownLogin},
		{oauth.ErrClientMismatch, errClientMismatch},
		{oauth.ErrLoginRefused, errLoginRefused},
		{oauth.ErrUnavailable, errUnavailable},
		{errUnexpected, errLoginFailed},
	}
	for _, tc := range cases {
		if got := lookup(tc.err); got != tc.entry {
			t.Fatalf("%v: %+v want %+v", tc.err, got, tc.entry)
		}
	}
}

func TestEveryErrorPageHasItsStatusAndSentence(t *testing.T) {
	t.Parallel()
	for page, want := range map[pageError]struct {
		status   int
		title    string
		sentence string
	}{
		errUnknownLogin:   {http.StatusBadRequest, titleFailed, "Unknown or expired login state"},
		errLoginRefused:   {http.StatusBadRequest, titleRefused, "The EVE login was refused"},
		errClientMismatch: {http.StatusBadRequest, titleFailed, "did not match the client that started it"},
		errShortGrant:     {http.StatusBadRequest, titleRefused, "needs every scope listed on the instance application"},
		errUnavailable:    {http.StatusServiceUnavailable, titleFailed, "could not finish the login"},
		errLoginFailed:    {http.StatusInternalServerError, titleFailed, "Login failed. Start the login again"},
		errBadCallback:    {http.StatusBadRequest, "Bad callback", "Missing code or state"},
	} {
		rec := httptest.NewRecorder()
		writePage(rec, page, "")
		body := rec.Body.String()
		if rec.Code != want.status || !strings.Contains(body, "<h1>"+want.title+"</h1>") || !strings.Contains(body, want.sentence) {
			t.Fatalf("%v: status %d body %s", page, rec.Code, body)
		}
	}
}

func assertStaticPage(t *testing.T, rec *httptest.ResponseRecorder, entry pageError) {
	t.Helper()
	if rec.Code != entry.status {
		t.Fatalf("status %d want %d body %s", rec.Code, entry.status, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, entry.sentence) {
		t.Fatalf("sentence missing: %s", body)
	}
	if loc := rec.Header().Get("Location"); loc != "" && strings.Contains(loc, "error") {
		t.Fatalf("location %s", loc)
	}
}

func callCallback(t *testing.T, h *API) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/callback?code=x&state=st", nil)
	h.GetAuthCallback(rec, req, GetAuthCallbackParams{})

	return rec
}

func callbackAPI(
	t *testing.T,
	logger log.Logger,
	logins *mocks.MockLoginstateRepository,
	ssoClient sso.Client,
	chars *mocks.MockCharacterRepository,
	codes *mocks.MockAuthcodeRepository,
) *API {
	t.Helper()

	return apiOver(t, apiParts{
		publicURL: "http://127.0.0.1:8765", logger: logger, logins: logins, sso: ssoClient, chars: chars, codes: codes,
		clients: mocks.NewMockOauthclientRepository(gomock.NewController(t)),
	})
}

type apiParts struct {
	publicURL string
	logger    log.Logger
	logins    *mocks.MockLoginstateRepository
	sso       sso.Client
	chars     *mocks.MockCharacterRepository
	codes     *mocks.MockAuthcodeRepository
	clients   *mocks.MockOauthclientRepository
	// sessions, when nil, is a store that only locks.
	sessions *mocks.MockSessionRepository
	// The instance's redirect allow-list: EXTRA_REDIRECT_URIS and ALLOW_LOOPBACK_REDIRECTS.
	extra    []string
	loopback bool
}

func hostAt(t *testing.T, publicURL string) *oauth.Host {
	t.Helper()
	callback, err := url.JoinPath(publicURL, "auth", "callback")
	if err != nil {
		t.Fatal(err)
	}
	host, err := oauth.NewHost(publicURL, "/mcp", callback)
	if err != nil {
		t.Fatal(err)
	}

	return host
}

func apiOver(t *testing.T, parts apiParts) *API {
	t.Helper()
	ctrl := gomock.NewController(t)
	quiet := mocks.QuietLogger(ctrl)
	host := hostAt(t, parts.publicURL)
	sessions := parts.sessions
	if sessions == nil {
		sessions = mocks.NewMockSessionRepository(ctrl)
	}
	sessions.EXPECT().LockCharacter(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	runtime, err := session.Open(session.Options{
		SSO: parts.sso, Characters: parts.chars, Codes: parts.codes, Sessions: sessions, Logger: quiet,
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := oauth.Open(oauth.Options{
		Host: host, HMACKey: []byte(testHMACKey), ExtraRedirects: parts.extra, LoopbackRedirects: parts.loopback,
		Runtime: runtime, Clients: parts.clients, Logins: parts.logins, Codes: parts.codes, Sessions: sessions,
		SSO: parts.sso, Logger: quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	tools, err := eve.New(eve.Options{
		ESI: mocks.NewMockESIClient(ctrl), Resolver: mocks.NewMockESIResolver(ctrl),
		Confirms: mocks.NewMockConfirmRepository(ctrl), Mutations: mocks.NewMockMutationRepository(ctrl), Logger: quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Options{
		OAuth: srv, Host: host, Tools: tools, RegistryAuth: []string{testRegistryProof}, Logger: parts.logger,
	})
	if err != nil {
		t.Fatal(err)
	}

	return h
}

// plainAPI is an instance whose stores and CCP are never reached.
func plainAPI(t *testing.T) *API {
	t.Helper()
	ctrl := gomock.NewController(t)

	return callbackAPI(t, mocks.QuietLogger(ctrl), mocks.NewMockLoginstateRepository(ctrl),
		mocks.NewMockSSOClient(ctrl), mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
}

func TestIndexLinksToGitHub(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	h := callbackAPI(t, mocks.QuietLogger(ctrl), mocks.NewMockLoginstateRepository(ctrl),
		mocks.NewMockSSOClient(ctrl), mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	h.GetIndex(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, `href="https://github.com/truewebber/eve-online-mcp"`) {
		t.Fatalf("missing github link: %s", body)
	}
	if strings.Contains(body, "EVE callback") {
		t.Fatalf("operator callback leaked onto the index: %s", body)
	}
}

func TestNewRefusesAMissingDependency(t *testing.T) {
	t.Parallel()
	built := plainAPI(t)
	full := Options{OAuth: built.oauth, Host: built.host, Tools: built.tools, Logger: built.logger}
	if _, err := New(full); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		strip func(*Options)
		want  error
	}{
		{func(o *Options) { o.OAuth = nil }, errOAuthRequired},
		{func(o *Options) { o.Host = nil }, errHostRequired},
		{func(o *Options) { o.Tools = nil }, errToolsRequired},
		{func(o *Options) { o.Logger = nil }, errLoggerRequired},
	} {
		opts := full
		tc.strip(&opts)
		if api, err := New(opts); !errors.Is(err, tc.want) || api != nil {
			t.Fatalf("want %v: api %v err %v", tc.want, api, err)
		}
	}
}
