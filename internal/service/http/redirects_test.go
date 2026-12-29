package httpsvc

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
)

const (
	claudeCallback    = "https://claude.ai/api/mcp/auth_callback"
	cursorCallback    = "https://www.cursor.com/agents/mcp/oauth/callback"
	cursorAppCallback = "cursor://anysphere.cursor-mcp/oauth/callback"
	vscodeLoopback    = "http://127.0.0.1:33418/"
	cursorLoopback    = "http://localhost:8787/callback"
	eveLogin          = "https://login.eveonline.com/v2/oauth/authorize"

	invalidRedirect = "invalid_redirect_uri"
)

func wantRefused(t *testing.T, mux *http.ServeMux, callback string) {
	t.Helper()
	if got := register(t, mux, callback); got.Status != http.StatusBadRequest || got.Error != invalidRedirect {
		t.Fatalf("%s: answer %d %q, registered %v", callback, got.Status, got.Error, got.RedirectURIs)
	}
}

func wantRegistered(t *testing.T, mux *http.ServeMux, callback string) {
	t.Helper()
	if got := register(t, mux, callback); got.Status != http.StatusCreated || !slices.Equal(got.RedirectURIs, []string{callback}) {
		t.Fatalf("%s: answer %d %q, registered %v", callback, got.Status, got.Error, got.RedirectURIs)
	}
}

func TestInstanceWithNothingConfiguredAcceptsNoCallback(t *testing.T) {
	t.Parallel()
	served := instanceWithoutLoopback(t)
	mux := served.mux
	for _, callback := range []string{"http://localhost:3118/callback", vscodeLoopback, claudeCallback, cursorAppCallback} {
		wantRefused(t, mux, callback)
	}
}

func TestInstanceWithNothingListedRefusesAHostedCallback(t *testing.T) {
	t.Parallel()
	served := instance(t)
	mux := served.mux
	for _, callback := range []string{claudeCallback, cursorCallback, "https://cursor.com/agents/mcp/oauth/callback"} {
		wantRefused(t, mux, callback)
	}
}

func TestInstanceWithLoopbackSwitchedOnAcceptsLocalClients(t *testing.T) {
	t.Parallel()
	local := []string{
		"http://localhost:3118/callback",
		"http://127.0.0.1:8787/callback",
		vscodeLoopback,
		"http://127.0.0.1:33389/mcp-oauth-callback",
		"http://[::1]:5555/callback",
	}
	served := instance(t)
	mux, clients := served.mux, served.clients
	clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil).Times(len(local))
	for _, callback := range local {
		wantRegistered(t, mux, callback)
	}
}

func TestListedHostedCallbackRegistersAndStartsASignIn(t *testing.T) {
	t.Parallel()
	s := startSignIn(t, claudeCallback)
	client := s.registered(t, claudeCallback)
	s.eveLoginStarts()
	rec := s.get(t, authorizePath, authorizeQuery(client, claudeCallback))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != eveLogin {
		t.Fatalf("status %d, Location %q, body %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
}

func (s *signIn) eveLoginStarts() {
	s.sso.EXPECT().PrepareLogin(gomock.Any()).Return(&sso.PreparedLogin{URL: eveLogin, State: eveState, Verifier: eveVerifier}, nil)
	s.logins.EXPECT().Put(gomock.Any(), gomock.Any()).Return(nil)
}

func TestListedURIIsMatchedAsAWholeString(t *testing.T) {
	t.Parallel()
	served := instance(t, claudeCallback, cursorCallback)
	mux := served.mux
	for _, callback := range []string{
		claudeCallback + "/extra",
		claudeCallback + "?next=1",
		"https://cursor.com/agents/mcp/oauth/callback",
		cursorCallback + "2",
	} {
		wantRefused(t, mux, callback)
	}
}

func TestNativeAppSchemeCanBeListedAndReceivesTheSignInResult(t *testing.T) {
	t.Parallel()
	s := startSignIn(t, cursorAppCallback)
	s.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil)
	wantRegistered(t, s.mux, cursorAppCallback)
	s.record.RedirectURI = cursorAppCallback
	s.recordFound()
	s.ccpReturnsCode(pilot(write.RequestedScopes()), nil)
	s.characterIsNew()
	s.codes.EXPECT().Put(gomock.Any(), gomock.Any()).Return(nil)
	got := sentTo(t, s.callback(t, url.Values{qCode: {eveCode}, qState: {eveState}}), cursorAppCallback)
	if got.Get(qCode) == "" {
		t.Fatalf("no code in %v", got)
	}
	wantQuery(t, got, map[string]string{qCode: got.Get(qCode), qState: clientState, qIss: issuer})
}

func TestWithoutTheLoopbackSwitchOnlyAListedLoopbackCallbackIsAccepted(t *testing.T) {
	t.Parallel()
	served := instanceWithoutLoopback(t, cursorLoopback)
	mux, clients := served.mux, served.clients
	wantRefused(t, mux, "http://localhost:3118/callback")
	wantRefused(t, mux, "http://localhost:8787/callback/")
	clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil)
	wantRegistered(t, mux, cursorLoopback)
}

func TestLoopbackRuleAcceptsNothingThatOnlyLooksLocal(t *testing.T) {
	t.Parallel()
	served := instance(t)
	mux := served.mux
	for _, callback := range []string{
		"https://localhost:3118/callback",
		"http://localhost.evil.example/callback",
		"http://127.0.0.1.evil.example/callback",
		"http://192.168.1.10:3118/callback",
		"http://localhost@evil.example/callback",
	} {
		wantRefused(t, mux, callback)
	}
}

func TestRegistrationKeepsOnlyTheCallbacksTheInstanceAccepts(t *testing.T) {
	t.Parallel()
	served := instance(t)
	mux, clients := served.mux, served.clients
	clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil)
	got := register(t, mux, vscodeCallback, vscodeLoopback)
	if got.Status != http.StatusCreated || !slices.Equal(got.RedirectURIs, []string{vscodeLoopback}) {
		t.Fatalf("answer %d, registered %v", got.Status, got.RedirectURIs)
	}
}

func redirectLines(doc string) string {
	var lines []string
	for line := range strings.SplitSeq(doc, "\n") {
		if strings.Contains(line, "redirect") || strings.Contains(line, "callback") {
			lines = append(lines, line)
		}
	}

	return strings.Join(lines, "\n")
}

func TestLLMsTxtSaysWhatThisInstanceAcceptsAndNamesNoVendorItDoesNotList(t *testing.T) {
	t.Parallel()
	served := instance(t, chatGPTCallback)
	mux := served.mux
	about := redirectLines(getCrawlerDoc(t, mux, "/llms.txt", "text/plain"))
	if !strings.Contains(about, loopbackIsAllowed) || !strings.Contains(about, "  - "+chatGPTCallback) {
		t.Fatalf("llms.txt says about redirects:\n%s", about)
	}
	for _, vendor := range []string{"claude.ai", cursorName} {
		if strings.Contains(about, vendor) {
			t.Fatalf("llms.txt names %s, which this instance does not list:\n%s", vendor, about)
		}
	}
}

func TestLLMsTxtOfAnInstanceWithoutTheLoopbackSwitchDoesNotPromiseIt(t *testing.T) {
	t.Parallel()
	served := instanceWithoutLoopback(t)
	mux := served.mux
	doc := getCrawlerDoc(t, mux, "/llms.txt", "text/plain")
	if about := redirectLines(doc); strings.Contains(about, "loopback") || strings.Contains(about, "localhost") {
		t.Fatalf("llms.txt promises loopback:\n%s", about)
	}
	if !strings.Contains(doc, otherIsRefused) {
		t.Fatalf("llms.txt does not say other redirects are refused:\n%.1500s", doc)
	}
}
