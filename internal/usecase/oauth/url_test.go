package oauth

import (
	"errors"
	"testing"
)

func TestHostAssemblesURLs(t *testing.T) {
	t.Parallel()
	h := testHost(t)
	if got := h.BaseURL(); got != testPublicURL {
		t.Fatalf("BaseURL %q", got)
	}
	if got := h.URL("oauth", "authorize"); got != "http://127.0.0.1:8765/oauth/authorize" {
		t.Fatalf("authorize %q", got)
	}
	if h.MCPPath() != testMCPPath || h.CallbackURL() != "http://127.0.0.1:8765/auth/callback" {
		t.Fatalf("mcp path %q, callback %q", h.MCPPath(), h.CallbackURL())
	}
	s := &Server{host: h}
	if got := s.ResourceURL(); got != "http://127.0.0.1:8765/mcp" {
		t.Fatalf("resource %q", got)
	}
	if got := s.MetadataURL(); got != "http://127.0.0.1:8765/.well-known/oauth-protected-resource" {
		t.Fatalf("metadata %q", got)
	}
}

func TestHostAssemblesPublicURL(t *testing.T) {
	t.Parallel()
	h, err := NewHost(exampleURL+"/", testMCPPath, "https://eve.example.com/auth/callback")
	if err != nil {
		t.Fatal(err)
	}
	if got := h.BaseURL(); got != exampleURL {
		t.Fatalf("BaseURL %q", got)
	}
	if got := h.URL("oauth", "token"); got != "https://eve.example.com/oauth/token" {
		t.Fatalf("token %q", got)
	}
}

func TestAHostThatCannotAssembleURLsIsRefusedWhenBuilt(t *testing.T) {
	t.Parallel()
	const callback = exampleURL + "/auth/callback"
	for _, tc := range []struct{ publicURL, mcpPath, callbackURL string }{
		{"", testMCPPath, callback},
		{"eve.example.com", testMCPPath, callback},
		{"/relative", testMCPPath, callback},
		{"https://eve.example.com/%zz", testMCPPath, callback},
		{exampleURL, "", callback},
		{exampleURL, testMCPPath, ""},
	} {
		if h, err := NewHost(tc.publicURL, tc.mcpPath, tc.callbackURL); !errors.Is(err, errHostRequired) || h != nil {
			t.Fatalf("%+v: host %v err %v", tc, h, err)
		}
	}
}
