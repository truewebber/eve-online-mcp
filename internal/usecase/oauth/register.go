package oauth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
)

const (
	codeInvalidMetadata = "invalid_client_metadata"
	codeInvalidRedirect = "invalid_redirect_uri"

	fieldRedirectURIs = "redirect_uris"
	fieldClientName   = "client_name"

	// A registration is a few short fields. The ceilings keep one request from
	// filling the log: the endpoint is public and needs no credentials.
	maxRegistrationBody = 64 << 10
	logTextMax          = 256
	logItemsMax         = 32
	logDepthMax         = 4
	logRedacted         = "[redacted]"
	logCut              = "…"
)

type registration struct {
	params       map[string]any
	redirectURIs []string
	clientName   string
}

// refusedError carries the OAuth error the client sees and the reason the log gets.
type refusedError struct {
	code   string
	reason string
}

func (e refusedError) Error() string {
	return "oauth: refused: " + e.reason
}

func (s *Server) ServeRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)

		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}
	reg, err := s.readRegistration(w, r)
	if err != nil {
		s.refuseRegistration(w, r, reg, err)

		return
	}
	id := randomID(clientIDBytes)
	err = s.clients.Upsert(r.Context(), oauthclient.Client{ID: id, Name: reg.clientName, RedirectURIs: reg.redirectURIs})
	if err != nil {
		s.refuseRegistration(w, r, reg, err)

		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(map[string]any{
		paramClientID:                id,
		fieldRedirectURIs:            reg.redirectURIs,
		"grant_types":                []string{grantAuthCode, grantRefresh},
		"response_types":             []string{paramCode},
		"token_endpoint_auth_method": "none",
		fieldClientName:              reg.clientName,
	}); err != nil {
		s.logger.Error("oauth: encode client registration", "err", err)
	}
}

func (s *Server) readRegistration(w http.ResponseWriter, r *http.Request) (registration, error) {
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
		if u, ok := item.(string); ok && s.redirectAllowed(u) {
			reg.redirectURIs = append(reg.redirectURIs, u)
		}
	}
	if len(reg.redirectURIs) == 0 {
		return reg, refusedError{code: codeInvalidRedirect, reason: "no redirect_uri is on the allow-list"}
	}

	return reg, nil
}

func (s *Server) refuseRegistration(w http.ResponseWriter, r *http.Request, reg registration, err error) {
	refused, ok := errors.AsType[refusedError](err)
	if !ok {
		s.logger.Error("oauth: client registration failed", "err", err,
			logKeyRequest, logSafe(reg.params, 0), logKeyCaller, s.caller(r))
		http.Error(w, `{"error":"server_error"}`, http.StatusInternalServerError)

		return
	}
	s.logger.Info("oauth: client registration refused", logKeyReason, refused.reason,
		logKeyRequest, logSafe(reg.params, 0), logKeyCaller, s.caller(r))
	http.Error(w, `{"error":"`+refused.code+`"}`, http.StatusBadRequest)
}

const (
	logKeyReason  = "reason"
	logKeyRequest = "request"
	logKeyCaller  = "caller"
)

// caller is who sent the request, without the Authorization header.
func (s *Server) caller(r *http.Request) map[string]any {
	return map[string]any{
		"ip":             s.requestIP(r),
		"user_agent":     cutText(r.UserAgent()),
		"origin":         cutText(r.Header.Get("Origin")),
		"content_type":   cutText(r.Header.Get("Content-Type")),
		"content_length": r.ContentLength,
	}
}

// logSafe is what a client sent, fit for the log: secrets redacted by field name,
// long text cut, long lists and deep nesting cut.
func logSafe(v any, depth int) any {
	switch value := v.(type) {
	case string:
		return cutText(value)
	case map[string]any:
		if depth >= logDepthMax {
			return logCut
		}
		out := make(map[string]any, min(len(value), logItemsMax))
		for key, item := range value {
			if len(out) == logItemsMax {
				out[logCut] = len(value) - logItemsMax

				break
			}
			if secretField(key) {
				out[cutText(key)] = logRedacted

				continue
			}
			out[cutText(key)] = logSafe(item, depth+1)
		}

		return out
	case []any:
		if depth >= logDepthMax {
			return logCut
		}
		out := make([]any, 0, min(len(value), logItemsMax))
		for _, item := range value[:min(len(value), logItemsMax)] {
			out = append(out, logSafe(item, depth+1))
		}
		if len(value) > logItemsMax {
			out = append(out, logCut)
		}

		return out
	default:
		return v
	}
}

// secretField: client_secret, registration_access_token, software_statement and the like.
// A name that only starts with "token", such as token_endpoint_auth_method, is a setting and is kept.
func secretField(name string) bool {
	name = strings.ToLower(name)

	return strings.Contains(name, "secret") || strings.Contains(name, "password") ||
		strings.Contains(name, "assertion") || strings.HasSuffix(name, "token") ||
		name == "software_statement" || name == "authorization"
}

func queryParams(q url.Values) map[string]any {
	out := make(map[string]any, len(q))
	for key, values := range q {
		out[key] = strings.Join(values, " ")
	}

	return out
}

func cutText(text string) string {
	if utf8.RuneCountInString(text) <= logTextMax {
		return text
	}

	return string([]rune(text)[:logTextMax]) + logCut
}
