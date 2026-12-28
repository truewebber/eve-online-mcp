package session

import (
	"context"
	"errors"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/usecase/grant"
)

const refreshMargin = 60 * time.Second

type grantState struct {
	refresh string
	access  string
	expiry  time.Time
}

func (g *grantState) live() string {
	if g.access == "" {
		return ""
	}
	if time.Now().After(g.expiry.Add(-refreshMargin)) {
		return ""
	}

	return g.access
}

type ParkedGrant struct {
	Code         string
	CharacterID  int64
	RefreshToken string
	Scopes       []string
	MCPClientID  string
	ClientName   string
	IP           string
}

type SignedIn struct {
	Code          string
	ExpiresAt     time.Time
	CharacterID   int64
	CharacterName string
	OwnerHash     string
	RefreshToken  string
	Scopes        []string
	MCPClientID   string
	RedirectURI   string
	CodeChallenge string
}

type Opened struct {
	SessionID   int64
	CharacterID int64
	ValidTil    time.Time
}

type LoggedOut struct {
	CharacterID   int64
	CharacterName string
}

// Park writes the character and its parked grant in one transaction under the character lock,
// the one sign-out takes: a sign-out sees either nothing of this sign-in or its code.
func (s *Session) Park(ctx context.Context, in SignedIn) error {
	scopes := in.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	var replaced []grant.Cleared
	err := s.withinTx(ctx, func(ctx context.Context) error {
		if err := s.sessions.LockCharacter(ctx, in.CharacterID); err != nil {
			return wrap("Park", err)
		}
		cleared, err := s.revokeOnOwnerHashChange(ctx, in.CharacterID, in.OwnerHash)
		if err != nil {
			return err
		}
		replaced = cleared
		if err := s.characters.Upsert(ctx, character.Character{
			ID: in.CharacterID, Name: in.CharacterName, OwnerHash: in.OwnerHash,
		}); err != nil {
			return wrap("Park", err)
		}

		return wrap("Park", s.codes.Put(ctx, authcode.Code{
			Value:         in.Code,
			CharacterID:   in.CharacterID,
			RefreshToken:  in.RefreshToken,
			Scopes:        scopes,
			MCPClientID:   in.MCPClientID,
			RedirectURI:   in.RedirectURI,
			CodeChallenge: in.CodeChallenge,
			ExpiresAt:     in.ExpiresAt,
		}))
	})
	if err != nil {
		return wrap("Park", err)
	}
	s.grants.Forget(replaced)

	return nil
}

func (s *Session) revokeOnOwnerHashChange(ctx context.Context, characterID int64, ownerHash string) ([]grant.Cleared, error) {
	existing, err := s.characters.Get(ctx, characterID)
	if errors.Is(err, character.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap("revokeOnOwnerHashChange", err)
	}
	if existing.OwnerHash == ownerHash {
		return nil, nil
	}
	replaced, err := s.sessions.RevokeAllForCharacter(ctx, characterID)
	if err != nil {
		return nil, wrap("revokeOnOwnerHashChange", err)
	}

	return clearedOf(replaced), nil
}

func (s *Session) Redeem(ctx context.Context, parked ParkedGrant) (Opened, error) {
	var (
		created  *dbsession.Session
		replaced dbsession.Revoked
	)
	err := s.withinTx(ctx, func(ctx context.Context) error {
		if err := s.sessions.LockCharacter(ctx, parked.CharacterID); err != nil {
			return wrap("Redeem", err)
		}
		if _, err := s.codes.Take(ctx, parked.Code); err != nil {
			return wrap("Redeem", err)
		}
		revoked, err := s.sessions.RevokeAllForCharacter(ctx, parked.CharacterID)
		if err != nil {
			return wrap("Redeem", err)
		}
		row, err := s.sessions.Create(ctx, dbsession.Session{
			CharacterID:  parked.CharacterID,
			RefreshToken: parked.RefreshToken,
			Scopes:       parked.Scopes,
			MCPClientID:  parked.MCPClientID,
			ClientName:   parked.ClientName,
			IP:           parked.IP,
		})
		if err != nil {
			return wrap("Redeem", err)
		}
		created, replaced = row, revoked

		return nil
	})
	if err != nil {
		return Opened{}, wrap("Redeem", err)
	}
	s.grants.Forget(clearedOf(replaced))

	return Opened{SessionID: created.ID, CharacterID: created.CharacterID, ValidTil: created.ValidTil}, nil
}

func (s *Session) Logout(ctx context.Context) (LoggedOut, error) {
	row, err := s.characters.Get(ctx, int64(s.CharacterID))
	if err != nil {
		return LoggedOut{}, wrap("Logout", err)
	}
	var revoked dbsession.Revoked
	err = s.withinTx(ctx, func(ctx context.Context) error {
		if err := s.sessions.LockCharacter(ctx, int64(s.CharacterID)); err != nil {
			return wrap("Logout", err)
		}
		revoked, err = s.sessions.Revoke(ctx, s.SessionID)
		if err != nil {
			return wrap("Logout", err)
		}

		return s.deleteCharacterUnlessSigningIn(ctx)
	})
	if err != nil {
		return LoggedOut{}, wrap("Logout", err)
	}
	s.grants.Revoke(ctx, clearedOf(revoked))

	return LoggedOut{CharacterID: row.ID, CharacterName: row.Name}, nil
}

// A sign-in parked in auth_codes becomes a session at the token exchange, and a session of a
// soft-deleted character answers nothing.
func (s *Session) deleteCharacterUnlessSigningIn(ctx context.Context) error {
	signingIn, err := s.codes.HasUnexpired(ctx, int64(s.CharacterID))
	if err != nil {
		return wrap("Logout", err)
	}
	if signingIn {
		return nil
	}

	return wrap("Logout", s.characters.Delete(ctx, int64(s.CharacterID)))
}

func clearedOf(revoked dbsession.Revoked) []grant.Cleared {
	out := make([]grant.Cleared, 0, len(revoked.Cleared))
	for _, c := range revoked.Cleared {
		out = append(out, grant.Cleared(c))
	}

	return out
}

func (s *Session) RebuildGrant(sessionID int64) {
	s.grantMu.Lock()
	defer s.grantMu.Unlock()
	s.SessionID = sessionID
	s.grant = &grantState{}
}

// AccessToken is the EVE access token of this session's grant, refreshed at CCP when the kept one is about to expire.
func (s *Session) AccessToken(ctx context.Context) (string, error) {
	s.grantMu.Lock()
	sid := s.SessionID
	if tok := s.grant.live(); tok != "" {
		s.grantMu.Unlock()

		return tok, nil
	}
	expected := s.grant.refresh
	s.grantMu.Unlock()
	if expected == "" {
		if row, err := s.sessions.LiveByID(ctx, sid); err == nil {
			expected = row.RefreshToken
		}
	}

	var access string
	err := s.sessions.LockForRefresh(ctx, sid, func(row string) (string, error) {
		fresh, err := s.refreshLocked(ctx, expected, row)
		access = fresh.access

		return fresh.refresh, err
	})
	if errors.Is(err, sso.ErrInvalidGrant) {
		if _, revErr := s.sessions.Revoke(ctx, sid); revErr != nil {
			s.logger.Error("session: revoke after invalid_grant", "sid", sid, "err", revErr)
		}

		return "", wrap("AccessToken", err)
	}
	if err != nil {
		return "", wrap("AccessToken", err)
	}

	return access, nil
}

type freshGrant struct {
	access, refresh string
}

// refreshLocked runs while the session row is locked. A refresh token other than the expected one means
// another holder of the session refreshed first; its access token is used while it lives. Otherwise CCP is asked.
func (s *Session) refreshLocked(ctx context.Context, expected, row string) (freshGrant, error) {
	s.grantMu.Lock()
	defer s.grantMu.Unlock()
	if expected != "" && row != expected {
		s.grant.refresh = row
		if tok := s.grant.live(); tok != "" {
			return freshGrant{access: tok, refresh: row}, nil
		}
	}
	tok, err := s.sso.AccessToken(ctx, row)
	if err != nil {
		return freshGrant{}, wrap("AccessToken", err)
	}
	s.grant = &grantState{refresh: tok.RefreshToken, access: tok.AccessToken, expiry: tok.AccessExpiresAt}

	return freshGrant{access: tok.AccessToken, refresh: tok.RefreshToken}, nil
}

func (s *Session) revokeIfScopesFallShort(ctx context.Context, granted []string) error {
	if len(write.MissingScopes(granted)) == 0 {
		return nil
	}
	if _, err := s.sessions.Revoke(ctx, s.SessionID); err != nil {
		s.logger.Error("session: revoke after scope drift", "sid", s.SessionID, "err", err)
	}

	return wrap("revokeIfScopesFallShort", ErrMissingScope)
}
