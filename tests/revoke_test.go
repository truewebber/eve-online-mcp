package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	nhttp "net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/truewebber/gopkg/log"
	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	ssohttp "github.com/truewebber/eve-online-mcp/internal/adapter/sso/http"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso/http/ssotest"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres"
	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
)

const (
	eveClientID     = "eve-app"
	eveClientSecret = "eve-app-secret"
	mcpRedirect     = "http://127.0.0.1:7777/callback"
	mcpVerifier     = "the-mcp-client-keeps-this-verifier-to-itself"
	ownerHash       = "owner-of-the-fixture-pilot"
	toolLogout      = "eve_auth_logout"
	toolOverview    = "eve_character_overview"
	formClientID    = "client_id"
	paramCode       = "code"
	withSecret      = "with CLIENT_SECRET"
	withoutSecret   = "without CLIENT_SECRET"

	sessionsOfSQL = `
		SELECT revoked_at IS NOT NULL, refresh_token IS NULL
		FROM sessions WHERE character_id = $1 ORDER BY id`
	liveTokenSQL   = `SELECT refresh_token FROM sessions WHERE character_id = $1 AND revoked_at IS NULL`
	softDeletedSQL = `SELECT deleted_at IS NOT NULL FROM characters WHERE character_id = $1`
	ownerHashSQL   = `SELECT owner_hash FROM characters WHERE character_id = $1`
)

type ccpEnv struct {
	server   *httptest.Server
	ccp      *ssotest.CCP
	db       *postgres.DB
	logged   *mocks.RecordedLogger
	browser  *nhttp.Client
	clientID string
}

func ssoAtCCP(t *testing.T, ccp *ssotest.CCP, host *oauth.Host, clientSecret string, logger log.Logger) sso.Client {
	t.Helper()
	ssoClient, err := ssohttp.New(sso.Options{
		ClientID:     eveClientID,
		ClientSecret: clientSecret,
		CallbackURL:  host.CallbackURL(),
		UserAgent:    testUserAgent,
		Scopes:       write.RequestedScopes(),
	}, &nhttp.Client{Transport: ccp}, logger)
	if err != nil {
		t.Fatal(err)
	}

	return ssoClient
}

func openAtCCP(t *testing.T, clientSecret string) *ccpEnv {
	t.Helper()
	logged := mocks.RecordingLogger(gomock.NewController(t))
	logger := logged.Logger
	db := openThrowaway(t, logger)
	recorded := esitest.Recorded(t)
	ccp, err := ssotest.New()
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewUnstartedServer(nhttp.NotFoundHandler())
	baseURL := url.URL{Scheme: "http", Host: hs.Listener.Addr().String()}
	host, err := oauth.NewHost(baseURL.String(), "/mcp", baseURL.JoinPath("auth", "callback").String())
	if err != nil {
		t.Fatal(err)
	}
	server := wire(t, wireIn{
		db: db, host: host, logger: logger,
		httpClient: &nhttp.Client{Transport: recorded},
		sso:        ssoAtCCP(t, ccp, host, clientSecret, logger), loopbackRedirects: true,
	})
	hs.Config.Handler = mcpMux(t, server, logger)
	hs.Start()
	t.Cleanup(hs.Close)
	e := &ccpEnv{
		server: hs, ccp: ccp, db: db, logged: logged,
		browser: &nhttp.Client{CheckRedirect: func(*nhttp.Request, []*nhttp.Request) error {
			return nhttp.ErrUseLastResponse
		}},
	}
	e.clientID = e.register(t)

	return e
}

func fixturePilot(owner string) ssotest.Pilot {
	return ssotest.Pilot{
		CharacterID: esitest.FixtureCharacterID, Name: fixtureName, Owner: owner,
		Scopes: write.RequestedScopes(),
	}
}

func (e *ccpEnv) register(t *testing.T) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"client_name": "tests", "redirect_uris": []string{mcpRedirect}})
	if err != nil {
		t.Fatal(err)
	}
	req, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodPost, endpoint(t, e.server, "/oauth/register").String(), strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	var registered struct {
		ClientID string `json:"client_id"`
	}
	e.do(t, req, nhttp.StatusCreated, &registered)
	if registered.ClientID == "" {
		t.Fatal("no client_id")
	}

	return registered.ClientID
}

func (e *ccpEnv) authorize(t *testing.T, pilot ssotest.Pilot) string {
	t.Helper()
	challenge := sha256.Sum256([]byte(mcpVerifier))
	toCCP := e.redirect(t, "/oauth/authorize", url.Values{
		"response_type":         {paramCode},
		formClientID:            {e.clientID},
		"redirect_uri":          {mcpRedirect},
		"state":                 {"mcp-state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	})
	if toCCP.Host != ssotest.Host {
		t.Fatalf("authorize redirects to %s", toCCP)
	}
	toClient := e.redirect(t, "/auth/callback", url.Values{
		paramCode: {e.ccp.LogInCode(pilot)},
		"state":   {toCCP.Query().Get("state")},
	})
	code := toClient.Query().Get(paramCode)
	if code == "" {
		t.Fatalf("callback redirects to %s", toClient)
	}

	return code
}

func (e *ccpEnv) exchange(t *testing.T, code string) *mcp.ClientSession {
	t.Helper()

	return connect(t, endpoint(t, e.server, "/mcp").String(), e.accessToken(t, code))
}

// accessToken is what the MCP client gets for the code the sign-in ended with.
func (e *ccpEnv) accessToken(t *testing.T, code string) string {
	t.Helper()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		paramCode:       {code},
		"code_verifier": {mcpVerifier},
		"redirect_uri":  {mcpRedirect},
		formClientID:    {e.clientID},
	}
	req, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodPost, endpoint(t, e.server, "/oauth/token").String(), strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tokens struct {
		AccessToken string `json:"access_token"`
	}
	e.do(t, req, nhttp.StatusOK, &tokens)
	if tokens.AccessToken == "" {
		t.Fatal("no access_token")
	}

	return tokens.AccessToken
}

func (e *ccpEnv) signIn(t *testing.T, pilot ssotest.Pilot) *mcp.ClientSession {
	t.Helper()

	return e.exchange(t, e.authorize(t, pilot))
}

func (e *ccpEnv) redirect(t *testing.T, path string, query url.Values) *url.URL {
	t.Helper()
	u := endpoint(t, e.server, path)
	u.RawQuery = query.Encode()
	req, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodGet, u.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := e.browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != nhttp.StatusFound {
		t.Fatalf("%s answered %d", path, resp.StatusCode)
	}
	to, err := resp.Location()
	if err != nil {
		t.Fatal(err)
	}

	return to
}

func (e *ccpEnv) do(t *testing.T, req *nhttp.Request, status int, into any) {
	t.Helper()
	resp, err := e.browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		t.Fatalf("%s answered %d", req.URL.Path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		t.Fatal(err)
	}
}

type sessionRow struct {
	revoked   bool
	tokenGone bool
}

func (e *ccpEnv) sessions(t *testing.T) []sessionRow {
	t.Helper()
	rows, err := e.db.Pool().Query(t.Context(), sessionsOfSQL, esitest.FixtureCharacterID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []sessionRow
	for rows.Next() {
		var row sessionRow
		if err := rows.Scan(&row.revoked, &row.tokenGone); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return out
}

func (e *ccpEnv) liveToken(t *testing.T) string {
	t.Helper()
	var token string
	if err := e.db.Pool().QueryRow(t.Context(), liveTokenSQL, esitest.FixtureCharacterID).Scan(&token); err != nil {
		t.Fatal(err)
	}

	return token
}

func (e *ccpEnv) softDeleted(t *testing.T) bool {
	t.Helper()
	var deleted bool
	if err := e.db.Pool().QueryRow(t.Context(), softDeletedSQL, esitest.FixtureCharacterID).Scan(&deleted); err != nil {
		t.Fatal(err)
	}

	return deleted
}

func logout(t *testing.T, conn *mcp.ClientSession) {
	t.Helper()
	res, err := conn.CallTool(t.Context(), &mcp.CallToolParams{Name: toolLogout})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || !strings.Contains(toolText(res), fixtureName) {
		t.Fatalf("logout answered %s", toolText(res))
	}
}

func (e *ccpEnv) assertEVERefreshWorks(t *testing.T, conn *mcp.ClientSession) {
	t.Helper()
	before := e.ccp.Refreshes(esitest.FixtureCharacterID)
	res, err := conn.CallTool(t.Context(), &mcp.CallToolParams{Name: toolOverview})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || !strings.Contains(toolText(res), fixtureName) {
		t.Fatalf("overview answered %s", toolText(res))
	}
	if after := e.ccp.Refreshes(esitest.FixtureCharacterID); after != before+1 {
		t.Fatalf("CCP refreshed the character's token %d times during the call, want 1", after-before)
	}
}

func (e *ccpEnv) assertPredecessorRevokedAndNothingSent(t *testing.T) {
	t.Helper()
	want := []sessionRow{{revoked: true, tokenGone: true}, {revoked: false, tokenGone: false}}
	got := e.sessions(t)
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("sessions %+v, want %+v", got, want)
	}
	if sent := e.ccp.Revokes(); len(sent) != 0 {
		t.Fatalf("revoke requests: %+v", sent)
	}
}

// How the server names itself to CCP: a confidential client in the Authorization header, a public one in the body.
type revokeAuth struct {
	name          string
	secret        string
	authorization string
	formClientID  string
}

func checkOneRevokeOf(t *testing.T, sent []ssotest.RevokeRequest, token string, want revokeAuth) {
	t.Helper()
	if len(sent) != 1 {
		t.Fatalf("revoke requests: %+v", sent)
	}
	if !sent[0].Accepted {
		t.Error("CCP did not accept the revoke")
	}
	if sent[0].Authorization != want.authorization {
		t.Errorf("Authorization %q, want %q", sent[0].Authorization, want.authorization)
	}
	if got := strings.Join(sent[0].Form[formClientID], ","); got != want.formClientID {
		t.Errorf("client_id in the body %q, want %q", got, want.formClientID)
	}
	if sent[0].Form.Get("token") != token || sent[0].Form.Get("token_type_hint") != "refresh_token" {
		t.Errorf("body %+v", sent[0].Form)
	}
}

func TestSigningOutEndsTheGrantAtCCP(t *testing.T) {
	t.Parallel()
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(eveClientID+":"+eveClientSecret))
	for _, tc := range []revokeAuth{
		{name: withSecret, secret: eveClientSecret, authorization: basic, formClientID: ""},
		{name: withoutSecret, secret: "", authorization: "", formClientID: eveClientID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := openAtCCP(t, tc.secret)
			conn := e.signIn(t, fixturePilot(ownerHash))
			token := e.liveToken(t)
			logout(t, conn)
			checkOneRevokeOf(t, e.ccp.Revokes(), token, tc)
			if left := e.ccp.LiveGrants(esitest.FixtureCharacterID); left != 0 {
				t.Errorf("grants left at CCP: %d", left)
			}
			if got := e.sessions(t); len(got) != 1 || !got[0].revoked || !got[0].tokenGone {
				t.Errorf("sessions %+v", got)
			}
			if !e.softDeleted(t) {
				t.Error("the character is not soft-deleted")
			}
		})
	}
}

func TestSigningInAgainKeepsTheNewSessionWorking(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, secret string }{
		{name: withSecret, secret: eveClientSecret},
		{name: withoutSecret, secret: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := openAtCCP(t, tc.secret)
			e.signIn(t, fixturePilot(ownerHash))
			again := e.signIn(t, fixturePilot(ownerHash))
			e.assertPredecessorRevokedAndNothingSent(t)
			e.assertEVERefreshWorks(t, again)
		})
	}
}

func TestACharacterMovedToAnotherEVEAccountSignsIn(t *testing.T) {
	t.Parallel()
	const buyer = "owner-who-bought-the-pilot"
	e := openAtCCP(t, eveClientSecret)
	e.signIn(t, fixturePilot(ownerHash))
	moved := e.signIn(t, fixturePilot(buyer))
	var owner string
	if err := e.db.Pool().QueryRow(t.Context(), ownerHashSQL, esitest.FixtureCharacterID).Scan(&owner); err != nil || owner != buyer {
		t.Fatalf("owner_hash %q err %v", owner, err)
	}
	e.assertPredecessorRevokedAndNothingSent(t)
	e.assertEVERefreshWorks(t, moved)
}

func TestSigningOutSucceedsWhenCCPDoesNotAcceptTheRevoke(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		breakCCP func(*ssotest.CCP)
		logSays  string
	}{
		{name: "cannot be reached", breakCCP: (*ssotest.CCP).RevokeUnreachable, logSays: ssotest.ErrUnreachable.Error()},
		{name: "answers 400", breakCCP: func(c *ssotest.CCP) { c.RevokeAnswers(nhttp.StatusBadRequest) }, logSays: "status 400"},
		{name: "answers 503", breakCCP: func(c *ssotest.CCP) { c.RevokeAnswers(nhttp.StatusServiceUnavailable) }, logSays: "status 503"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := openAtCCP(t, eveClientSecret)
			conn := e.signIn(t, fixturePilot(ownerHash))
			token := e.liveToken(t)
			tc.breakCCP(e.ccp)
			before := len(e.logged.Errors())
			logout(t, conn)
			if got := e.sessions(t); len(got) != 1 || !got[0].revoked || !got[0].tokenGone {
				t.Errorf("sessions %+v", got)
			}
			if sent := e.ccp.Revokes(); len(sent) != 1 {
				t.Errorf("revoke requests: %+v", sent)
			}
			logged := e.logged.Errors()[before:]
			if len(logged) != 1 {
				t.Fatalf("errors logged: %q", logged)
			}
			if !strings.Contains(logged[0], tc.logSays) {
				t.Errorf("the log %q does not say %q", logged[0], tc.logSays)
			}
			if strings.Contains(logged[0], token) {
				t.Errorf("the log carries the token: %q", logged[0])
			}
		})
	}
}

func TestSigningOutDuringAnotherSignInLeavesThatSignInWorking(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, eveClientSecret)
	conn := e.signIn(t, fixturePilot(ownerHash))
	parked := e.authorize(t, fixturePilot(ownerHash))
	logout(t, conn)
	if sent := e.ccp.Revokes(); len(sent) != 0 {
		t.Fatalf("revoke requests: %+v", sent)
	}
	if e.softDeleted(t) {
		t.Fatal("the character is soft-deleted")
	}
	e.assertEVERefreshWorks(t, e.exchange(t, parked))
}

// SPEC §3.5: a session holds every scope the build asks for, or it is over. A build that asks for one more
// than the pilot granted answers his next call with 401, and he signs in again.
func TestASessionGrantedLessThanTheBuildAsksForEndsAtItsNextCall(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, eveClientSecret)
	bearer := e.accessToken(t, e.authorize(t, fixturePilot(ownerHash)))
	e.assertEVERefreshWorks(t, connect(t, endpoint(t, e.server, "/mcp").String(), bearer))
	asked := write.RequestedScopes()
	if _, err := e.db.Pool().Exec(t.Context(), `UPDATE sessions SET scopes = $1 WHERE character_id = $2`,
		asked[:len(asked)-1], esitest.FixtureCharacterID); err != nil {
		t.Fatal(err)
	}
	call, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodPost, endpoint(t, e.server, "/mcp").String(),
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	call.Header.Set("Authorization", "Bearer "+bearer)
	call.Header.Set("Content-Type", "application/json")
	call.Header.Set("Accept", "application/json, text/event-stream")
	answer, err := e.browser.Do(call)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	if answer.StatusCode != nhttp.StatusUnauthorized || !strings.Contains(answer.Header.Get("WWW-Authenticate"), "resource_metadata=") {
		t.Fatalf("status %d, WWW-Authenticate %q", answer.StatusCode, answer.Header.Get("WWW-Authenticate"))
	}
	if got := e.sessions(t); len(got) != 1 || !got[0].revoked || !got[0].tokenGone {
		t.Errorf("sessions %+v", got)
	}
	// SPEC §3.1: this ending sends CCP nothing.
	if sent := e.ccp.Revokes(); len(sent) != 0 {
		t.Errorf("revokes sent to CCP: %+v", sent)
	}
}
