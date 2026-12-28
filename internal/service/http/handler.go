package httpsvc

import (
	"errors"
	"net/http"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
	"github.com/truewebber/eve-online-mcp/internal/usecase/oauth"
)

const (
	githubHost     = "github.com"
	githubRepoPath = "/truewebber/eve-online-mcp"
)

type Options struct {
	OAuth             *oauth.Server
	Host              *oauth.Host
	Tools             *eve.Tools
	RegistryAuth      []string
	TrustConnectingIP bool
	Logger            log.Logger
}

type API struct {
	oauth             *oauth.Server
	host              *oauth.Host
	tools             *eve.Tools
	registryAuth      []string
	trustConnectingIP bool
	logger            log.Logger
}

func New(opts Options) (*API, error) {
	switch {
	case opts.OAuth == nil:
		return nil, errOAuthRequired
	case opts.Host == nil:
		return nil, errHostRequired
	case opts.Tools == nil:
		return nil, errToolsRequired
	case opts.Logger == nil:
		return nil, errLoggerRequired
	}

	return &API{
		oauth: opts.OAuth, host: opts.Host, tools: opts.Tools, registryAuth: opts.RegistryAuth,
		trustConnectingIP: opts.TrustConnectingIP, logger: opts.Logger,
	}, nil
}

func (h *API) Mount(mux ServeMux) {
	HandlerWithOptions(h, StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: h.bindError,
	})
}

func (h *API) GetIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)

		return
	}
	page(w, indexTitle, h.indexHead(), h.indexBody())
}

func (h *API) GetAuthLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, h.host.URL("oauth", "authorize"), http.StatusFound)
}

func (h *API) GetAuthCallback(w http.ResponseWriter, r *http.Request, _ GetAuthCallbackParams) {
	code, state := r.URL.Query().Get("code"), r.URL.Query().Get("state")
	if errS := r.URL.Query().Get("error"); errS != "" {
		desc := r.URL.Query().Get("error_description")
		h.logPage(errLoginRefused, errCCPRefused, "error", errS, "error_description", desc)
		h.refuse(w, r, state, errS)

		return
	}
	if code == "" || state == "" {
		writePage(w, errBadCallback, "")

		return
	}
	granted, err := h.oauth.CompleteCallback(r.Context(), code, state)
	if err != nil {
		h.writeErr(w, r, err)

		return
	}
	h.answerClient(w, r, oauth.Pending{RedirectURI: granted.RedirectURI, State: granted.State}, paramCode, granted.Code)
}

// answerClient sends the browser to the client's redirect_uri, which passed the allow-list at authorize.
func (h *API) answerClient(w http.ResponseWriter, r *http.Request, to oauth.Pending, key, value string) {
	loc, err := h.authResponse(to.RedirectURI, to.State, key, value)
	if err != nil {
		h.logPage(errLoginFailed, err)
		writePage(w, errLoginFailed, "")

		return
	}
	http.Redirect(w, r, loc, http.StatusFound)
}

func (h *API) bindError(w http.ResponseWriter, _ *http.Request, err error) {
	h.logPage(errLoginFailed, err)
	http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
}

// refuse passes CCP's refusal on to the client that started the sign-in,
// or shows the page when no login record says who that was.
func (h *API) refuse(w http.ResponseWriter, r *http.Request, state, ccpError string) {
	pending, err := h.oauth.RefuseCallback(r.Context(), state)
	switch {
	case err == nil:
		code := codeServerError
		if ccpError == codeAccessDenied {
			code = codeAccessDenied
		}
		h.answerClient(w, r, pending, paramError, code)
	case errors.Is(err, oauth.ErrUnknownLogin):
		writePage(w, errLoginRefused, "")
	default:
		h.writeErr(w, r, err)
	}
}

// writeErr logs the failure, then sends the browser back to the client with
// the error when the client is known, and shows the page otherwise.
func (h *API) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	entry := lookup(err)
	short, isShort := errors.AsType[oauth.ShortGrantError](err)
	if isShort {
		h.logPage(errShortGrant, err, "missing", short.Missing)
	} else {
		h.logPage(entry, err)
	}
	if back, ok := errors.AsType[oauth.ReturnError](err); ok {
		if loc, buildErr := h.authResponse(back.RedirectURI, back.State, paramError, authErrorCode(err)); buildErr == nil {
			http.Redirect(w, r, loc, http.StatusFound)

			return
		}
	}
	if isShort {
		shortGrant(w, short.Missing)

		return
	}
	writePage(w, entry, "")
}

func (h *API) logPage(entry pageError, err error, extra ...any) {
	args := append([]any{"err", err, "title", entry.title}, extra...)
	if entry.status >= http.StatusInternalServerError {
		h.logger.Error("http: callback", args...)

		return
	}
	h.logger.Info("http: callback", args...)
}
