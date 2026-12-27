package httpsvc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	chatGPTCallback    = "https://chatgpt.com/connector_platform_oauth_redirect"
	vscodeCallback     = "https://vscode.dev/redirect"
	perConnectorChatGP = "https://chatgpt.com/connector/oauth/abc123"
	listsExactURIs     = "This instance allows these exact redirect URIs"
	loopbackIsAllowed  = "any http://localhost or loopback callback is allowed"
	otherIsRefused     = "- A hosted client with any other redirect URI is refused at registration until the instance operator adds it."
)

type servedInstance struct {
	mux     *http.ServeMux
	clients *mocks.MockOauthclientRepository
}

// instance is a server with ALLOW_LOOPBACK_REDIRECTS=true and the given EXTRA_REDIRECT_URIS, behind its public routes.
func instance(t *testing.T, extra ...string) servedInstance {
	t.Helper()

	return instanceOf(t, apiParts{extra: extra, loopback: true})
}

// instanceWithoutLoopback is the same server with ALLOW_LOOPBACK_REDIRECTS not set.
func instanceWithoutLoopback(t *testing.T, extra ...string) servedInstance {
	t.Helper()

	return instanceOf(t, apiParts{extra: extra})
}

func instanceOf(t *testing.T, allowList apiParts) servedInstance {
	t.Helper()
	ctrl := gomock.NewController(t)
	clients := mocks.NewMockOauthclientRepository(ctrl)
	mux := http.NewServeMux()
	mountPublic(apiOver(t, apiParts{
		publicURL: issuer, logger: mocks.QuietLogger(ctrl), logins: mocks.NewMockLoginstateRepository(ctrl),
		sso: mocks.NewMockSSOClient(ctrl), chars: mocks.NewMockCharacterRepository(ctrl),
		codes: mocks.NewMockAuthcodeRepository(ctrl), clients: clients,
		extra: allowList.extra, loopback: allowList.loopback,
	}), mux)

	return servedInstance{mux: mux, clients: clients}
}

// listedRedirects are the redirect URIs a document lists as this instance's own.
func listedRedirects(doc string) []string {
	var listed []string
	for line := range strings.SplitSeq(doc, "\n") {
		if uri, ok := strings.CutPrefix(line, "  - http"); ok {
			listed = append(listed, "http"+uri)
		}
	}

	return listed
}

// registrationRequest is what a client sends to POST /oauth/register.
type registrationRequest struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

// registrationAnswer is what the client gets back: the callbacks kept, or the error.
type registrationAnswer struct {
	Status       int      `json:"-"`
	RedirectURIs []string `json:"redirect_uris"`
	Error        string   `json:"error"`
}

func register(t *testing.T, mux *http.ServeMux, redirects ...string) registrationAnswer {
	t.Helper()
	body, err := json.Marshal(registrationRequest{ClientName: "client", RedirectURIs: redirects})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/oauth/register", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)
	answer := registrationAnswer{Status: rec.Code}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatalf("answer %d %s: %v", rec.Code, rec.Body.String(), err)
	}

	return answer
}

func TestLLMsTxtListsTheRedirectsThisInstanceAllowsAndTheyRegister(t *testing.T) {
	t.Parallel()
	served := instance(t, chatGPTCallback, vscodeCallback)
	mux, clients := served.mux, served.clients
	clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil).Times(2)
	for _, target := range []string{"/llms.txt", "/llms-full.txt"} {
		doc := getCrawlerDoc(t, mux, target, "text/plain")
		if got := listedRedirects(doc); !slices.Equal(got, []string{chatGPTCallback, vscodeCallback}) {
			t.Fatalf("%s lists %v:\n%.1500s", target, got, doc)
		}
		if !strings.Contains(doc, otherIsRefused) {
			t.Fatalf("%s does not say other redirects are refused:\n%.1500s", target, doc)
		}
	}
	for _, redirect := range listedRedirects(getCrawlerDoc(t, mux, "/llms.txt", "text/plain")) {
		if code := register(t, mux, redirect).Status; code != http.StatusCreated {
			t.Fatalf("%s is listed, registration answered %d", redirect, code)
		}
	}
	if code := register(t, mux, perConnectorChatGP).Status; code != http.StatusBadRequest {
		t.Fatalf("%s is not listed, registration answered %d", perConnectorChatGP, code)
	}
}

func TestLLMsTxtOfAnInstanceWithoutExtraRedirectsListsNone(t *testing.T) {
	t.Parallel()
	served := instance(t)
	mux := served.mux
	doc := getCrawlerDoc(t, mux, "/llms.txt", "text/plain")
	if strings.Contains(doc, listsExactURIs) || len(listedRedirects(doc)) != 0 {
		t.Fatalf("lists redirects it does not allow:\n%.1500s", doc)
	}
	if !strings.Contains(doc, otherIsRefused) || strings.Contains(doc, "\n\n- A hosted client") {
		t.Fatalf("the redirect lines are broken:\n%.1500s", doc)
	}
	if code := register(t, mux, chatGPTCallback).Status; code != http.StatusBadRequest {
		t.Fatalf("%s is not listed, registration answered %d", chatGPTCallback, code)
	}
}
