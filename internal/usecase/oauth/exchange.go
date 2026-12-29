package oauth

import (
	"context"
	"errors"

	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

type CodeExchange struct {
	Code        string
	Verifier    string
	RedirectURI string
	ClientID    string
	IP          string
}

type TokenRefresh struct {
	RefreshToken string
	ClientID     string
}

func (s *Server) Exchange(ctx context.Context, in CodeExchange) (Tokens, error) {
	ac, err := s.codes.Get(ctx, in.Code)
	if errors.Is(err, authcode.ErrNotFound) {
		return Tokens{}, ErrInvalidGrant
	}
	if err != nil {
		return Tokens{}, wrap("Exchange", err)
	}
	if in.RedirectURI != "" && in.RedirectURI != ac.RedirectURI {
		return Tokens{}, ErrInvalidGrant
	}
	if in.ClientID != "" && in.ClientID != ac.MCPClientID {
		return Tokens{}, ErrInvalidGrant
	}
	if !pkceOK(ac.CodeChallenge, in.Verifier) {
		return Tokens{}, ErrInvalidGrant
	}
	opened, err := s.runtime.Redeem(ctx, session.ParkedGrant{
		Code:         ac.Value,
		CharacterID:  ac.CharacterID,
		RefreshToken: ac.RefreshToken,
		Scopes:       ac.Scopes,
		MCPClientID:  ac.MCPClientID,
		ClientName:   s.clientName(ctx, ac.MCPClientID),
		IP:           in.IP,
	})
	if errors.Is(err, authcode.ErrNotFound) {
		return Tokens{}, ErrInvalidGrant
	}
	if err != nil {
		return Tokens{}, wrap("Exchange", err)
	}

	return s.issueTokens(int(opened.CharacterID), opened.SessionID, opened.ValidTil)
}

func (s *Server) Refresh(ctx context.Context, in TokenRefresh) (Tokens, error) {
	who, err := s.parseRefresh(in.RefreshToken)
	if err != nil {
		return Tokens{}, ErrInvalidGrant
	}
	row, err := s.sessions.LiveByID(ctx, who.sessionID)
	if err != nil || row.CharacterID != int64(who.characterID) {
		return Tokens{}, ErrInvalidGrant
	}
	if in.ClientID != "" && in.ClientID != row.MCPClientID {
		return Tokens{}, ErrInvalidGrant
	}

	return s.issueTokens(who.characterID, who.sessionID, row.ValidTil)
}
