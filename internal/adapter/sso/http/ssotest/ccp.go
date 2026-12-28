// Package ssotest is login.eveonline.com for tests.
//
// The revoke endpoint answers as CCP did on 2026-12-27 (issue 33): client credentials sent in
// both the Authorization header and the form get 400, a token CCP does not know gets 200, and
// a revoke of a known token ends every grant of its character. The token endpoint and the key
// set are plain OAuth: enough for the server to sign a character in and refresh its token.
package ssotest

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	nhttp "net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	Host = "login.eveonline.com"

	pathToken  = "/v2/oauth/token" //nolint:gosec // G101: CCP endpoint path, not a secret
	pathRevoke = "/v2/oauth/revoke"
	pathJWKS   = "/oauth/jwks"

	keyBits         = 2048
	keyID           = "ssotest"
	accessLifetime  = 20 * time.Minute
	formClientID    = "client_id"
	formToken       = "token"
	grantCode       = "authorization_code"
	grantRefresh    = "refresh_token"
	errInvalidGrant = "invalid_grant"
)

var (
	ErrUnreachable = errors.New("ssotest: CCP cannot be reached")
	errNotCCP      = errors.New("ssotest: not a request to CCP")
)

type Pilot struct {
	CharacterID int
	Name        string
	Owner       string
	Scopes      []string
}

type RevokeRequest struct {
	Authorization string
	Form          url.Values
	Accepted      bool
}

type revokeFault int

const (
	revokeWorks revokeFault = iota
	revokeUnreachable
	revokeAnswersStatus
)

type CCP struct {
	mu          sync.Mutex
	key         *rsa.PrivateKey
	logins      map[string]Pilot
	grants      map[string]Pilot
	refreshed   map[int]int
	revokes     []RevokeRequest
	fault       revokeFault
	faultStatus int
	issued      atomic.Int64
}

func New() (*CCP, error) {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return nil, fmt.Errorf("ssotest: %w", err)
	}

	return &CCP{
		key:       key,
		logins:    map[string]Pilot{},
		grants:    map[string]Pilot{},
		refreshed: map[int]int{},
	}, nil
}

func (c *CCP) LogInCode(p Pilot) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	code := c.next("eve-code")
	c.logins[code] = p

	return code
}

func (c *CCP) RevokeUnreachable() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fault = revokeUnreachable
}

func (c *CCP) RevokeAnswers(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fault, c.faultStatus = revokeAnswersStatus, status
}

func (c *CCP) Revokes() []RevokeRequest {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]RevokeRequest{}, c.revokes...)
}

func (c *CCP) LiveGrants(characterID int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, p := range c.grants {
		if p.CharacterID == characterID {
			n++
		}
	}

	return n
}

func (c *CCP) Refreshes(characterID int) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.refreshed[characterID]
}

func (c *CCP) RoundTrip(req *nhttp.Request) (*nhttp.Response, error) {
	if req.URL.Host != Host {
		return nil, fmt.Errorf("%w: %s", errNotCCP, req.URL.Host)
	}
	if err := req.ParseForm(); err != nil {
		return nil, fmt.Errorf("ssotest: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var (
		ans answer
		err error
	)
	switch req.URL.Path {
	case pathToken:
		ans, err = c.token(req.PostForm)
	case pathRevoke:
		ans, err = c.revoke(req.Header.Get("Authorization"), req.PostForm)
	case pathJWKS:
		ans = c.jwks()
	default:
		ans = answer{status: nhttp.StatusNotFound, body: map[string]any{}}
	}
	if err != nil {
		return nil, err
	}

	return ans.response(req)
}

type answer struct {
	status int
	body   map[string]any
}

func (a answer) response(req *nhttp.Request) (*nhttp.Response, error) {
	raw, err := json.Marshal(a.body)
	if err != nil {
		return nil, fmt.Errorf("ssotest: %w", err)
	}

	return &nhttp.Response{
		Status:        nhttp.StatusText(a.status),
		StatusCode:    a.status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        nhttp.Header{"Content-Type": {"application/json"}},
		Body:          io.NopCloser(bytes.NewReader(raw)),
		ContentLength: int64(len(raw)),
		Request:       req,
	}, nil
}

func oauthError(status int, code, description string) answer {
	return answer{status: status, body: map[string]any{"error": code, "error_description": description}}
}

func (c *CCP) token(form url.Values) (answer, error) {
	switch form.Get("grant_type") {
	case grantCode:
		code := form.Get("code")
		pilot, ok := c.logins[code]
		if !ok {
			return oauthError(nhttp.StatusBadRequest, errInvalidGrant, "unknown code"), nil
		}
		delete(c.logins, code)
		refresh := c.next("eve-refresh")
		c.grants[refresh] = pilot

		return c.tokens(pilot, refresh)
	case grantRefresh:
		refresh := form.Get(grantRefresh)
		pilot, ok := c.grants[refresh]
		if !ok {
			return oauthError(nhttp.StatusBadRequest, errInvalidGrant, "Invalid refresh token."), nil
		}
		c.refreshed[pilot.CharacterID]++

		return c.tokens(pilot, refresh)
	default:
		return oauthError(nhttp.StatusBadRequest, "unsupported_grant_type", ""), nil
	}
}

func (c *CCP) revoke(authorization string, form url.Values) (answer, error) {
	seen := RevokeRequest{Authorization: authorization, Form: form, Accepted: false}
	token := form.Get(formToken)
	var ans answer
	switch {
	case c.fault == revokeUnreachable:
		c.revokes = append(c.revokes, seen)

		return answer{}, ErrUnreachable
	case c.fault == revokeAnswersStatus:
		// The worst an answer can do to a log: repeat the token it was sent.
		ans = oauthError(c.faultStatus, "server_error", token)
	case authorization != "" && form.Has(formClientID):
		ans = oauthError(nhttp.StatusBadRequest, "invalid_request", "Client credentials should only be provided once")
	default:
		c.endGrantsOf(token)
		ans = answer{status: nhttp.StatusOK, body: map[string]any{}}
	}
	seen.Accepted = ans.status == nhttp.StatusOK
	c.revokes = append(c.revokes, seen)

	return ans, nil
}

func (c *CCP) endGrantsOf(token string) {
	pilot, ok := c.grants[token]
	if !ok {
		return
	}
	for other, p := range c.grants {
		if p.CharacterID == pilot.CharacterID {
			delete(c.grants, other)
		}
	}
}

func (c *CCP) jwks() answer {
	pub := c.key.PublicKey

	return answer{status: nhttp.StatusOK, body: map[string]any{"keys": []map[string]any{{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": keyID,
		"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}}}
}

func (c *CCP) tokens(p Pilot, refresh string) (answer, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   Host,
		"aud":   []string{"ssotest-client", "EVE Online"},
		"sub":   "CHARACTER:EVE:" + strconv.Itoa(p.CharacterID),
		"name":  p.Name,
		"owner": p.Owner,
		"scp":   p.Scopes,
		"iat":   now.Unix(),
		"exp":   now.Add(accessLifetime).Unix(),
		"jti":   c.next("eve-access"),
	})
	tok.Header["kid"] = keyID
	access, err := tok.SignedString(c.key)
	if err != nil {
		return answer{}, fmt.Errorf("ssotest: %w", err)
	}

	return answer{status: nhttp.StatusOK, body: map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    int(accessLifetime.Seconds()),
	}}, nil
}

func (c *CCP) next(kind string) string {
	return fmt.Sprintf("%s-%04d", kind, c.issued.Add(1))
}
