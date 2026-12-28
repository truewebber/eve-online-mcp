package main

import (
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

const (
	testHMACKeyHex = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	testListen     = "127.0.0.1:8765"
	testPublicURL  = "http://127.0.0.1:8765"
	testInternal   = "127.0.0.1:8766"
	testDatabase   = "postgres://127.0.0.1:5432/eve_mcp"
)

func validConfig() config {
	return config{
		Listen:         testListen,
		InternalListen: testInternal,
		PublicURL:      testPublicURL,
		DatabaseURL:    testDatabase,
		HMACKey:        testHMACKeyHex,
	}
}

func ready(t *testing.T, c *config) {
	t.Helper()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.derive()
}

func TestCallbackURLFromPublicURL(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.PublicURL = "https://eve.example.com/"
	ready(t, &c)
	if c.CallbackURL != "https://eve.example.com/auth/callback" {
		t.Fatalf("callback %q", c.CallbackURL)
	}
}

func TestCallbackURLFromListenIsNotInvented(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.Listen = "127.0.0.1:9000"
	c.PublicURL = "http://127.0.0.1:9000"
	ready(t, &c)
	if c.CallbackURL != "http://127.0.0.1:9000/auth/callback" {
		t.Fatalf("callback %q", c.CallbackURL)
	}
}

func TestPublicURLRequired(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.PublicURL = ""
	if err := c.validate(); !errors.Is(err, errPublicURLRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestListenRequired(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.Listen = ""
	if err := c.validate(); !errors.Is(err, errListenRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestPublicURLHTTPOnPublicHost(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.PublicURL = "http://eve.example.com"
	if err := c.validate(); !errors.Is(err, errPublicURLScheme) {
		t.Fatalf("got %v", err)
	}
}

func TestPublicURLHTTPOnLoopback(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.PublicURL = "http://127.0.0.1:8765"
	ready(t, &c)
	if !c.TrustConnectingIP {
		t.Fatal("loopback bind should trust CF-Connecting-IP")
	}
}

func TestWildcardRedirectRefused(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RedirectsRaw = "https://*.example.com/cb"
	if err := c.validate(); !errors.Is(err, errRedirectWildcard) {
		t.Fatalf("got %v", err)
	}
}

func TestFragmentRedirectRefused(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RedirectsRaw = "https://app.example.com/cb#frag"
	if err := c.validate(); !errors.Is(err, errRedirectFragment) {
		t.Fatalf("got %v", err)
	}
}

func TestRelativeRedirectRefused(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RedirectsRaw = "/callback"
	if err := c.validate(); !errors.Is(err, errRedirectAbsolute) {
		t.Fatalf("got %v", err)
	}
}

func TestExtraRedirectAccepted(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RedirectsRaw = "https://app.example.com/oauth/callback"
	ready(t, &c)
	if len(c.ExtraRedirects) != 1 || c.ExtraRedirects[0] != "https://app.example.com/oauth/callback" {
		t.Fatalf("redirects %v", c.ExtraRedirects)
	}
}

func TestHMACKeyRequired(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.HMACKey = ""
	if err := c.validate(); !errors.Is(err, errHMACRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestHMACKeyTooShort(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.HMACKey = hex.EncodeToString(make([]byte, 16))
	if err := c.validate(); !errors.Is(err, errHMACTooShort) {
		t.Fatalf("got %v", err)
	}
}

func TestHMACKeyNotHex(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.HMACKey = "not-hex"
	if err := c.validate(); !errors.Is(err, errHMACHex) {
		t.Fatalf("got %v", err)
	}
}

func TestNonLoopbackDoesNotTrustCF(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.Listen = "0.0.0.0:8765"
	c.PublicURL = "https://eve.example.com"
	ready(t, &c)
	if c.TrustConnectingIP {
		t.Fatal("wildcard bind must not trust CF-Connecting-IP")
	}
}

func TestRegistryAuthRecordsAccepted(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RegistryRaw = " v=MCPv1; k=ed25519; p=AAAA , v=MCPv1; k=ecdsap384; p=BBBB "
	ready(t, &c)
	if len(c.RegistryAuth) != 2 || c.RegistryAuth[0] != "v=MCPv1; k=ed25519; p=AAAA" {
		t.Fatalf("records %q", c.RegistryAuth)
	}
}

func TestRegistryAuthEmptyMeansNone(t *testing.T) {
	t.Parallel()
	c := validConfig()
	ready(t, &c)
	if c.RegistryAuth != nil {
		t.Fatalf("records %q", c.RegistryAuth)
	}
}

func TestRegistryAuthPrivateKeyRefused(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RegistryRaw = "-----BEGIN PRIVATE KEY-----"
	if err := c.validate(); !errors.Is(err, errRegistryRecord) {
		t.Fatalf("got %v", err)
	}
}

func TestDomainProofsOfTheEnvironmentReachTheHTTPService(t *testing.T) {
	environment(t, "")
	t.Setenv("MCP_REGISTRY_AUTH", "v=MCPv1; k=ed25519; p=AAAA")
	t.Setenv("MCPTRY_VERIFY", " mcptry-verify=dGVzdC12YWx1ZQ\n")
	c, err := readEnv()
	if err != nil {
		t.Fatal(err)
	}
	c.Listen, c.InternalListen, c.PublicURL = testListen, testInternal, testPublicURL
	c.DatabaseURL, c.HMACKey = testDatabase, testHMACKeyHex
	ready(t, &c)
	opts := httpOptions(c, application{}, nil)
	if !slices.Equal(opts.RegistryAuth, []string{"v=MCPv1; k=ed25519; p=AAAA"}) || opts.MCPTryVerify != "mcptry-verify=dGVzdC12YWx1ZQ" {
		t.Fatalf("the HTTP service gets %q and %q", opts.RegistryAuth, opts.MCPTryVerify)
	}
}

func TestWhatIsNotTheMCPTryLineIsRefused(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"the value without its name": "dGVzdC12YWx1ZQ",
		"the name without a value":   "mcptry-verify=",
		"two lines":                  "mcptry-verify=dGVzdC12YWx1ZQ\nmcptry-verify=b3RoZXI",
		"a line with a space":        "mcptry-verify=dGVzdC 12YWx1ZQ",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := validConfig()
			c.MCPTryVerify = raw
			if err := c.validate(); !errors.Is(err, errMCPTryVerify) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestRegistryAuthOverRegistryLimitRefused(t *testing.T) {
	t.Parallel()
	c := validConfig()
	c.RegistryRaw = "v=MCPv1; k=ed25519; p=" + strings.Repeat("A", registryMaxBytes)
	if err := c.validate(); !errors.Is(err, errRegistryTooLong) {
		t.Fatalf("got %v", err)
	}
}

func environment(t *testing.T, loopback string) {
	t.Helper()
	t.Setenv("CLIENT_ID", "client")
	if loopback != "" {
		t.Setenv("ALLOW_LOOPBACK_REDIRECTS", loopback)
	}
}

func TestLoopbackRedirectsAreOffUnlessSwitchedOn(t *testing.T) {
	for loopback, on := range map[string]bool{"": false, "false": false, "true": true} {
		t.Run("ALLOW_LOOPBACK_REDIRECTS="+loopback, func(t *testing.T) {
			environment(t, loopback)
			c, err := readEnv()
			if err != nil || c.LoopbackRedirects != on {
				t.Fatalf("loopback redirects %v, err %v", c.LoopbackRedirects, err)
			}
		})
	}
}

func TestLoopbackSwitchThatIsNotABooleanStopsTheBoot(t *testing.T) {
	environment(t, "sometimes")
	_, err := readEnv()
	if err == nil || !strings.Contains(err.Error(), "LoopbackRedirects") || !strings.Contains(err.Error(), "sometimes") {
		t.Fatalf("got %v", err)
	}
}

func TestRedirectAllowListOfTheEnvironmentReachesTheOAuthServer(t *testing.T) {
	environment(t, "true")
	t.Setenv("EXTRA_REDIRECT_URIS", "https://claude.ai/api/mcp/auth_callback, cursor://anysphere.cursor-mcp/oauth/callback")
	c, err := readEnv()
	if err != nil {
		t.Fatal(err)
	}
	c.Listen, c.InternalListen, c.PublicURL = testListen, testInternal, testPublicURL
	c.DatabaseURL, c.HMACKey = testDatabase, testHMACKeyHex
	ready(t, &c)
	opts := oauthOptions(c)
	want := []string{"https://claude.ai/api/mcp/auth_callback", "cursor://anysphere.cursor-mcp/oauth/callback"}
	if !opts.LoopbackRedirects || !slices.Equal(opts.ExtraRedirects, want) {
		t.Fatalf("the OAuth server gets loopback %v and %v", opts.LoopbackRedirects, opts.ExtraRedirects)
	}
}

func TestValueTheRedirectDocumentOffersPassesTheBootCheck(t *testing.T) {
	t.Parallel()
	doc, err := os.ReadFile("../../docs/REDIRECT_URIS.md")
	if err != nil {
		t.Fatal(err)
	}
	c := validConfig()
	for line := range strings.SplitSeq(string(doc), "\n") {
		if value, ok := strings.CutPrefix(line, "EXTRA_REDIRECT_URIS="); ok {
			c.RedirectsRaw = value
		}
	}
	ready(t, &c)
	if len(c.ExtraRedirects) < 2 || len(c.ExtraRedirects) != strings.Count(c.RedirectsRaw, ",")+1 {
		t.Fatalf("the document's value gives %d redirects: %q", len(c.ExtraRedirects), c.RedirectsRaw)
	}
}
