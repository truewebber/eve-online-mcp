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

type AuthorizeRequest struct {
	ClientID      string
	RedirectURI   string
	State         string
	CodeChallenge string
}

// Authorization is this server's code for the client that started the sign-in.
type Authorization struct {
	RedirectURI string
	State       string
	Code        string
}

// Pending is a sign-in that is over without a code: the client to tell so.
type Pending struct {
	RedirectURI string
	State       string
}

// ReturnError is a failed sign-in whose client is known and has an absolute redirect_uri.
type ReturnError struct {
	RedirectURI string
	State       string
	err         error
}

func (e ReturnError) Error() string { return e.err.Error() }

func (e ReturnError) Unwrap() error { return e.err }

// Authorize answers the CCP sign-in page the browser goes to.
func (s *Server) Authorize(ctx context.Context, in AuthorizeRequest) (string, error) {
	if !s.redirectAllowed(in.RedirectURI) {
		return "", ErrRedirectNotAllowed
	}
	prep, err := s.login.PrepareLogin(nil)
	if err != nil {
		return "", returnToClient(in.RedirectURI, in.State, err)
	}
	err = s.logins.Put(ctx, loginstate.Login{
		State: prep.State, PKCEVerifier: prep.Verifier, Scopes: prep.Scopes,
		MCPClientID: in.ClientID, RedirectURI: in.RedirectURI, MCPState: in.State, CodeChallenge: in.CodeChallenge,
	})
	if err != nil {
		return "", returnToClient(in.RedirectURI, in.State, err)
	}

	return prep.URL, nil
}

func (s *Server) CompleteCallback(ctx context.Context, code, eveState string) (Authorization, error) {
	st, err := s.logins.Take(ctx, eveState)
	if errors.Is(err, loginstate.ErrNotFound) {
		return Authorization{}, ErrUnknownLogin
	}
	if err != nil {
		return Authorization{}, unavailable(err)
	}
	token, err := s.login.ExchangeCode(ctx, code, st.PKCEVerifier)
	if err != nil {
		return Authorization{}, returnToClient(st.RedirectURI, st.MCPState, classifySSO(err))
	}
	in := signedIn(st, token)
	if err := s.finishMCP(ctx, in); err != nil {
		return Authorization{}, returnToClient(st.RedirectURI, st.MCPState, err)
	}

	return Authorization{RedirectURI: in.RedirectURI, State: st.MCPState, Code: in.Code}, nil
}

// RefuseCallback ends the sign-in CCP refused and answers whose it was.
func (s *Server) RefuseCallback(ctx context.Context, eveState string) (Pending, error) {
	if eveState == "" {
		return Pending{}, ErrUnknownLogin
	}
	st, err := s.logins.Take(ctx, eveState)
	if errors.Is(err, loginstate.ErrNotFound) {
		return Pending{}, ErrUnknownLogin
	}
	if err != nil {
		return Pending{}, unavailable(err)
	}
	if !absolute(st.RedirectURI) {
		return Pending{}, errRedirectNotAbsolute
	}

	return Pending{RedirectURI: st.RedirectURI, State: st.MCPState}, nil
}

func returnToClient(redirectURI, state string, err error) error {
	if !absolute(redirectURI) {
		return err
	}

	return ReturnError{RedirectURI: redirectURI, State: state, err: err}
}

func absolute(redirectURI string) bool {
	u, err := url.Parse(redirectURI)

	return err == nil && u.IsAbs() && u.Host != ""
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

func (s *Server) finishMCP(ctx context.Context, in session.SignedIn) error {
	if missing := write.MissingScopes(in.Scopes); len(missing) > 0 {
		s.logger.Info("oauth: short grant", "character", in.CharacterName, "missing", missing)

		return ShortGrantError{Missing: missing}
	}
	if err := s.runtime.Park(ctx, in); err != nil {
		return unavailable(err)
	}
	if !absolute(in.RedirectURI) {
		return errRedirectNotAbsolute
	}
	s.logger.Info("oauth: mcp authorized", "character", in.CharacterName, "character_id", in.CharacterID)

	return nil
}
