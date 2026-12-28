package httpsvc

import (
	"errors"
	"html"
	"net/http"

	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
)

// pageError is a failed sign-in as the person at the browser reads it.
type pageError struct {
	title    string
	sentence string
	status   int
}

func (e pageError) Error() string { return e.title + ": " + e.sentence }

var (
	errCCPRefused      = errors.New("http: ccp refused")
	errOAuthRequired   = errors.New("http: oauth server is required")
	errHostRequired    = errors.New("http: host public URL, MCP path and callback URL are required")
	errLoggerRequired  = errors.New("http: logger is required")
	errToolsRequired   = errors.New("http: tools are required")
	errMetricsRequired = errors.New("http: metrics handler is required")
	errObserveRequired = errors.New("http: observer is required")
	errReadyRequired   = errors.New("http: ready check is required")
	errListenRequired  = errors.New("http: listen addresses are required")
)

var (
	errUnknownLogin = pageError{
		title:    titleFailed,
		sentence: "Unknown or expired login state. Start the login again from the client.",
		status:   http.StatusBadRequest,
	}
	errLoginRefused = pageError{
		title:    titleRefused,
		sentence: "The EVE login was refused. Start the login again from the client.",
		status:   http.StatusBadRequest,
	}
	errClientMismatch = pageError{
		title:    titleFailed,
		sentence: "This login did not match the client that started it. Start the login again from the client.",
		status:   http.StatusBadRequest,
	}
	errShortGrant = pageError{
		title:    titleRefused,
		sentence: "This server needs every scope listed on the instance application at developers.eveonline.com. Add the missing ones and sign in again from the client.",
		status:   http.StatusBadRequest,
	}
	errUnavailable = pageError{
		title:    titleFailed,
		sentence: "This server could not finish the login. Try again in a moment.",
		status:   http.StatusServiceUnavailable,
	}
	errLoginFailed = pageError{
		title:    titleFailed,
		sentence: "Login failed. Start the login again from the client.",
		status:   http.StatusInternalServerError,
	}
	errBadCallback = pageError{
		title:    "Bad callback",
		sentence: "Missing code or state.",
		status:   http.StatusBadRequest,
	}
)

const (
	titleFailed  = "Login failed"
	titleRefused = "Login refused"
)

func lookup(err error) pageError {
	switch {
	case errors.Is(err, oauth.ErrUnknownLogin):
		return errUnknownLogin
	case errors.Is(err, oauth.ErrClientMismatch):
		return errClientMismatch
	case errors.Is(err, oauth.ErrLoginRefused):
		return errLoginRefused
	case errors.Is(err, oauth.ErrUnavailable):
		return errUnavailable
	default:
		return errLoginFailed
	}
}

func writePage(w http.ResponseWriter, entry pageError, extra string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(entry.status)
	body := "<h1>" + html.EscapeString(entry.title) + "</h1><p class=warn>" +
		html.EscapeString(entry.sentence) + "</p>" + extra
	page(w, entry.title, headNoIndex, body)
}
