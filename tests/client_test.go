package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	nhttp "net/http"
	"net/url"
	"strings"
	"testing"
)

const (
	authorizePath    = "/oauth/authorize"
	formRefreshToken = "refresh_token"

	grantType       = "grant_type"
	invalidGrant    = "invalid_grant"
	loginRecordsSQL = `SELECT count(*) FROM login_states`
	softDeleteSQL   = `UPDATE oauth_clients SET deleted_at = now() WHERE client_id = $1`
)

type namedClient struct {
	form  string
	basic string
}

type tokenAnswer struct {
	Status  int    `json:"-"`
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Error   string `json:"error"`
}

func codeGrant(code string) url.Values {
	return url.Values{
		grantType:       {"authorization_code"},
		paramCode:       {code},
		"code_verifier": {mcpVerifier},
		"redirect_uri":  {mcpRedirect},
	}
}

func refreshGrant(refreshToken string) url.Values {
	return url.Values{grantType: {formRefreshToken}, formRefreshToken: {refreshToken}}
}

func authorizeQuery(clientID string) url.Values {
	challenge := sha256.Sum256([]byte(mcpVerifier))

	return url.Values{
		"response_type":         {paramCode},
		formClientID:            {clientID},
		"redirect_uri":          {mcpRedirect},
		"state":                 {"mcp-state"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
}

func (e *ccpEnv) token(t *testing.T, grant url.Values, as namedClient) tokenAnswer {
	t.Helper()
	if as.form != "" {
		grant.Set(formClientID, as.form)
	}
	req, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodPost, endpoint(t, e.server, "/oauth/token").String(), strings.NewReader(grant.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if as.basic != "" {
		req.SetBasicAuth(as.basic, "")
	}
	resp, err := e.browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	answer := tokenAnswer{Status: resp.StatusCode}
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}

	return answer
}

func (a tokenAnswer) String() string {
	return fmt.Sprintf("%d %q, tokens issued: %t", a.Status, a.Error, a.Access != "" || a.Refresh != "")
}

func (a tokenAnswer) issued() bool {
	return a.Status == nhttp.StatusOK && a.Access != "" && a.Refresh != "" && a.Error == ""
}

func (a tokenAnswer) refusedAsInvalidGrant() bool {
	return a.Status == nhttp.StatusBadRequest && a.Error == invalidGrant && a.Access == "" && a.Refresh == ""
}

func (e *ccpEnv) startsNoSignIn(t *testing.T, clientID string) {
	t.Helper()
	u := endpoint(t, e.server, authorizePath)
	u.RawQuery = authorizeQuery(clientID).Encode()
	req, err := nhttp.NewRequestWithContext(t.Context(), nhttp.MethodGet, u.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := e.browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != nhttp.StatusBadRequest || resp.Header.Get("Location") != "" {
		t.Fatalf("authorize answered %d, Location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	var records int
	if err := e.db.Pool().QueryRow(t.Context(), loginRecordsSQL).Scan(&records); err != nil || records != 0 {
		t.Fatalf("login records written: %d, err %v", records, err)
	}
}

func TestAClientIDNobodyIssuedStartsNoSignIn(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, "")
	e.startsNoSignIn(t, "made-up")
}

func TestASoftDeletedRegistrationStartsNoSignInUntilTheClientRegistersAgain(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, "")
	e.signIn(t, fixturePilot(ownerHash))
	swept, err := e.db.Pool().Exec(t.Context(), softDeleteSQL, e.clientID)
	if err != nil || swept.RowsAffected() != 1 {
		t.Fatalf("soft-deleted %d registrations, err %v", swept.RowsAffected(), err)
	}
	e.startsNoSignIn(t, e.clientID)
	e.clientID = e.register(t)
	e.signIn(t, fixturePilot(ownerHash))
}

func TestACodeIsExchangedOnlyByTheClientItWasIssuedTo(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, "")
	other := e.register(t)
	for _, own := range []namedClient{{}, {form: e.clientID}, {basic: e.clientID}, {form: e.clientID, basic: other}} {
		code := e.authorize(t, fixturePilot(ownerHash))
		if got := e.token(t, codeGrant(code), own); !got.issued() {
			t.Fatalf("named as %+v: %s", own, got)
		}
	}
	code := e.authorize(t, fixturePilot(ownerHash))
	for _, stranger := range []namedClient{{form: other}, {basic: other}, {form: other, basic: e.clientID}} {
		if got := e.token(t, codeGrant(code), stranger); !got.refusedAsInvalidGrant() {
			t.Fatalf("named as %+v: %s", stranger, got)
		}
	}
	if got := e.token(t, codeGrant(code), namedClient{form: e.clientID}); !got.issued() {
		t.Fatalf("the code after the refusals: %s", got)
	}
}

func TestASessionIsRefreshedOnlyByTheClientThatOpenedIt(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, "")
	other := e.register(t)
	opened := e.token(t, codeGrant(e.authorize(t, fixturePilot(ownerHash))), namedClient{form: e.clientID})
	if !opened.issued() {
		t.Fatalf("sign-in: %s", opened)
	}
	for _, own := range []namedClient{{}, {form: e.clientID}, {basic: e.clientID}} {
		if got := e.token(t, refreshGrant(opened.Refresh), own); !got.issued() {
			t.Fatalf("named as %+v: %s", own, got)
		}
	}
	for _, stranger := range []namedClient{{form: other}, {basic: other}} {
		if got := e.token(t, refreshGrant(opened.Refresh), stranger); !got.refusedAsInvalidGrant() {
			t.Fatalf("named as %+v: %s", stranger, got)
		}
	}
	if got := e.sessions(t); len(got) != 1 || got[0].revoked || got[0].tokenGone {
		t.Fatalf("sessions after the refusals: %+v", got)
	}
	if got := e.token(t, refreshGrant(opened.Refresh), namedClient{form: e.clientID}); !got.issued() {
		t.Fatalf("the refresh token after the refusals: %s", got)
	}
}
