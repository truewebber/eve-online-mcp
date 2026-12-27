package oauth

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

func (s *Server) CompleteCallback(ctx context.Context, code, eveState string) (string, error) {
	st, err := s.logins.Take(ctx, eveState)
	if errors.Is(err, loginstate.ErrNotFound) {
		return "", ErrUnknownLogin
	}
	if err != nil {
		return "", unavailable(err)
	}
	token, err := s.login.ExchangeCode(ctx, code, st.PKCEVerifier)
	if err != nil {
		return "", s.returnToClient(st.RedirectURI, st.MCPState, classifySSO(err))
	}
	loc, err := s.finishMCP(ctx, st.MCPState, signedIn(st, token))
	if err != nil {
		return "", s.returnToClient(st.RedirectURI, st.MCPState, err)
	}

	return loc, nil
}

// RefuseCallback answers CCP's error at the EVE callback: the error response
// for the client that started this sign-in.
func (s *Server) RefuseCallback(ctx context.Context, eveState, ccpError string) (string, error) {
	if eveState == "" {
		return "", ErrUnknownLogin
	}
	st, err := s.logins.Take(ctx, eveState)
	if errors.Is(err, loginstate.ErrNotFound) {
		return "", ErrUnknownLogin
	}
	if err != nil {
		return "", unavailable(err)
	}
	code := codeServerError
	if ccpError == codeAccessDenied {
		code = codeAccessDenied
	}

	return s.authResponse(st.RedirectURI, st.MCPState, paramError, code)
}

// ReturnError is a failed sign-in whose client is known. Location is the
// authorization error response the browser goes to.
type ReturnError struct {
	Location string
	err      error
}

func (e ReturnError) Error() string { return e.err.Error() }

func (e ReturnError) Unwrap() error { return e.err }

func (s *Server) returnToClient(redirectURI, state string, err error) error {
	loc, buildErr := s.authResponse(redirectURI, state, paramError, authErrorCode(err))
	if buildErr != nil {
		return err
	}

	return ReturnError{Location: loc, err: err}
}

func authErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrClientMismatch), errors.Is(err, ErrLoginRefused), errors.Is(err, errShortGrant):
		return codeAccessDenied
	case errors.Is(err, ErrUnavailable):
		return codeUnavailable
	default:
		return codeServerError
	}
}

// authResponse is the client's redirect_uri with the result, its state and
// this server's issuer (RFC 9207) in the query.
func (s *Server) authResponse(redirectURI, state, key, value string) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", wrap("authResponse", err)
	}
	if !u.IsAbs() || u.Host == "" {
		return "", errRedirectNotAbsolute
	}
	q := u.Query()
	q.Set(key, value)
	if state != "" {
		q.Set(paramState, state)
	}
	q.Set(paramIssuer, s.Base())
	u.RawQuery = q.Encode()

	return u.String(), nil
}

func signedIn(st *loginstate.Login, token *sso.CharacterToken) session.SignedIn {
	return session.SignedIn{
		Code:          randomID(authCodeBytes),
		ExpiresAt:     time.Now().Add(codeTTL),
		CharacterID:   int64(token.CharacterID),
		CharacterName: token.CharacterName,
		OwnerHash:     token.OwnerHash,
		RefreshToken:  token.RefreshToken,
		Scopes:        token.Scopes,
		MCPClientID:   st.MCPClientID,
		RedirectURI:   st.RedirectURI,
		CodeChallenge: st.CodeChallenge,
	}
}

func (s *Server) finishMCP(ctx context.Context, state string, in session.SignedIn) (string, error) {
	if missing := write.MissingScopes(in.Scopes); len(missing) > 0 {
		s.logger.Info("oauth: short grant", "character", in.CharacterName, "missing", missing)

		return "", ShortGrantError{Missing: missing}
	}
	if err := s.runtime.Park(ctx, in); err != nil {
		return "", unavailable(err)
	}
	loc, err := s.authResponse(in.RedirectURI, state, paramCode, in.Code)
	if err != nil {
		return "", err
	}
	s.logger.Info("oauth: mcp authorized", "character", in.CharacterName, "character_id", in.CharacterID)

	return loc, nil
}
