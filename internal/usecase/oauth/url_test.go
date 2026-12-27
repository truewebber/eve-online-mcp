package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostAssemblesURLs(t *testing.T) {
	t.Parallel()
	h := testHost()
	if got := h.BaseURL(); got != testPublicURL {
		t.Fatalf("BaseURL %q", got)
	}
	if got := h.URL("oauth", "authorize"); got != "http://127.0.0.1:8765/oauth/authorize" {
		t.Fatalf("authorize %q", got)
	}
	s := &Server{pub: h}
	if got := s.ResourceURL(); got != "http://127.0.0.1:8765/mcp" {
		t.Fatalf("resource %q", got)
	}
	if got := s.MetadataURL(); got != "http://127.0.0.1:8765/.well-known/oauth-protected-resource" {
		t.Fatalf("metadata %q", got)
	}
	meta := s.AuthServerMeta()
	if meta.AuthorizationEndpoint != "http://127.0.0.1:8765/oauth/authorize" {
		t.Fatalf("meta authorize %q", meta.AuthorizationEndpoint)
	}
	if meta.TokenEndpoint != "http://127.0.0.1:8765/oauth/token" {
		t.Fatalf("meta token %q", meta.TokenEndpoint)
	}
	if meta.RegistrationEndpoint != "http://127.0.0.1:8765/oauth/register" {
		t.Fatalf("meta register %q", meta.RegistrationEndpoint)
	}
}

func TestHostAssemblesPublicURL(t *testing.T) {
	t.Parallel()
	h := Host{PublicURL: "https://eve.example.com/", MCPPath: "/mcp", CallbackURL: "https://eve.example.com/auth/callback"}
	if got := h.BaseURL(); got != "https://eve.example.com" {
		t.Fatalf("BaseURL %q", got)
	}
	if got := h.URL("oauth", "token"); got != "https://eve.example.com/oauth/token" {
		t.Fatalf("token %q", got)
	}
}

func TestASMetadataOmitsJWKSURI(t *testing.T) {
	t.Parallel()
	s := &Server{pub: testHost()}
	rec := httptest.NewRecorder()
	s.ServeASMeta(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if v, ok := doc["jwks_uri"]; ok {
		t.Fatalf("jwks_uri %q: tokens are opaque, there is no JWKS to point at", v)
	}
	if doc["issuer"] != testPublicURL || doc["token_endpoint"] != "http://127.0.0.1:8765/oauth/token" {
		t.Fatalf("metadata lost its fields: %v", doc)
	}
}
