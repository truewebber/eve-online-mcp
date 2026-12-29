package oauth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const hostedCallback = "https://claude.ai/api/mcp/auth_callback"

var (
	errDialDetail = errors.New("dial tcp detail")
	errStoreDown  = errors.New("store is down")
	errPrepareSSO = errors.New("sso-prepare-failed")
)

func TestClassifyCallbackErrors(t *testing.T) {
	t.Parallel()
	if !errors.Is(unavailable(errDialDetail), ErrUnavailable) {
		t.Fatal("unavailable")
	}
	if !errors.Is(classifySSO(sso.ErrInvalidGrant), ErrClientMismatch) {
		t.Fatal("mismatch")
	}
	if !errors.Is(classifySSO(sso.Err("ccp body")), ErrLoginRefused) {
		t.Fatal("refused")
	}
	if strings.Contains(ErrUnknownLogin.Error(), "start the login") {
		t.Fatalf("sentinel is user-facing: %s", ErrUnknownLogin)
	}
}

type mockedServer struct {
	server  *Server
	sso     *mocks.MockSSOClient
	clients *mocks.MockOauthclientRepository
	logins  *mocks.MockLoginstateRepository
}

func openMocked(t *testing.T, extra ...string) mockedServer {
	t.Helper()
	ctrl := gomock.NewController(t)
	m := mockedServer{
		sso: mocks.NewMockSSOClient(ctrl), clients: mocks.NewMockOauthclientRepository(ctrl),
		logins: mocks.NewMockLoginstateRepository(ctrl),
	}
	sessions, codes := mocks.NewMockSessionRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl)
	runtime, err := session.Open(session.Options{
		SSO: m.sso, Characters: mocks.NewMockCharacterRepository(ctrl), Sessions: sessions, Codes: codes,
		WithinTx: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
		Logger:   mocks.QuietLogger(ctrl),
	})
	if err != nil {
		t.Fatal(err)
	}
	m.server, err = Open(Options{
		Host: testHost(t), HMACKey: []byte(testHMACKey), ExtraRedirects: extra, LoopbackRedirects: true,
		Runtime: runtime, Clients: m.clients, Logins: m.logins, Codes: codes, Sessions: sessions, SSO: m.sso,
		Logger: mocks.QuietLogger(ctrl),
	})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

func (m mockedServer) clientIsRegistered() {
	m.clients.EXPECT().Get(gomock.Any(), "c").Return(&oauthclient.Client{ID: "c", RedirectURIs: []string{redirect}}, nil)
}

func TestAuthorizeThatCannotPrepareTheLoginSaysWhereToReturnTheClient(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	m.clientIsRegistered()
	m.sso.EXPECT().PrepareLogin(gomock.Any()).Return(nil, errPrepareSSO)
	_, err := m.server.Authorize(t.Context(), AuthorizeRequest{
		ClientID: "c", RedirectURI: redirect, State: "st", CodeChallenge: "x",
	})
	back, ok := errors.AsType[ReturnError](err)
	if !ok || back.RedirectURI != redirect || back.State != "st" || !errors.Is(err, errPrepareSSO) {
		t.Fatalf("got %+v from %v", back, err)
	}
}

func TestAuthorizeThatCannotStoreTheLoginSaysWhereToReturnTheClient(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	m.clientIsRegistered()
	m.sso.EXPECT().PrepareLogin(gomock.Any()).Return(&sso.PreparedLogin{URL: "https://login.example", State: "eve"}, nil)
	m.logins.EXPECT().Put(gomock.Any(), gomock.Any()).Return(errStoreDown)
	_, err := m.server.Authorize(t.Context(), AuthorizeRequest{ClientID: "c", RedirectURI: redirect, State: "st"})
	back, ok := errors.AsType[ReturnError](err)
	if !ok || back.RedirectURI != redirect || back.State != "st" || !errors.Is(err, errStoreDown) {
		t.Fatalf("got %+v from %v", back, err)
	}
}

func TestAuthorizeToARedirectOffTheAllowListStartsNothing(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	_, err := m.server.Authorize(t.Context(), AuthorizeRequest{ClientID: "c", RedirectURI: hostedCallback, State: "st"})
	if !errors.Is(err, ErrRedirectNotAllowed) {
		t.Fatalf("got %v", err)
	}
	if _, returned := errors.AsType[ReturnError](err); returned {
		t.Fatal("a redirect off the allow-list must never be returned to")
	}
}

func TestRegisterKeepsOnlyTheRedirectsOnTheAllowList(t *testing.T) {
	t.Parallel()
	m := openMocked(t, hostedCallback)
	var stored oauthclient.Client
	m.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, c oauthclient.Client) error {
		stored = c

		return nil
	})
	offList := "https://evil.example/cb"
	client, err := m.server.Register(t.Context(), "Claude", []string{hostedCallback, offList, redirect})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{hostedCallback, redirect}
	if client.ID == "" || client.Name != "Claude" || strings.Join(client.RedirectURIs, " ") != strings.Join(want, " ") {
		t.Fatalf("client %+v", client)
	}
	if stored.ID != client.ID || stored.Name != "Claude" || strings.Join(stored.RedirectURIs, " ") != strings.Join(want, " ") {
		t.Fatalf("stored %+v", stored)
	}
}

func TestRegisterWithNoRedirectOnTheAllowListStoresNothing(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	for _, uris := range [][]string{nil, {hostedCallback}, {"https://localhost:1/cb"}, {"http://localhost.evil.example/cb"}} {
		if _, err := m.server.Register(t.Context(), "Claude", uris); !errors.Is(err, ErrRedirectNotAllowed) {
			t.Fatalf("%v: got %v", uris, err)
		}
	}
}

func TestRegisterThatCannotStoreIsNotARefusal(t *testing.T) {
	t.Parallel()
	m := openMocked(t)
	m.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(errStoreDown)
	_, err := m.server.Register(t.Context(), "Cursor", []string{redirect})
	if !errors.Is(err, errStoreDown) || errors.Is(err, ErrRedirectNotAllowed) {
		t.Fatalf("got %v", err)
	}
}
