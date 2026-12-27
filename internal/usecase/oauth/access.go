package oauth

import (
	"context"
	"strconv"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

type Access struct {
	CharacterID int
	SessionID   int64
	ExpiresAt   time.Time
}

func (s *Server) VerifyAccess(ctx context.Context, token string) (Access, error) {
	access, err := s.parseAccess(token)
	if err != nil {
		return Access{}, ErrInvalidToken
	}
	if !s.live(ctx, access.CharacterID, access.SessionID) {
		return Access{}, ErrInvalidToken
	}

	return access, nil
}

// Attach answers the context the tools read the character's session from.
func (s *Server) Attach(ctx context.Context, access Access) (context.Context, error) {
	if !s.live(ctx, access.CharacterID, access.SessionID) {
		return ctx, ErrInvalidToken
	}

	return session.With(ctx, s.sessionFor(access.CharacterID, access.SessionID)), nil
}

func (s *Server) sessionFor(characterID int, sessionID int64) *session.Session {
	key := strconv.Itoa(characterID)
	if v, ok := s.attached.Load(key); ok {
		if sess, ok := v.(*session.Session); ok {
			if sess.SessionID != sessionID {
				sess.RebuildGrant(sessionID)
			}

			return sess
		}
	}
	sess := s.runtime.ForCharacter(characterID, sessionID)
	s.attached.Store(key, sess)

	return sess
}

func (s *Server) live(ctx context.Context, characterID int, sessionID int64) bool {
	row, err := s.sessions.LiveByID(ctx, sessionID)
	if err != nil || row.CharacterID != int64(characterID) {
		return false
	}
	if len(write.MissingScopes(row.Scopes)) == 0 {
		return true
	}
	if _, err := s.sessions.Revoke(ctx, sessionID); err != nil {
		s.logger.Error("oauth: revoke after scope drift", "sid", sessionID, "err", err)
	}

	return false
}
