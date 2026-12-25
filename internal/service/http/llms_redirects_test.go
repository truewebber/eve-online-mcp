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
	alsoAllows         = "This instance also allows"
	otherIsRefused     = "- A hosted client with any other redirect URI is refused at registration until the instance operator adds it."
)

// instance is a server with the given EXTRA_REDIRECT_URIS, behind its public routes.
func instance(t *testing.T, extra ...string) (*http.ServeMux, *mocks.MockOauthclientRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	clients := mocks.NewMockOauthclientRepository(ctrl)
	mux := http.NewServeMux()
	mountPublic(apiOver(t, apiParts{
		publicURL: issuer, logger: mocks.QuietLogger(ctrl), logins: mocks.NewMockLoginstateRepository(ctrl),
		sso: mocks.NewMockSSOClient(ctrl), chars: mocks.NewMockCharacterRepository(ctrl),
		codes: mocks.NewMockAuthcodeRepository(ctrl), clients: clients, extra: extra,
	}), mux)

	return mux, clients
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

func register(t *testing.T, mux *http.ServeMux, redirect string) int {
	t.Helper()
	body, err := json.Marshal(map[string]any{"client_name": "client", "redirect_uris": []string{redirect}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/oauth/register", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)

	return rec.Code
}

func TestLLMsTxtListsTheRedirectsThisInstanceAllowsAndTheyRegister(t *testing.T) {
	t.Parallel()
	mux, clients := instance(t, chatGPTCallback, vscodeCallback)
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
		if code := register(t, mux, redirect); code != http.StatusCreated {
			t.Fatalf("%s is listed, registration answered %d", redirect, code)
		}
	}
	if code := register(t, mux, perConnectorChatGP); code != http.StatusBadRequest {
		t.Fatalf("%s is not listed, registration answered %d", perConnectorChatGP, code)
	}
}

func TestLLMsTxtOfAnInstanceWithoutExtraRedirectsListsNone(t *testing.T) {
	t.Parallel()
	mux, _ := instance(t)
	doc := getCrawlerDoc(t, mux, "/llms.txt", "text/plain")
	if strings.Contains(doc, alsoAllows) || len(listedRedirects(doc)) != 0 {
		t.Fatalf("lists redirects it does not allow:\n%.1500s", doc)
	}
	if !strings.Contains(doc, otherIsRefused) || strings.Contains(doc, "\n\n- A hosted client") {
		t.Fatalf("the redirect lines are broken:\n%.1500s", doc)
	}
	if code := register(t, mux, chatGPTCallback); code != http.StatusBadRequest {
		t.Fatalf("%s is not listed, registration answered %d", chatGPTCallback, code)
	}
}
