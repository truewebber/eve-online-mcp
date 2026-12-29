package httpsvc

import (
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
)

const (
	indexSaysLoopback   = "any <code>http://localhost</code> or loopback address, any port: desktop and CLI clients"
	indexSaysOthersWait = "A client with any other redirect URI is refused until the host of this instance adds it."
	indexSaysNone       = "This instance accepts no redirect URI: its host has listed none."
)

func acceptedOnIndex(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	page := getDiscovery(t, mux, "/", "text/html")
	found := regexp.MustCompile(`(?s)<section id=redirects>(.*?)</section>`).FindStringSubmatch(page)
	if found == nil {
		t.Fatalf("the index has no section about redirect URIs:\n%s", page)
	}
	if !strings.Contains(found[1], "<h2>Accepted redirect URIs</h2>") {
		t.Fatalf("the section has no heading:\n%s", found[1])
	}

	return found[1]
}

func listedOnIndex(section string) []string {
	found := regexp.MustCompile(`<li><code>([^<]*)</code></li>`).FindAllStringSubmatch(section, -1)
	listed := make([]string, 0, len(found))
	for _, m := range found {
		listed = append(listed, html.UnescapeString(m[1]))
	}

	return listed
}

func TestIndexListsTheRedirectURIsThisInstanceAcceptsAndTheyRegister(t *testing.T) {
	t.Parallel()
	const withMarkup = "https://example.com/callback?next=<b>&tab=1"
	accepted := []string{chatGPTCallback, cursorAppCallback, withMarkup}
	served := instance(t, accepted...)
	section := acceptedOnIndex(t, served.mux)
	if got := listedOnIndex(section); !slices.Equal(got, accepted) {
		t.Fatalf("the index lists %v:\n%s", got, section)
	}
	if strings.Contains(section, "<b>") {
		t.Fatalf("a redirect URI reached the page as markup:\n%s", section)
	}
	for _, sentence := range []string{indexSaysLoopback, indexSaysOthersWait} {
		if !strings.Contains(section, sentence) {
			t.Fatalf("the index does not say %q:\n%s", sentence, section)
		}
	}
	served.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil).Times(len(accepted) + 1)
	for _, callback := range append(accepted, "http://localhost:3118/callback") {
		wantRegistered(t, served.mux, callback)
	}
	wantRefused(t, served.mux, perConnectorChatGP)
}

func TestIndexNamesNoClientWhoseRedirectURIThisInstanceDoesNotList(t *testing.T) {
	t.Parallel()
	served := instance(t, chatGPTCallback)
	section := acceptedOnIndex(t, served.mux)
	for _, vendor := range []string{"claude.ai", "cursor", "vscode"} {
		if strings.Contains(strings.ToLower(section), vendor) {
			t.Fatalf("the index names %s, which this instance does not list:\n%s", vendor, section)
		}
	}
}

func TestIndexOfAnInstanceWithoutTheLoopbackSwitchDoesNotPromiseIt(t *testing.T) {
	t.Parallel()
	served := instanceWithoutLoopback(t, chatGPTCallback)
	section := acceptedOnIndex(t, served.mux)
	if strings.Contains(section, "localhost") || strings.Contains(section, "loopback") {
		t.Fatalf("the index promises loopback:\n%s", section)
	}
	if got := listedOnIndex(section); !slices.Equal(got, []string{chatGPTCallback}) {
		t.Fatalf("the index lists %v:\n%s", got, section)
	}
	wantRefused(t, served.mux, "http://localhost:3118/callback")
}

func TestIndexOfAnInstanceThatAcceptsNoRedirectURISaysSo(t *testing.T) {
	t.Parallel()
	served := instanceWithoutLoopback(t)
	section := acceptedOnIndex(t, served.mux)
	if !strings.Contains(section, indexSaysNone) || strings.Contains(section, "<li>") || strings.Contains(section, indexSaysOthersWait) {
		t.Fatalf("the index of an instance that accepts nothing says:\n%s", section)
	}
}

func TestIndexOfAnInstanceWithOnlyLoopbackListsNoHostedRedirectURI(t *testing.T) {
	t.Parallel()
	served := instance(t)
	section := acceptedOnIndex(t, served.mux)
	if !strings.Contains(section, indexSaysLoopback) || len(listedOnIndex(section)) != 0 || strings.Contains(section, indexSaysNone) {
		t.Fatalf("the index of an instance with only loopback says:\n%s", section)
	}
	wantRefused(t, served.mux, chatGPTCallback)
}
