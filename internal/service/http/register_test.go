package httpsvc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	agentUserAgent    = "example-agent/1.0"
	msgRefused        = "oauth: client registration refused"
	msgFailed         = "oauth: client registration failed"
	msgAuthorizeNo    = "oauth: authorize refused"
	reasonNotOnList   = "no redirect_uri is on the allow-list"
	reasonNoRedirects = "redirect_uris is missing, empty or not a list"
	reasonNotJSON     = "the body is not a JSON object"
	reasonTooLarge    = "the body is larger than 64 KiB"
	logLineCeiling    = 4 << 10
	logArgsMax        = 8
)

type logLine struct {
	level, msg string
	text       string // the fields as the log would print them
}

type logBook struct {
	mu    sync.Mutex
	lines []logLine
}

func (b *logBook) add(level, msg string, kv []any) {
	fields := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			continue
		}
		if err, ok := kv[i+1].(error); ok {
			fields[key] = err.Error()

			continue
		}
		fields[key] = kv[i+1]
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		raw = []byte(err.Error())
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, logLine{level: level, msg: msg, text: string(raw)})
}

func (b *logBook) only(t *testing.T) logLine {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) != 1 {
		t.Fatalf("want one log line, got %+v", b.lines)
	}

	return b.lines[0]
}

type bookedLogger struct {
	logger *mocks.MockLogger
	book   *logBook
}

func recordingLogger(ctrl *gomock.Controller) bookedLogger {
	book := &logBook{}
	l := mocks.NewMockLogger(ctrl)
	for n := range logArgsMax + 1 {
		args := make([]any, n)
		for i := range args {
			args[i] = gomock.Any()
		}
		l.EXPECT().Info(gomock.Any(), args...).Do(func(msg string, kv ...any) { book.add("info", msg, kv) }).AnyTimes()
		l.EXPECT().Error(gomock.Any(), args...).Do(func(msg string, kv ...any) { book.add("error", msg, kv) }).AnyTimes()
	}

	return bookedLogger{logger: l, book: book}
}

type registerDesk struct {
	mux     *http.ServeMux
	clients *mocks.MockOauthclientRepository
	log     *logBook
}

// openRegisterDesk takes the instance's EXTRA_REDIRECT_URIS; its ALLOW_LOOPBACK_REDIRECTS is true.
func openRegisterDesk(t *testing.T, extra ...string) registerDesk {
	t.Helper()
	ctrl := gomock.NewController(t)
	booked := recordingLogger(ctrl)
	desk := registerDesk{mux: http.NewServeMux(), clients: mocks.NewMockOauthclientRepository(ctrl), log: booked.book}
	mountPublic(apiOver(t, apiParts{
		publicURL: issuer, logger: booked.logger, logins: mocks.NewMockLoginstateRepository(ctrl),
		sso: mocks.NewMockSSOClient(ctrl), chars: mocks.NewMockCharacterRepository(ctrl),
		codes: mocks.NewMockAuthcodeRepository(ctrl), clients: desk.clients, extra: extra, loopback: true,
	}), desk.mux)

	return desk
}

func (d registerDesk) register(t *testing.T, body, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/oauth/register", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", agentUserAgent)
	req.Header.Set("Authorization", "Bearer initial-access-token-value")
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)

	return rec
}

// What a client sends, what it gets back, and what the operator can read in the log afterwards.
type refusal struct {
	name        string
	body        string
	contentType string
	code        string
	reason      string
	logHas      []string
	logLacks    []string
}

func refusals() []refusal {
	return slices.Concat(redirectRefusals(), metadataRefusals())
}

func redirectRefusals() []refusal {
	return []refusal{
		{
			name: "ChatGPT on an instance that has not added its callback",
			body: `{"client_name":"ChatGPT","redirect_uris":["` + chatGPTCallback + `"],` +
				`"grant_types":["authorization_code","refresh_token"],"response_types":["code"],"token_endpoint_auth_method":"none"}`,
			contentType: contentJSON, code: codeInvalidRedirect, reason: reasonNotOnList,
			logHas: []string{chatGPTCallback, `"client_name":"ChatGPT"`, `"token_endpoint_auth_method":"none"`, `"refresh_token"`},
		},
		{
			name:        "claude.ai on an instance that does not list its callback",
			body:        `{"client_name":"Claude","redirect_uris":["https://claude.ai/api/mcp/auth_callback"]}`,
			contentType: contentJSON, code: codeInvalidRedirect, reason: reasonNotOnList,
			logHas: []string{"https://claude.ai/api/mcp/auth_callback", `"client_name":"Claude"`},
		},
		{
			name: "a client that sends secrets along",
			body: `{"redirect_uris":["https://client.example.org/callback","https://client.example.org/callback2"],` +
				`"client_name":"My Example Client","token_endpoint_auth_method":"client_secret_basic",` +
				`"logo_uri":"https://client.example.org/logo.png","example_extension_parameter":"example_value",` +
				`"software_statement":"eyJhbGciOiJSUzI1NiJ9.statement.signature","client_secret":"s3cr3t-value",` +
				`"registration_access_token":"reg-token-value","nested":{"refresh_token":"nested-token-value"}}`,
			contentType: contentJSON, code: codeInvalidRedirect, reason: reasonNotOnList,
			logHas: []string{
				"https://client.example.org/callback2", `"token_endpoint_auth_method":"client_secret_basic"`,
				`"example_extension_parameter":"example_value"`, `"software_statement":"[redacted]"`, `"client_secret":"[redacted]"`,
			},
			logLacks: []string{"statement.signature", "s3cr3t-value", "reg-token-value", "nested-token-value"},
		},
		{
			name:        "a client name ten thousand characters long",
			body:        `{"redirect_uris":["` + chatGPTCallback + `"],"client_name":"` + strings.Repeat("A", 10_000) + `"}`,
			contentType: contentJSON, code: codeInvalidRedirect, reason: reasonNotOnList,
			logHas: []string{chatGPTCallback, logCut}, logLacks: []string{strings.Repeat("A", logTextMax+1)},
		},
	}
}

func metadataRefusals() []refusal {
	return []refusal{
		{
			name:        "a client that sends no redirect_uris",
			body:        `{"client_name":"Some Agent"}`,
			contentType: contentJSON, code: codeInvalidMetadata, reason: reasonNoRedirects,
			logHas: []string{`"client_name":"Some Agent"`},
		},
		{
			name:        "a scanner that posts a form",
			body:        `client_name=scanner&redirect_uris=https%3A%2F%2Fevil.example%2Fcb`,
			contentType: "application/x-www-form-urlencoded", code: codeInvalidMetadata, reason: reasonNotJSON,
			logHas: []string{`"content_type":"application/x-www-form-urlencoded"`, `"request":{}`},
		},
		{
			name:        "a body past the size ceiling",
			body:        `{"redirect_uris":["` + chatGPTCallback + `"],"client_name":"` + strings.Repeat("A", 64<<10) + `"}`,
			contentType: contentJSON, code: codeInvalidMetadata, reason: reasonTooLarge,
			logHas: []string{`"request":{}`}, logLacks: []string{"AAAA"},
		},
	}
}

func TestRefusedRegistrationIsLoggedWithItsReasonAndParameters(t *testing.T) {
	t.Parallel()
	for _, tc := range refusals() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			desk := openRegisterDesk(t)
			rec := desk.register(t, tc.body, tc.contentType)
			if rec.Code != http.StatusBadRequest || strings.TrimSpace(rec.Body.String()) != `{"error":"`+tc.code+`"}` {
				t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
			}
			line := desk.log.only(t)
			if line.level != "info" || line.msg != msgRefused {
				t.Fatalf("%+v", line)
			}
			want := append([]string{`"reason":"` + tc.reason + `"`, `"user_agent":"` + agentUserAgent + `"`, `"ip":"192.0.2.1"`}, tc.logHas...)
			for _, part := range want {
				if !strings.Contains(line.text, part) {
					t.Fatalf("log lacks %s: %s", part, line.text)
				}
			}
			for _, part := range append([]string{"initial-access-token-value"}, tc.logLacks...) {
				if strings.Contains(line.text, part) {
					t.Fatalf("log holds %s: %s", part, line.text)
				}
			}
			if len(line.text) > logLineCeiling {
				t.Fatalf("log line of %d bytes", len(line.text))
			}
		})
	}
}

func TestRegistrationWithAnAllowedCallbackLogsNoRefusal(t *testing.T) {
	t.Parallel()
	desk := openRegisterDesk(t, chatGPTCallback)
	desk.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(nil)
	rec := desk.register(t, `{"client_name":"ChatGPT","redirect_uris":["`+chatGPTCallback+`"]}`, contentJSON)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), chatGPTCallback) {
		t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
	}
	desk.log.mu.Lock()
	defer desk.log.mu.Unlock()
	if len(desk.log.lines) != 0 {
		t.Fatalf("logged %+v", desk.log.lines)
	}
}

func TestRegistrationThatCannotBeStoredIsLoggedAsAFailure(t *testing.T) {
	t.Parallel()
	desk := openRegisterDesk(t)
	desk.clients.EXPECT().Upsert(gomock.Any(), gomock.Any()).Return(errUnexpected)
	rec := desk.register(t, `{"client_name":"Cursor","redirect_uris":["http://127.0.0.1:3118/callback"]}`, contentJSON)
	if rec.Code != http.StatusInternalServerError || strings.TrimSpace(rec.Body.String()) != `{"error":"server_error"}` {
		t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
	}
	line := desk.log.only(t)
	if line.level != "error" || line.msg != msgFailed {
		t.Fatalf("%+v", line)
	}
	for _, part := range []string{errUnexpected.Error(), "http://127.0.0.1:3118/callback", `"client_name":"Cursor"`, agentUserAgent} {
		if !strings.Contains(line.text, part) {
			t.Fatalf("log lacks %s: %s", part, line.text)
		}
	}
}

func TestAuthorizeWithACallbackOffTheListIsLogged(t *testing.T) {
	t.Parallel()
	desk := openRegisterDesk(t)
	q := url.Values{
		paramClientID: {"abc123"}, paramRedirectURI: {chatGPTCallback},
		"code_challenge": {testChallenge}, "response_type": {paramCode},
	}
	target := url.URL{Path: "/oauth/authorize", RawQuery: q.Encode()}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target.String(), nil)
	req.Header.Set("User-Agent", agentUserAgent)
	rec := httptest.NewRecorder()
	desk.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
	}
	line := desk.log.only(t)
	if line.msg != msgAuthorizeNo {
		t.Fatalf("%+v", line)
	}
	for _, part := range []string{chatGPTCallback, `"client_id":"abc123"`, agentUserAgent} {
		if !strings.Contains(line.text, part) {
			t.Fatalf("log lacks %s: %s", part, line.text)
		}
	}
}
