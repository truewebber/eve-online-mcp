package httpsvc

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
)

const (
	madeUpClient  = "made-up"
	claudeOnAPort = "https://claude.ai:8443/api/mcp/auth_callback"

	reasonOffTheList     = "the redirect_uri is not on the allow-list"
	reasonNoSuchClient   = "the client_id is not registered"
	reasonNotItsCallback = "the redirect_uri is not registered for this client"

	saysOffTheList    = "unknown client or redirect_uri"
	saysNotRegistered = "This client is not registered with this server, or it sent a redirect address it did not register. " +
		"Remove the server in your client and add it again."
)

type clientDesk struct {
	*signIn

	log *logBook
}

func openClientDesk(t *testing.T) clientDesk {
	t.Helper()
	booked := recordingLogger(gomock.NewController(t))

	listed := []string{claudeCallback, chatGPTCallback, claudeOnAPort}

	return clientDesk{signIn: startSignInLogging(t, booked.logger, listed...), log: booked.book}
}

func (d clientDesk) authorize(t *testing.T, clientID, callback string) *httptest.ResponseRecorder {
	t.Helper()
	target := url.URL{Path: authorizePath, RawQuery: authorizeQuery(clientID, callback).Encode()}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target.String(), nil)
	req.Header.Set("User-Agent", agentUserAgent)
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)

	return rec
}

type refusedSignIn struct {
	clientID, callback string
	reason, answer     string
}

func (d clientDesk) refuses(t *testing.T, want refusedSignIn) {
	t.Helper()
	rec := d.authorize(t, want.clientID, want.callback)
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
		t.Fatalf("status %d, Location %q, body %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != want.answer {
		t.Fatalf("answered %q, want %q", got, want.answer)
	}
	line := d.log.only(t)
	if line.level != "info" || line.msg != msgAuthorizeNo {
		t.Fatalf("%+v", line)
	}
	for _, part := range []string{`"reason":"` + want.reason + `"`, `"client_id":"` + want.clientID + `"`, agentUserAgent} {
		if !strings.Contains(line.text, part) {
			t.Fatalf("log lacks %s: %s", part, line.text)
		}
	}
}

func TestSignInUnderAClientIDNobodyIssuedIsRefused(t *testing.T) {
	t.Parallel()
	d := openClientDesk(t)
	d.clients.EXPECT().Get(gomock.Any(), madeUpClient).Return(nil, oauthclient.ErrNotFound)
	d.refuses(t, refusedSignIn{
		clientID: madeUpClient, callback: claudeCallback, reason: reasonNoSuchClient, answer: saysNotRegistered,
	})
}

type foreignCallback struct {
	name, registered, sent string
}

func TestSignInToACallbackTheClientDidNotRegisterIsRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []foreignCallback{
		{"the callback of another client", claudeCallback, chatGPTCallback},
		{"its hosted callback on another port", claudeCallback, claudeOnAPort},
		{"a loopback callback from a hosted client", claudeCallback, cursorLoopback},
		{"a hosted callback from a local client", cursorLoopback, claudeCallback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openClientDesk(t)
			d.registered(t, tc.sent)
			client := d.registered(t, tc.registered)
			d.refuses(t, refusedSignIn{
				clientID: client, callback: tc.sent, reason: reasonNotItsCallback, answer: saysNotRegistered,
			})
		})
	}
}

func TestACallbackTheInstanceDoesNotListIsRefusedBeforeTheClientIsLookedUp(t *testing.T) {
	t.Parallel()
	d := openClientDesk(t)
	d.refuses(t, refusedSignIn{
		clientID: madeUpClient, callback: "https://evil.example/callback", reason: reasonOffTheList, answer: saysOffTheList,
	})
}

func TestSignInWhileTheRegistrationCannotBeReadIsAServerErrorAndGoesNowhere(t *testing.T) {
	t.Parallel()
	d := openClientDesk(t)
	d.clients.EXPECT().Get(gomock.Any(), madeUpClient).Return(nil, errDialRefused)
	rec := d.authorize(t, madeUpClient, claudeCallback)
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("Location") != "" {
		t.Fatalf("status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"server_error"}` {
		t.Fatalf("answered %s", got)
	}
}

type loopbackCase struct {
	name       string
	registered []string
	sent       string
	started    bool
}

func loopbackCases() []loopbackCase {
	const cursorLocal = "http://localhost:1234/callback"

	return []loopbackCase{
		{"registered without a port, sent with one", []string{"http://127.0.0.1/"}, "http://127.0.0.1:33418/", true},
		{"another port", []string{cursorLocal}, "http://localhost:5678/callback", true},
		{"the port it registered", []string{cursorLocal}, cursorLocal, true},
		{"the host in upper case", []string{cursorLocal}, "http://LOCALHOST:5678/callback", true},
		{"no port, registered with one", []string{cursorLocal}, "http://localhost/callback", true},
		{"IPv6 loopback on another port", []string{"http://[::1]:5555/callback"}, "http://[::1]:6000/callback", true},
		{"the second of two it registered", []string{"http://127.0.0.1/", cursorLocal}, "http://localhost:9/callback", true},
		{"127.0.0.1 for localhost", []string{cursorLocal}, "http://127.0.0.1:1234/callback", false},
		{"[::1] for localhost", []string{cursorLocal}, "http://[::1]:1234/callback", false},
		{"another path", []string{cursorLocal}, "http://localhost:1234/other", false},
		{"a trailing slash", []string{cursorLocal}, "http://localhost:1234/callback/", false},
		{"a query", []string{cursorLocal}, "http://localhost:1234/callback?x", false},
		{"a query it did not register with", []string{"http://localhost:1234/callback?tab=1"}, "http://localhost:1234/callback?tab=2", false},
	}
}

func TestALoopbackCallbackMatchesItsRegistrationWhateverThePort(t *testing.T) {
	t.Parallel()
	for _, tc := range loopbackCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openClientDesk(t)
			client := d.registered(t, tc.registered...)
			if !tc.started {
				d.refuses(t, refusedSignIn{
					clientID: client, callback: tc.sent, reason: reasonNotItsCallback, answer: saysNotRegistered,
				})

				return
			}
			d.eveLoginStarts()
			rec := d.authorize(t, client, tc.sent)
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != eveLogin {
				t.Fatalf("status %d, Location %q, body %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
			}
		})
	}
}
