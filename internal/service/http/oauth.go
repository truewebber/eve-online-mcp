package httpsvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
)

const (
	grantAuthCode = "authorization_code"
	grantRefresh  = "refresh_token"

	paramClientID     = "client_id"
	paramCode         = "code"
	paramCodeVerifier = "code_verifier"
	paramRedirectURI  = "redirect_uri"
	paramGrantType    = "grant_type"
	paramState        = "state"
	paramError        = "error"
	paramIssuer       = "iss"

	codeAccessDenied    = "access_denied"
	codeServerError     = "server_error"
	codeUnavailable     = "temporarily_unavailable"
	codeInvalidGrant    = "invalid_grant"
	codeInvalidRequest  = "invalid_request"
	codeUnsupported     = "unsupported_grant_type"
	codeInvalidMetadata = "invalid_client_metadata"
	codeInvalidRedirect = "invalid_redirect_uri"

	answerNotRegistered = "This client is not registered with this server, or it sent a redirect address it did not register. " +
		"Remove the server in your client and add it again."

	fieldRedirectURIs = "redirect_uris"
	fieldClientName   = "client_name"

	// A registration is a few short fields. The ceiling keeps one request from
	// filling the log: the endpoint is public and needs no credentials.
	maxRegistrationBody = 64 << 10

	headerAllowOrigin = "Access-Control-Allow-Origin"
	headerContentType = "Content-Type"
	contentJSON       = "application/json"
)

var errRedirectNotAbsolute = errors.New("http: redirect_uri is not an absolute URL")

func (h *API) protectedResource() *oauthex.ProtectedResourceMetadata {
	return &oauthex.ProtectedResourceMetadata{
		Resource:               h.oauth.ResourceURL(),
		AuthorizationServers:   []string{h.oauth.Base()},
		ScopesSupported:        []string{oauth.ScopeEVE},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "EVE Online MCP",
	}
}

func (h *API) authServerMeta() *oauthex.AuthServerMeta {
	return &oauthex.AuthServerMeta{
		Issuer:                            h.oauth.Base(),
		AuthorizationEndpoint:             h.host.URL("oauth", "authorize"),
		TokenEndpoint:                     h.host.URL("oauth", "token"),
		RegistrationEndpoint:              h.host.URL("oauth", "register"),
		ResponseTypesSupported:            []string{paramCode},
		GrantTypesSupported:               []string{grantAuthCode, grantRefresh},
		CodeChallengeMethodsSupported:     []string{"S256"},
		TokenEndpointAuthMethodsSupported: []string{"none", "client_secret_post", "client_secret_basic"},
		ScopesSupported:                   []string{oauth.ScopeEVE},

		AuthorizationResponseIssParameterSupported: true,
	}
}

// The SDK type writes jwks_uri even when empty; RFC 8414 makes it optional, and we have no JWKS (tokens are opaque),
// so an empty URL would only trip a strict client. The shallower field hides the embedded one for encoding/json.
type asMetaDocument struct {
	*oauthex.AuthServerMeta

	JWKSURI string `json:"jwks_uri,omitempty"`
}

func (h *API) GetProtectedResourceMetadata(w http.ResponseWriter, r *http.Request) {
	mcpauth.ProtectedResourceMetadataHandler(h.protectedResource()).ServeHTTP(w, r)
}

func (h *API) GetAuthorizationServerMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set(headerAllowOrigin, "*")
	w.Header().Set(headerContentType, contentJSON)
	if err := json.NewEncoder(w).Encode(asMetaDocument{AuthServerMeta: h.authServerMeta()}); err != nil {
		h.logger.Error("oauth: encode AS metadata", "err", err)
	}
}

func (h *API) GetOAuthAuthorize(w http.ResponseWriter, r *http.Request, _ GetOAuthAuthorizeParams) {
	q := r.URL.Query()
	in := oauth.AuthorizeRequest{
		ClientID: q.Get(paramClientID), RedirectURI: q.Get(paramRedirectURI),
		State: q.Get(paramState), CodeChallenge: q.Get("code_challenge"),
	}
	if in.ClientID == "" || in.RedirectURI == "" || in.CodeChallenge == "" {
		h.connectPage(w)

		return
	}
	login, err := h.oauth.Authorize(r.Context(), in)
	if refusal, refused := authorizeRefusalOf(err); refused {
		h.logger.Info("oauth: authorize refused", logKeyReason, refusal.reason,
			logKeyRequest, logSafe(queryParams(q), 0), logKeyCaller, h.caller(r))
		http.Error(w, refusal.answer, http.StatusBadRequest)

		return
	}
	if err != nil {
		h.authorizeFailed(w, r, err)

		return
	}
	http.Redirect(w, r, login, http.StatusFound)
}

type authorizeRefusal struct {
	reason string
	answer string
}

func authorizeRefusalOf(err error) (authorizeRefusal, bool) {
	switch {
	case errors.Is(err, oauth.ErrRedirectNotAllowed):
		return authorizeRefusal{reason: "the redirect_uri is not on the allow-list", answer: "unknown client or redirect_uri"}, true
	case errors.Is(err, oauth.ErrClientNotRegistered):
		return authorizeRefusal{reason: "the client_id is not registered", answer: answerNotRegistered}, true
	case errors.Is(err, oauth.ErrRedirectNotRegistered):
		return authorizeRefusal{reason: "the redirect_uri is not registered for this client", answer: answerNotRegistered}, true
	default:
		return authorizeRefusal{}, false
	}
}

func (h *API) connectPage(w http.ResponseWriter) {
	w.Header().Set(headerContentType, "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><meta charset=utf-8><meta name=robots content="noindex, nofollow"><title>EVE MCP</title>
<body style="font:15px/1.6 system-ui;max-width:36rem;margin:4rem auto;padding:0 1.5rem">
<h1>Connect from Cursor or Claude</h1>
<p>Add <code>%s</code> as an HTTP MCP server. The client will show Authentication required and send you to the EVE login.</p>`,
		html.EscapeString(h.oauth.ResourceURL()))
}

func (h *API) authorizeFailed(w http.ResponseWriter, r *http.Request, err error) {
	h.logger.Error("oauth: server_error", "err", err)
	back, known := errors.AsType[oauth.ReturnError](err)
	if !known {
		writeOAuthError(w, codeServerError, http.StatusInternalServerError)

		return
	}
	loc, buildErr := h.authResponse(back.RedirectURI, back.State, paramError, codeServerError)
	if buildErr != nil {
		writeOAuthError(w, codeServerError, http.StatusInternalServerError)

		return
	}
	http.Redirect(w, r, loc, http.StatusFound)
}

// RFC 9207: the authorization response names this server's issuer.
func (h *API) authResponse(redirectURI, state, key, value string) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", fmt.Errorf("http: authResponse: %w", err)
	}
	if !u.IsAbs() || u.Host == "" {
		return "", errRedirectNotAbsolute
	}
	q := u.Query()
	q.Set(key, value)
	if state != "" {
		q.Set(paramState, state)
	}
	q.Set(paramIssuer, h.oauth.Base())
	u.RawQuery = q.Encode()

	return u.String(), nil
}

func authErrorCode(err error) string {
	_, short := errors.AsType[oauth.ShortGrantError](err)
	switch {
	case errors.Is(err, oauth.ErrClientMismatch), errors.Is(err, oauth.ErrLoginRefused), short:
		return codeAccessDenied
	case errors.Is(err, oauth.ErrUnavailable):
		return codeUnavailable
	default:
		return codeServerError
	}
}

func (h *API) PostOAuthToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerAllowOrigin, "*")
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, codeInvalidRequest, http.StatusBadRequest)

		return
	}
	switch r.Form.Get(paramGrantType) {
	case grantAuthCode:
		tokens, err := h.oauth.Exchange(r.Context(), oauth.CodeExchange{
			Code:        r.Form.Get(paramCode),
			Verifier:    r.Form.Get(paramCodeVerifier),
			RedirectURI: r.Form.Get(paramRedirectURI),
			ClientID:    namedClient(r),
			IP:          clientIP(r, h.trustConnectingIP),
		})
		h.writeTokens(w, tokens, err)
	case grantRefresh:
		tokens, err := h.oauth.Refresh(r.Context(), oauth.TokenRefresh{
			RefreshToken: r.Form.Get(grantRefresh), ClientID: namedClient(r),
		})
		h.writeTokens(w, tokens, err)
	default:
		writeOAuthError(w, codeUnsupported, http.StatusBadRequest)
	}
}

func namedClient(r *http.Request) string {
	if id := r.Form.Get(paramClientID); id != "" {
		return id
	}
	id, _, _ := r.BasicAuth()

	return id
}

func (h *API) writeTokens(w http.ResponseWriter, tokens oauth.Tokens, err error) {
	if errors.Is(err, oauth.ErrInvalidGrant) {
		writeOAuthError(w, codeInvalidGrant, http.StatusBadRequest)

		return
	}
	if err != nil {
		h.logger.Error("oauth: server_error", "err", err)
		writeOAuthError(w, codeServerError, http.StatusInternalServerError)

		return
	}
	w.Header().Set(headerContentType, contentJSON)
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(map[string]any{
		"access_token": tokens.Access,
		grantRefresh:   tokens.Refresh,
		"token_type":   "Bearer",
		"expires_in":   int(oauth.AccessTTL.Seconds()),
		"scope":        oauth.ScopeEVE,
	}); err != nil {
		h.logger.Error("oauth: encode token response", "err", err)
	}
}

func writeOAuthError(w http.ResponseWriter, code string, status int) {
	body, err := json.Marshal(map[string]string{paramError: code})
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)

		return
	}
	http.Error(w, string(body), status)
}

type registration struct {
	params       map[string]any
	redirectURIs []string
	clientName   string
}

type refusedError struct {
	code   string
	reason string
}

func (e refusedError) Error() string {
	return "http: registration refused: " + e.reason
}

func (h *API) PostOAuthRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(headerAllowOrigin, "*")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)

		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}
	reg, err := readRegistration(w, r)
	if err != nil {
		h.refuseRegistration(w, r, reg, err)

		return
	}
	client, err := h.oauth.Register(r.Context(), reg.clientName, reg.redirectURIs)
	if errors.Is(err, oauth.ErrRedirectNotAllowed) {
		err = refusedError{code: codeInvalidRedirect, reason: "no redirect_uri is on the allow-list"}
	}
	if err != nil {
		h.refuseRegistration(w, r, reg, err)

		return
	}
	w.Header().Set(headerContentType, contentJSON)
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(map[string]any{
		paramClientID:                client.ID,
		fieldRedirectURIs:            client.RedirectURIs,
		"grant_types":                []string{grantAuthCode, grantRefresh},
		"response_types":             []string{paramCode},
		"token_endpoint_auth_method": "none",
		fieldClientName:              client.Name,
	}); err != nil {
		h.logger.Error("oauth: encode client registration", "err", err)
	}
}

func readRegistration(w http.ResponseWriter, r *http.Request) (registration, error) {
	var reg registration
	body := http.MaxBytesReader(w, r.Body, maxRegistrationBody)
	if err := json.NewDecoder(body).Decode(&reg.params); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			return reg, refusedError{code: codeInvalidMetadata, reason: "the body is larger than 64 KiB"}
		}

		return reg, refusedError{code: codeInvalidMetadata, reason: "the body is not a JSON object"}
	}
	if name, ok := reg.params[fieldClientName].(string); ok {
		reg.clientName = name
	}
	asked, ok := reg.params[fieldRedirectURIs].([]any)
	if !ok || len(asked) == 0 {
		return reg, refusedError{code: codeInvalidMetadata, reason: "redirect_uris is missing, empty or not a list"}
	}
	for _, item := range asked {
		if uri, ok := item.(string); ok {
			reg.redirectURIs = append(reg.redirectURIs, uri)
		}
	}

	return reg, nil
}

func (h *API) refuseRegistration(w http.ResponseWriter, r *http.Request, reg registration, err error) {
	refused, ok := errors.AsType[refusedError](err)
	if !ok {
		h.logger.Error("oauth: client registration failed", "err", err,
			logKeyRequest, logSafe(reg.params, 0), logKeyCaller, h.caller(r))
		writeOAuthError(w, codeServerError, http.StatusInternalServerError)

		return
	}
	h.logger.Info("oauth: client registration refused", logKeyReason, refused.reason,
		logKeyRequest, logSafe(reg.params, 0), logKeyCaller, h.caller(r))
	writeOAuthError(w, refused.code, http.StatusBadRequest)
}
