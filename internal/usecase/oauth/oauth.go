package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

const (
	AccessTTL = time.Hour
	JWTLeeway = 30 * time.Second
	ScopeEVE  = "eve"

	codeTTL       = 2 * time.Minute
	hmacMinBytes  = 32
	clientIDBytes = 16
	authCodeBytes = 24
	typRefresh    = "refresh"
	schemeHTTP    = "http"
	claimSID      = "sid"
)

var (
	ErrUnknownLogin          = errors.New("oauth: unknown login")
	ErrHMACTooShort          = errors.New("oauth: HMAC key is too short")
	ErrClientMismatch        = errors.New("oauth: client or pkce mismatch")
	ErrLoginRefused          = errors.New("oauth: login refused")
	ErrUnavailable           = errors.New("oauth: unavailable")
	ErrRedirectNotAllowed    = errors.New("oauth: redirect_uri is not on the allow-list")
	ErrClientNotRegistered   = errors.New("oauth: client_id is not registered")
	ErrRedirectNotRegistered = errors.New("oauth: redirect_uri is not registered for this client")
	ErrInvalidGrant          = errors.New("oauth: invalid grant")
	ErrInvalidToken          = errors.New("oauth: invalid access token")
	errShortGrant            = errors.New("oauth: short grant")
	errBadAlg                = errors.New("oauth: signing method")
	errBadClaims             = errors.New("oauth: claims")
	errNotRefresh            = errors.New("oauth: not a refresh token")
	errNoSub                 = errors.New("oauth: no sub")
	errBadCharacter          = errors.New("oauth: character id")
	errNoSID                 = errors.New("oauth: sid")
	errHostRequired          = errors.New("oauth: public URL, MCP path and callback URL are required")
	errRuntimeRequired       = errors.New("oauth: session runtime is required")
	errClientsRequired       = errors.New("oauth: oauth client repository is required")
	errLoginsRequired        = errors.New("oauth: login-state repository is required")
	errCodesRequired         = errors.New("oauth: auth-code repository is required")
	errSessionsRequired      = errors.New("oauth: session repository is required")
	errSSORequired           = errors.New("oauth: SSO client is required")
	errLoggerRequired        = errors.New("oauth: logger is required")
	errRedirectNotAbsolute   = errors.New("oauth: redirect_uri is not an absolute URL")
)

type ShortGrantError struct {
	Missing []string
}

func (ShortGrantError) Error() string { return errShortGrant.Error() }

func (ShortGrantError) Unwrap() error { return errShortGrant }

type Host struct {
	base        url.URL
	mcpPath     string
	callbackURL string
}

func NewHost(publicURL, mcpPath, callbackURL string) (*Host, error) {
	if mcpPath == "" || callbackURL == "" {
		return nil, errHostRequired
	}
	base, err := url.Parse(strings.TrimRight(publicURL, "/"))
	if err != nil || base.Host == "" || !base.IsAbs() {
		return nil, errHostRequired
	}

	return &Host{base: *base, mcpPath: mcpPath, callbackURL: callbackURL}, nil
}

func (h *Host) BaseURL() string { return h.base.String() }

func (h *Host) URL(elem ...string) string {
	return h.base.JoinPath(elem...).String() //nolint:gosec // G125: callers pass path segments. RULES §8 assembles them with JoinPath.
}

func (h *Host) MCPPath() string { return h.mcpPath }

func (h *Host) CallbackURL() string { return h.callbackURL }

type Options struct {
	Host              *Host
	HMACKey           []byte
	ExtraRedirects    []string
	LoopbackRedirects bool
	Runtime           *session.Session
	Clients           oauthclient.Repository
	Logins            loginstate.Repository
	Codes             authcode.Repository
	Sessions          dbsession.Repository
	SSO               sso.Client
	Logger            log.Logger
}

type Server struct {
	host              *Host
	runtime           *session.Session
	clients           oauthclient.Repository
	logins            loginstate.Repository
	codes             authcode.Repository
	sessions          dbsession.Repository
	login             sso.Client
	hmacKey           []byte
	extraRedirects    []string
	loopbackRedirects bool
	attached          sync.Map
	logger            log.Logger
}

func Open(opts Options) (*Server, error) {
	if err := checkOptions(opts); err != nil {
		return nil, err
	}

	return &Server{
		host:              opts.Host,
		runtime:           opts.Runtime,
		clients:           opts.Clients,
		logins:            opts.Logins,
		codes:             opts.Codes,
		sessions:          opts.Sessions,
		login:             opts.SSO,
		hmacKey:           opts.HMACKey,
		extraRedirects:    opts.ExtraRedirects,
		loopbackRedirects: opts.LoopbackRedirects,
		logger:            opts.Logger,
	}, nil
}

func checkOptions(opts Options) error {
	switch {
	case len(opts.HMACKey) < hmacMinBytes:
		return ErrHMACTooShort
	case opts.Host == nil:
		return errHostRequired
	case opts.Runtime == nil:
		return errRuntimeRequired
	case opts.Clients == nil:
		return errClientsRequired
	case opts.Logins == nil:
		return errLoginsRequired
	case opts.Codes == nil:
		return errCodesRequired
	case opts.Sessions == nil:
		return errSessionsRequired
	case opts.SSO == nil:
		return errSSORequired
	case opts.Logger == nil:
		return errLoggerRequired
	default:
		return nil
	}
}

func (s *Server) Base() string { return s.host.BaseURL() }

func (s *Server) ExtraRedirects() []string {
	return slices.Clone(s.extraRedirects)
}

func (s *Server) LoopbackRedirects() bool { return s.loopbackRedirects }

func (s *Server) ResourceURL() string {
	return s.host.URL(strings.TrimPrefix(s.host.MCPPath(), "/"))
}

func (s *Server) MetadataURL() string {
	return s.host.URL(".well-known", "oauth-protected-resource")
}

func (s *Server) clientName(ctx context.Context, clientID string) string {
	c, err := s.clients.Get(ctx, clientID)
	if err != nil {
		return ""
	}

	return c.Name
}

func (s *Server) redirectAllowed(raw string) bool {
	if slices.Contains(s.extraRedirects, raw) {
		return true
	}

	return s.loopbackRedirects && loopbackRedirect(raw)
}

func loopbackRedirect(raw string) bool {
	_, loopback := loopbackCallback(raw)

	return loopback
}

func loopbackCallback(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != schemeHTTP || u.Path == "" {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, false
	}

	return u, true
}

// RFC 8252 section 7.3: a native client listens on whatever port the system gives it.
func sameRedirect(registered, sent string) bool {
	want, wantLoopback := loopbackCallback(registered)
	got, gotLoopback := loopbackCallback(sent)
	if !wantLoopback || !gotLoopback {
		return registered == sent
	}

	return strings.EqualFold(want.Hostname(), got.Hostname()) && want.EscapedPath() == got.EscapedPath() && want.RawQuery == got.RawQuery
}

func pkceOK(challenge, verifier string) bool {
	if challenge == "" || verifier == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	got := strings.TrimRight(base64.URLEncoding.EncodeToString(sum[:]), "=")
	want := strings.TrimRight(challenge, "=")

	return hmac.Equal([]byte(got), []byte(want))
}

func randomID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}
