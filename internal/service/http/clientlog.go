package httpsvc

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	logKeyReason  = "reason"
	logKeyRequest = "request"
	logKeyCaller  = "caller"

	logTextMax  = 256
	logItemsMax = 32
	logDepthMax = 4
	logRedacted = "[redacted]"
	logCut      = "…"

	headerConnectingIP = "Cf-Connecting-Ip"
)

func clientIP(r *http.Request, trustConnectingIP bool) string {
	if trustConnectingIP {
		if ip := strings.TrimSpace(r.Header.Get(headerConnectingIP)); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

// caller is who sent the request, without the Authorization header.
func (h *API) caller(r *http.Request) map[string]any {
	return map[string]any{
		"ip":             clientIP(r, h.trustConnectingIP),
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
