package tests

import (
	"bytes"
	"context"
	"fmt"
	"io"
	nhttp "net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	esihttp "github.com/truewebber/eve-online-mcp/internal/adapter/esi/http"
	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	ssohttp "github.com/truewebber/eve-online-mcp/internal/adapter/sso/http"
	authcodepgx "github.com/truewebber/eve-online-mcp/internal/domain/authcode/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	characterpgx "github.com/truewebber/eve-online-mcp/internal/domain/character/pgx"
	confirmpgx "github.com/truewebber/eve-online-mcp/internal/domain/confirm/pgx"
	loginstatepgx "github.com/truewebber/eve-online-mcp/internal/domain/loginstate/pgx"
	mutationpgx "github.com/truewebber/eve-online-mcp/internal/domain/mutation/pgx"
	oauthclientpgx "github.com/truewebber/eve-online-mcp/internal/domain/oauthclient/pgx"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	sessionpgx "github.com/truewebber/eve-online-mcp/internal/domain/session/pgx"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/observe"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"
	httpsvc "github.com/truewebber/eve-online-mcp/internal/service/http"
	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testHMACKey      = "0123456789abcdef0123456789abcdef"
	testAccessToken  = "fixture-access"
	testRefreshToken = "fixture-refresh"
	testVersion      = "test"
	testUserAgent    = "eve-mcp-tests"
	fixtureName      = "Fixture Pilot"
)

type env struct {
	server *httptest.Server
	client *mcp.ClientSession
	token  string
	sent   *sentLog
}

// sentLog records every request the server sends out: to ESI and to EVE SSO.
type sentLog struct {
	inner nhttp.RoundTripper
	mu    sync.Mutex
	calls []sentRequest
}

type sentRequest struct {
	Method string
	Path   string
	Query  url.Values
	Body   string
}

func (l *sentLog) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	sent := sentRequest{Method: req.Method, Path: req.URL.Path, Query: req.URL.Query()}
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, wrap("sentLog", err)
		}
		sent.Body = string(raw)
		req.Body = io.NopCloser(bytes.NewReader(raw))
	}
	l.mu.Lock()
	l.calls = append(l.calls, sent)
	l.mu.Unlock()

	return l.inner.RoundTrip(req) //nolint:wrapcheck // a pass-through; the caller sees the transport's own error.
}

func (l *sentLog) requests() []sentRequest {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.calls)
}

func openEnv(t *testing.T) *env {
	t.Helper()
	logger := mocks.QuietLogger(gomock.NewController(t))
	db := openThrowaway(t, logger)
	tr, err := esitest.Load()
	if err != nil {
		t.Fatal(err)
	}
	sent := &sentLog{inner: &esitest.Fallback{Inner: tr}}
	httpClient := &nhttp.Client{Transport: sent}
	hs := httptest.NewUnstartedServer(nhttp.NotFoundHandler())
	baseURL := url.URL{Scheme: "http", Host: hs.Listener.Addr().String()}
	host, err := oauth.NewHost(baseURL.String(), "/mcp", baseURL.JoinPath("auth", "callback").String())
	if err != nil {
		t.Fatal(err)
	}
	server := wire(t, wireIn{
		db: db, host: host, httpClient: httpClient, logger: logger,
		sso: fixtureSSO(t, host, httpClient, logger),
	})
	seeded := seedCharacter(t, server)
	token, err := server.oauth.IssueAccess(seeded.characterID, seeded.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	hs.Config.Handler = mcpMux(t, server, logger)
	hs.Start()
	t.Cleanup(hs.Close)
	sess := connect(t, endpoint(t, hs, "/mcp").String(), token)

	return &env{server: hs, client: sess, token: token, sent: sent}
}

func endpoint(t *testing.T, server *httptest.Server, path string) *url.URL {
	t.Helper()
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = path

	return u
}

func openThrowaway(t *testing.T, logger log.Logger) *postgres.DB {
	t.Helper()
	dsn := pgtest.EmptyDatabase(t)
	ctx := t.Context()
	if err := pgtest.Apply(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(ctx, dsn, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	return db
}

type wireIn struct {
	db                *postgres.DB
	host              *oauth.Host
	httpClient        *nhttp.Client
	logger            log.Logger
	sso               sso.Client
	loopbackRedirects bool
}

type wired struct {
	host       *oauth.Host
	oauth      *oauth.Server
	tools      *eve.Tools
	characters character.Repository
	sessions   dbsession.Repository
}

func wire(t *testing.T, in wireIn) wired {
	t.Helper()
	pool := in.db.Pool()
	esiClient, err := esihttp.New(esi.Options{
		BaseURL:    esi.DefaultBaseURL,
		UserAgent:  testUserAgent,
		CompatDate: esitest.CompatDate,
		Observe:    observe.New(),
	}, in.httpClient, in.logger)
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := esihttp.NewResolver(esiClient, in.logger)
	if err != nil {
		t.Fatal(err)
	}
	characters := pgtest.Repo(t, characterpgx.New, pool)
	sessions := pgtest.Repo(t, sessionpgx.New, pool)
	codes := pgtest.Repo(t, authcodepgx.New, pool)
	runtime, err := session.Open(session.Options{
		SSO:        in.sso,
		Characters: characters,
		Sessions:   sessions,
		Codes:      codes,
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error {
			return postgres.WithinTx(ctx, pool, fn)
		},
		Logger: in.logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	oauthServer, err := oauth.Open(oauth.Options{
		Host:              in.host,
		HMACKey:           []byte(testHMACKey),
		LoopbackRedirects: in.loopbackRedirects,
		Runtime:           runtime,
		Clients:           pgtest.Repo(t, oauthclientpgx.New, pool),
		Logins:            pgtest.Repo(t, loginstatepgx.New, pool),
		Codes:             codes,
		Sessions:          sessions,
		SSO:               in.sso,
		Logger:            in.logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	tools, err := eve.New(eve.Options{
		ESI: esiClient, Resolver: resolver,
		Confirms:  pgtest.Repo(t, confirmpgx.New, pool),
		Mutations: pgtest.Repo(t, mutationpgx.New, pool),
		Logger:    in.logger,
	})
	if err != nil {
		t.Fatal(err)
	}

	return wired{host: in.host, oauth: oauthServer, tools: tools, characters: characters, sessions: sessions}
}

func fixtureSSO(t *testing.T, host *oauth.Host, httpClient *nhttp.Client, logger log.Logger) sso.Client {
	t.Helper()
	ssoClient, err := ssohttp.New(sso.Options{
		ClientID:    "test-eve-client",
		CallbackURL: host.CallbackURL(),
		UserAgent:   testUserAgent,
		Scopes:      write.RequestedScopes(),
	}, httpClient, logger)
	if err != nil {
		t.Fatal(err)
	}
	ssoMock := mocks.NewMockSSOClient(gomock.NewController(t))
	ssoMock.EXPECT().PrepareLogin(gomock.Any()).DoAndReturn(ssoClient.PrepareLogin).AnyTimes()
	ssoMock.EXPECT().AccessToken(gomock.Any(), gomock.Any()).Return(&sso.CharacterToken{
		CharacterID:     esitest.FixtureCharacterID,
		CharacterName:   fixtureName,
		RefreshToken:    testRefreshToken,
		Scopes:          write.RequestedScopes(),
		AccessToken:     testAccessToken,
		AccessExpiresAt: time.Now().Add(time.Hour),
	}, nil).AnyTimes()
	ssoMock.EXPECT().Revoke(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	ssoMock.EXPECT().ForgetAccess(gomock.Any()).AnyTimes()
	ssoMock.EXPECT().ExchangeCode(gomock.Any(), gomock.Any(), gomock.Any()).Return(&sso.CharacterToken{
		CharacterID: esitest.FixtureCharacterID, CharacterName: fixtureName,
		RefreshToken: testRefreshToken, Scopes: write.RequestedScopes(),
	}, nil).AnyTimes()

	return ssoMock
}

type seededCharacter struct {
	characterID int
	sessionID   int64
}

func seedCharacter(t *testing.T, server wired) seededCharacter {
	t.Helper()
	ctx := t.Context()
	id := esitest.FixtureCharacterID
	if err := server.characters.Upsert(ctx, character.Character{
		ID:   int64(id),
		Name: fixtureName,
	}); err != nil {
		t.Fatal(err)
	}
	row, err := server.sessions.Create(ctx, dbsession.Session{
		CharacterID:  int64(id),
		RefreshToken: testRefreshToken,
		Scopes:       write.RequestedScopes(),
		MCPClientID:  "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	return seededCharacter{characterID: id, sessionID: row.ID}
}

func mcpMux(t *testing.T, server wired, logger log.Logger) nhttp.Handler {
	t.Helper()
	h, err := httpsvc.New(httpsvc.Options{OAuth: server.oauth, Host: server.host, Tools: server.tools, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	mux := nhttp.NewServeMux()
	h.Mount(mux)
	h.MountMCP(mux, testVersion)

	return mux
}

func connect(t *testing.T, endpoint, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: testUserAgent, Version: testVersion}, nil)
	sess, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           &nhttp.Client{Transport: bearerRoundTrip{token: token}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

type bearerRoundTrip struct {
	token string
	base  nhttp.RoundTripper
}

func (b bearerRoundTrip) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	next := b.base
	if next == nil {
		next = nhttp.DefaultTransport
	}
	clone := req.Clone(req.Context())
	if b.token != "" {
		clone.Header.Set("Authorization", "Bearer "+b.token)
	}

	resp, err := next.RoundTrip(clone)
	if err != nil {
		return nil, wrap("round trip", err)
	}

	return resp, nil
}

func wrap(op string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("tests: %s: %w", op, err)
}

func toolText(result *mcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range result.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}

	return b.String()
}
