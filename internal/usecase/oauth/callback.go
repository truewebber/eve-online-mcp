package oauth

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/loginstate"
	"github.com/truewebber/eve-online-mcp/internal/domain/oauthclient"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

type AuthorizeRequest struct {
	ClientID      string
	RedirectURI   string
	State         string
	CodeChallenge string
}

type Authorization struct {
	RedirectURI string
	State       string
	Code        string
}

type Pending struct {
	RedirectURI string
	State       string
}

type ReturnError struct {
	RedirectURI string
	State       string
	err         error
}

func (e ReturnError) Error() string { return e.err.Error() }

func (e ReturnError) Unwrap() error { return e.err }

func (s *Server) Authorize(ctx context.Context, in AuthorizeRequest) (string, error) {
	if !s.redirectAllowed(in.RedirectURI) {
		return "", ErrRedirectNotAllowed
	}
	if err := s.checkRegistration(ctx, in.ClientID, in.RedirectURI); err != nil {
		return "", err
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

func (s *Server) checkRegistration(ctx context.Context, clientID, redirectURI string) error {
	client, err := s.clients.Get(ctx, clientID)
	if errors.Is(err, oauthclient.ErrNotFound) {
		return ErrClientNotRegistered
	}
	if err != nil {
		return wrap("checkRegistration", err)
	}
	registered := slices.ContainsFunc(client.RedirectURIs, func(uri string) bool { return sameRedirect(uri, redirectURI) })
	if !registered {
		return ErrRedirectNotRegistered
	}

	return nil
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
