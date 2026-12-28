package httpsvc

import (
	"encoding/binary"
	"encoding/xml"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/docs"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

func discoveryMux(t *testing.T) *http.ServeMux {
	t.Helper()
	ctrl := gomock.NewController(t)
	h := callbackAPI(t, mocks.QuietLogger(ctrl), mocks.NewMockLoginstateRepository(ctrl),
		mocks.NewMockSSOClient(ctrl), mocks.NewMockCharacterRepository(ctrl), mocks.NewMockAuthcodeRepository(ctrl))
	mux := http.NewServeMux()
	h.Mount(mux)

	return mux
}

func getDiscovery(t *testing.T, mux *http.ServeMux, target, contentType string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", target, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, contentType) {
		t.Fatalf("%s: content type %q", target, got)
	}

	return rec.Body.String()
}

func getCrawlerDoc(t *testing.T, mux *http.ServeMux, target, contentType string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodHead, target, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") == "" {
		t.Fatalf("%s: HEAD status %d, cache-control %q", target, rec.Code, rec.Header().Get("Cache-Control"))
	}

	return getDiscovery(t, mux, target, contentType)
}

func TestRobotsClosesMachineRoutesAndNamesSitemap(t *testing.T) {
	t.Parallel()
	body := getCrawlerDoc(t, discoveryMux(t), "/robots.txt", "text/plain")
	for _, want := range []string{
		"User-agent: *",
		"Disallow: /auth/",
		"Disallow: /oauth/",
		"Disallow: /mcp\n",
		"Sitemap: http://127.0.0.1:8765/sitemap.xml",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Disallow: /\n") {
		t.Fatalf("whole site closed:\n%s", body)
	}
}

func TestSitemapListsOnlyIndexableAbsoluteURLs(t *testing.T) {
	t.Parallel()
	body := getCrawlerDoc(t, discoveryMux(t), "/sitemap.xml", "application/xml")
	var set sitemapSet
	if err := xml.Unmarshal([]byte(body), &set); err != nil {
		t.Fatalf("parse: %v\n%s", err, body)
	}
	if set.XMLNS != sitemapNamespace {
		t.Fatalf("namespace %q", set.XMLNS)
	}
	got := make([]string, 0, len(set.URLs))
	for _, u := range set.URLs {
		got = append(got, u.Loc)
	}
	want := []string{"http://127.0.0.1:8765/", "http://127.0.0.1:8765/llms.txt", "http://127.0.0.1:8765/llms-full.txt"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("locs %v, want %v", got, want)
	}
}

func TestLLMsTxtFollowsFormatAndNamesThisEndpoint(t *testing.T) {
	t.Parallel()
	body := getCrawlerDoc(t, discoveryMux(t), "/llms.txt", "text/plain")
	if !strings.HasPrefix(body, "# EVE MCP\n\n> ") {
		t.Fatalf("llms.txt must open with H1 and a blockquote:\n%s", body)
	}
	for _, want := range []string{
		"MCP endpoint: http://127.0.0.1:8765/mcp",
		"claude mcp add --transport http eve http://127.0.0.1:8765/mcp",
		"## Docs",
		"https://github.com/truewebber/eve-online-mcp/blob/master/docs/TOOLS.md",
		"## Optional",
		"http://127.0.0.1:8765/.well-known/oauth-protected-resource",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<no value>") {
		t.Fatalf("unfilled template field:\n%s", body)
	}
}

func TestIndexAdvertisesDiscoveryAndCallbackPagesAreNoIndex(t *testing.T) {
	t.Parallel()
	mux := discoveryMux(t)
	index := getDiscovery(t, mux, "/", "text/html")
	for _, want := range []string{
		`<link rel=canonical href="http://127.0.0.1:8765/">`,
		`href="http://127.0.0.1:8765/llms.txt"`,
		`<meta name=description`,
		`<meta property="og:image" content="http://127.0.0.1:8765/og.png">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<link rel=icon type="image/svg+xml" href="http://127.0.0.1:8765/favicon.svg">`,
		`<link rel=apple-touch-icon href="http://127.0.0.1:8765/apple-touch-icon.png">`,
	} {
		if !strings.Contains(index, want) {
			t.Fatalf("index missing %q:\n%s", want, index)
		}
	}
	if strings.Contains(index, "noindex") {
		t.Fatalf("index is noindex:\n%s", index)
	}
	rec := httptest.NewRecorder()
	writePage(rec, errLoginFailed, "")
	if !strings.Contains(rec.Body.String(), headNoIndex) {
		t.Fatalf("error page indexable:\n%s", rec.Body.String())
	}
}

const (
	pngType  = "image/png"
	pngMagic = "\x89PNG"
)

func TestAssetsServeRealImages(t *testing.T) {
	t.Parallel()
	mux := discoveryMux(t)
	for _, tc := range []struct {
		target, contentType string
		magic               string
	}{
		{"/favicon.ico", "image/x-icon", "\x00\x00\x01\x00"},
		{"/icon.png", pngType, pngMagic},
		{"/apple-touch-icon.png", pngType, pngMagic},
		{"/og.png", pngType, pngMagic},
		{"/icon.svg", "image/svg+xml", "<svg"},
		{"/favicon.svg", "image/svg+xml", "<svg"},
	} {
		body := getCrawlerDoc(t, mux, tc.target, tc.contentType)
		if !strings.HasPrefix(body, tc.magic) {
			t.Fatalf("%s: not a %s", tc.target, tc.contentType)
		}
	}
}

func TestLLMsFullTxtCarriesTheCatalogAndAuth(t *testing.T) {
	t.Parallel()
	body := getCrawlerDoc(t, discoveryMux(t), "/llms-full.txt", "text/plain")
	if !strings.HasPrefix(body, "# EVE MCP\n\n> ") {
		t.Fatalf("does not open with llms.txt:\n%.200s", body)
	}
	for _, part := range []string{docs.Tools, docs.Auth} {
		if part == "" || !strings.Contains(body, part) {
			t.Fatalf("embedded doc missing (%d bytes)", len(part))
		}
	}
}

func TestSecurityTxtIsRFC9116(t *testing.T) {
	t.Parallel()
	body := getCrawlerDoc(t, discoveryMux(t), "/.well-known/security.txt", "text/plain")
	fields := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		name, value, ok := strings.Cut(line, ": ")
		if !ok {
			t.Fatalf("bad line %q", line)
		}
		fields[name] = value
	}
	if fields["Contact"] != "https://github.com/truewebber/eve-online-mcp/security/advisories/new" {
		t.Fatalf("contact %q", fields["Contact"])
	}
	if fields["Canonical"] != "http://127.0.0.1:8765/.well-known/security.txt" {
		t.Fatalf("canonical %q", fields["Canonical"])
	}
	if _, err := time.Parse(time.RFC3339, fields["Expires"]); err != nil {
		t.Fatalf("expires %q: %v", fields["Expires"], err)
	}
}

func TestMCPRegistryAuthServesTheConfiguredProof(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	discoveryMux(t).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/mcp-registry-auth", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != testRegistryProof+"\n" {
		t.Fatalf("status %d, proof %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != noStore {
		t.Fatalf("cache-control %q: a cached proof fails the next release's login", got)
	}
}

func TestTheMCPTryFileIsTheConfiguredLine(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	discoveryMux(t).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/mcptry-verify.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != testMCPTryVerify+"\n" {
		t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != textPlain {
		t.Fatalf("content-type %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != noStore {
		t.Fatalf("cache-control %q", got)
	}
}

func TestAnInstanceThatIsNotVerifiedAtMCPTryHasNoSuchFile(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/mcptry-verify.txt", nil)
	h := plainAPI(t)
	h.mcptryVerify = ""
	h.GetMCPTryVerify(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != noStore {
		t.Fatalf("status %d, cache-control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestMCPRegistryAuthUnsetIs404(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/mcp-registry-auth", nil)
	h := plainAPI(t)
	h.registryAuth = nil
	h.GetMCPRegistryAuth(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != noStore {
		t.Fatalf("status %d, cache-control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestGeneratedSVGsMatchTheSources(t *testing.T) {
	t.Parallel()
	for path, embedded := range map[string]string{
		"../../../docs/assets/icon.svg":    iconSVG,
		"../../../docs/assets/favicon.svg": faviconSVG,
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if string(raw) != embedded {
			t.Fatalf("%s changed since assets.gen.go was generated: run make assets", path)
		}
	}
}

func TestGeneratedPNGsHaveTheirSizes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		body          string
		width, height int
	}{
		"icon.png":             {iconPNG, 512, 512},
		"apple-touch-icon.png": {appleTouchIconPNG, 180, 180},
		"og.png":               {openGraphPNG, 1200, 630},
	} {
		cfg, err := png.DecodeConfig(strings.NewReader(tc.body))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.Width != tc.width || cfg.Height != tc.height {
			t.Fatalf("%s is %dx%d, want %dx%d", name, cfg.Width, cfg.Height, tc.width, tc.height)
		}
	}
}

func TestGeneratedFaviconPacksThreeSizes(t *testing.T) {
	t.Parallel()
	const (
		headerLen = 6
		entryLen  = 16
	)
	ico := []byte(faviconICO)
	if len(ico) < headerLen || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		t.Fatalf("not an .ico")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	got := map[int]bool{}
	for i := range count {
		entry := ico[headerLen+i*entryLen:]
		width, height := int(entry[0]), int(entry[1])
		length := binary.LittleEndian.Uint32(entry[8:12])
		offset := binary.LittleEndian.Uint32(entry[12:16])
		if width != height || length == 0 || int(offset)+int(length) > len(ico) {
			t.Fatalf("frame %d: %dx%d, %d bytes at %d of %d", i, width, height, length, offset, len(ico))
		}
		got[width] = true
	}
	if !got[16] || !got[32] || !got[48] || count != 3 {
		t.Fatalf("sizes %v", got)
	}
}

func TestSecurityTxtExpiresOneMonthFromTodayUTC(t *testing.T) {
	t.Parallel()
	moscow := time.FixedZone("MSK", 3*60*60)
	for _, tc := range []struct{ now, want string }{
		{"2026-12-20T15:04:05Z", "2027-01-20T00:00:00Z"},
		{"2026-01-31T23:59:59Z", "2026-02-28T00:00:00Z"},
		{"2028-01-31T10:00:00Z", "2028-02-29T00:00:00Z"},
		{"2026-03-31T00:00:00Z", "2026-04-30T00:00:00Z"},
	} {
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := securityTxtExpires(now).Format(time.RFC3339); got != tc.want {
			t.Fatalf("%s: got %s, want %s", tc.now, got, tc.want)
		}
	}
	lateEvening := time.Date(2026, 12, 21, 1, 30, 0, 0, moscow)
	if got := securityTxtExpires(lateEvening).Format(time.RFC3339); got != "2027-01-20T00:00:00Z" {
		t.Fatalf("UTC day of %s: got %s", lateEvening, got)
	}
}
