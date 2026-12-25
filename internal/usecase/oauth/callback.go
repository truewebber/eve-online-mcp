package oauth

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
)

type Callback struct {
	Redirect string
	Token    *sso.CharacterToken
}

func (s *Server) CompleteCallback(ctx context.Context, code, eveState string) (Callback, error) {
	st, err := s.logins.Take(ctx, eveState)
	if errors.Is(err, loginstate.ErrNotFound) {
		return Callback{}, ErrUnknownLogin
	}
	if err != nil {
		return Callback{}, unavailable(err)
	}
	token, err := s.login.ExchangeCode(ctx, code, st.PKCEVerifier)
	if err != nil {
		return Callback{}, s.returnToClient(st, classifySSO(err))
	}
	loc, err := s.finishMCP(ctx, st, token)
	if err != nil {
		return Callback{}, s.returnToClient(st, err)
	}

	return Callback{Redirect: loc, Token: token}, nil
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

func (s *Server) returnToClient(st *loginstate.Login, err error) error {
	loc, buildErr := s.authResponse(st.RedirectURI, st.MCPState, paramError, authErrorCode(err))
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

func (s *Server) finishMCP(ctx context.Context, p *loginstate.Login, token *sso.CharacterToken) (string, error) {
	if missing := write.MissingScopes(token.Scopes); len(missing) > 0 {
		s.logger.Info("oauth: short grant", "character", token.CharacterName, "missing", missing)

		return "", ShortGrantError{Missing: missing}
	}
	if err := s.revokeOnOwnerHashChange(ctx, token); err != nil {
		return "", err
	}
	if err := s.runtime.Characters.Upsert(ctx, character.Character{
		ID: int64(token.CharacterID), Name: token.CharacterName, OwnerHash: token.OwnerHash,
	}); err != nil {
		return "", unavailable(err)
	}
	scopes := token.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	code := randomID(authCodeBytes)
	if err := s.codes.Put(ctx, authcode.Code{
		Value:         code,
		CharacterID:   int64(token.CharacterID),
		RefreshToken:  token.RefreshToken,
		Scopes:        scopes,
		MCPClientID:   p.MCPClientID,
		RedirectURI:   p.RedirectURI,
		CodeChallenge: p.CodeChallenge,
		ExpiresAt:     time.Now().Add(codeTTL),
	}); err != nil {
		return "", unavailable(err)
	}
	loc, err := s.authResponse(p.RedirectURI, p.MCPState, paramCode, code)
	if err != nil {
		return "", err
	}
	s.logger.Info("oauth: mcp authorized", "character", token.CharacterName, "character_id", token.CharacterID)

	return loc, nil
}

func (s *Server) revokeOnOwnerHashChange(ctx context.Context, token *sso.CharacterToken) error {
	existing, err := s.runtime.Characters.Get(ctx, int64(token.CharacterID))
	if errors.Is(err, character.ErrNotFound) {
		return nil
	}
	if err != nil {
		return unavailable(err)
	}
	if existing.OwnerHash == token.OwnerHash {
		return nil
	}
	revoked, err := s.runtime.Sessions.RevokeAllForCharacter(ctx, int64(token.CharacterID))
	if err != nil {
		return unavailable(err)
	}
	s.runtime.RevokeAtCCP(ctx, revoked.Tokens)

	return nil
}
