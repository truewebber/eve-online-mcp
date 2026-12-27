package http

import (
	"encoding/base64"
	"errors"
	nhttp "net/http"
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso/http/ssotest"
)

const (
	testSecret  = "s3cret"
	pilotID     = 90000001
	hintRefresh = "refresh_token"
)

type signedIn struct {
	client  *Client
	ccp     *ssotest.CCP
	refresh string
}

func signIn(t *testing.T, secret string) signedIn {
	t.Helper()
	ccp, err := ssotest.New()
	if err != nil {
		t.Fatal(err)
	}
	opts := testSSOOptions()
	opts.ClientSecret = secret
	c := mustSSO(t, opts, &nhttp.Client{Transport: ccp})
	code := ccp.LogInCode(ssotest.Pilot{CharacterID: pilotID, Name: "Pilot", Owner: "owner", Scopes: []string{"publicData"}})
	tok, err := c.ExchangeCode(t.Context(), code, "verifier")
	if err != nil {
		t.Fatal(err)
	}
	if tok.CharacterID != pilotID || tok.RefreshToken == "" {
		t.Fatalf("signed in as %+v", tok)
	}

	return signedIn{client: c, ccp: ccp, refresh: tok.RefreshToken}
}

func TestRevokeSendsTheClientCredentialsOnce(t *testing.T) {
	t.Parallel()
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(testClientID+":"+testSecret))
	for _, tc := range []struct {
		name          string
		secret        string
		authorization string
		formClientID  []string
	}{
		{name: "with a secret", secret: testSecret, authorization: basic, formClientID: nil},
		{name: "without a secret", secret: "", authorization: "", formClientID: []string{testClientID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := signIn(t, tc.secret)
			if err := in.client.Revoke(t.Context(), in.refresh); err != nil {
				t.Fatal(err)
			}
			sent := in.ccp.Revokes()
			if len(sent) != 1 {
				t.Fatalf("revoke requests: %+v", sent)
			}
			got := sent[0]
			if !got.Accepted {
				t.Error("CCP did not accept the revoke")
			}
			if got.Authorization != tc.authorization {
				t.Errorf("Authorization %q, want %q", got.Authorization, tc.authorization)
			}
			if strings.Join(got.Form[formClientID], ",") != strings.Join(tc.formClientID, ",") {
				t.Errorf("client_id in the form %q, want %q", got.Form[formClientID], tc.formClientID)
			}
			if got.Form.Get("token") != in.refresh || got.Form.Get("token_type_hint") != hintRefresh {
				t.Errorf("form %+v", got.Form)
			}
			if n := in.ccp.LiveGrants(pilotID); n != 0 {
				t.Errorf("grants left at CCP: %d", n)
			}
		})
	}
}

func TestRevokeFailsOnAnyAnswerBut200(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		breakCCP  func(*ssotest.CCP)
		errorSays string
	}{
		{name: "400", breakCCP: func(c *ssotest.CCP) { c.RevokeAnswers(nhttp.StatusBadRequest) }, errorSays: "status 400"},
		{name: "503", breakCCP: func(c *ssotest.CCP) { c.RevokeAnswers(nhttp.StatusServiceUnavailable) }, errorSays: "status 503"},
		{name: "204", breakCCP: func(c *ssotest.CCP) { c.RevokeAnswers(nhttp.StatusNoContent) }, errorSays: "status 204"},
		{name: "unreachable", breakCCP: (*ssotest.CCP).RevokeUnreachable, errorSays: ssotest.ErrUnreachable.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := signIn(t, testSecret)
			tc.breakCCP(in.ccp)
			err := in.client.Revoke(t.Context(), in.refresh)
			if err == nil {
				t.Fatal("want an error")
			}
			if !strings.Contains(err.Error(), tc.errorSays) {
				t.Errorf("error %q does not say %q", err, tc.errorSays)
			}
			if strings.Contains(err.Error(), in.refresh) {
				t.Errorf("error carries the token: %q", err)
			}
		})
	}
}

func TestRevokeOfNoTokenIsAnError(t *testing.T) {
	t.Parallel()
	in := signIn(t, testSecret)
	if err := in.client.Revoke(t.Context(), ""); !errors.Is(err, errNoRefreshToken) {
		t.Fatalf("got %v", err)
	}
	if sent := in.ccp.Revokes(); len(sent) != 0 {
		t.Fatalf("sent %+v", sent)
	}
}

func TestARefreshTokenWorksUntilItsCharacterIsRevoked(t *testing.T) {
	t.Parallel()
	in := signIn(t, testSecret)
	if _, err := in.client.AccessToken(t.Context(), in.refresh); err != nil {
		t.Fatal(err)
	}
	if err := in.client.Revoke(t.Context(), in.refresh); err != nil {
		t.Fatal(err)
	}
	in.client.ForgetAccess(in.refresh)
	if _, err := in.client.AccessToken(t.Context(), in.refresh); !errors.Is(err, sso.ErrInvalidGrant) {
		t.Fatalf("after the revoke: %v", err)
	}
}
