package oauth

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Tokens struct {
	Access  string
	Refresh string
}

type subject struct {
	characterID int
	sessionID   int64
}

func (s *Server) IssueAccess(characterID int, sessionID int64) (string, error) {
	return s.issueAccess(characterID, sessionID)
}

func (s *Server) issueTokens(characterID int, sessionID int64, validTil time.Time) (Tokens, error) {
	access, err := s.issueAccess(characterID, sessionID)
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := s.issueRefresh(characterID, sessionID, validTil)
	if err != nil {
		return Tokens{}, err
	}

	return Tokens{Access: access, Refresh: refresh}, nil
}

func (s *Server) issueAccess(characterID int, sessionID int64) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":    strconv.Itoa(characterID),
		claimSID: sessionID,
		"aud":    s.ResourceURL(),
		"iss":    s.Base(),
		"iat":    now.Unix(),
		"exp":    now.Add(AccessTTL).Unix(),
		"scope":  ScopeEVE,
	})
	signed, err := tok.SignedString(s.hmacKey)

	return signed, wrap("issueAccess", err)
}

func (s *Server) issueRefresh(characterID int, sessionID int64, validTil time.Time) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":    strconv.Itoa(characterID),
		claimSID: sessionID,
		"typ":    typRefresh,
		"iss":    s.Base(),
		"iat":    now.Unix(),
		"exp":    validTil.Unix(),
	})
	signed, err := tok.SignedString(s.hmacKey)

	return signed, wrap("issueRefresh", err)
}

func (s *Server) signingKey(t *jwt.Token) (any, error) {
	if t.Method != jwt.SigningMethodHS256 {
		return nil, errBadAlg
	}

	return s.hmacKey, nil
}

func (s *Server) parseRefresh(raw string) (subject, error) {
	tok, err := jwt.Parse(raw, s.signingKey, jwt.WithIssuer(s.Base()), jwt.WithLeeway(JWTLeeway))
	if err != nil || !tok.Valid {
		return subject{}, errBadClaims
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return subject{}, errBadClaims
	}
	if claims["typ"] != typRefresh {
		return subject{}, errNotRefresh
	}

	return subjectOf(claims)
}

func (s *Server) parseAccess(token string) (Access, error) {
	tok, err := jwt.Parse(token, s.signingKey,
		jwt.WithAudience(s.ResourceURL()), jwt.WithIssuer(s.Base()), jwt.WithLeeway(JWTLeeway))
	if err != nil || !tok.Valid {
		return Access{}, errBadClaims
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || claims["typ"] == typRefresh {
		return Access{}, errBadClaims
	}
	who, err := subjectOf(claims)
	if err != nil {
		return Access{}, err
	}
	exp, ok := claims["exp"].(float64)
	if !ok {
		return Access{}, errBadClaims
	}

	return Access{CharacterID: who.characterID, SessionID: who.sessionID, ExpiresAt: time.Unix(int64(exp), 0)}, nil
}

func subjectOf(claims jwt.MapClaims) (subject, error) {
	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return subject{}, errNoSub
	}
	id, err := strconv.Atoi(sub)
	if err != nil || id == 0 {
		return subject{}, errBadCharacter
	}
	sid, ok := claimInt64(claims[claimSID])
	if !ok || sid == 0 {
		return subject{}, errNoSID
	}

	return subject{characterID: id, sessionID: sid}, nil
}

func claimInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()

		return i, err == nil
	case string:
		i, err := strconv.ParseInt(n, 10, 64)

		return i, err == nil
	default:
		return 0, false
	}
}
