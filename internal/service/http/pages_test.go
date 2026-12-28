package httpsvc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShortGrantNamesMissingScopes(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	shortGrant(rec, []string{"esi-mail.send_mail.v1"})
	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(body, "esi-mail.send_mail.v1") {
		t.Fatalf("missing identifier: %s", body)
	}
	if !strings.Contains(body, "developers.eveonline.com") {
		t.Fatalf("fix place: %s", body)
	}
	for _, leak := range []string{"oauth:", "wrap(", "sso:", "invalid_grant"} {
		if strings.Contains(body, leak) {
			t.Fatalf("leaked %q: %s", leak, body)
		}
	}
}

func TestEveryPageCarriesTheCCPNotice(t *testing.T) {
	t.Parallel()
	index := httptest.NewRecorder()
	page(index, indexTitle, "", "<h1>EVE MCP</h1>")
	failure := httptest.NewRecorder()
	writePage(failure, errLoginFailed, "")
	for name, body := range map[string]string{"a page": index.Body.String(), "an error page": failure.Body.String()} {
		for _, part := range []string{"<footer>", "trademarks of CCP hf.", "not affiliated with or endorsed by CCP hf."} {
			if !strings.Contains(body, part) {
				t.Fatalf("%s lacks %q: %s", name, part, body)
			}
		}
	}
}
