package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/character"
	dbsession "github.com/truewebber/eve-online-mcp/internal/domain/session"
	"github.com/truewebber/eve-online-mcp/internal/usecase/grant"
)

const (
	idleConnFactor = 2
	requestTimeout = 30 * time.Second
	maxConcurrency = 8
)

var (
	ErrSSORequired        = errors.New("session: SSO client is required")
	ErrCharactersRequired = errors.New("session: character repository is required")
	ErrSessionsRequired   = errors.New("session: session repository is required")
	ErrCodesRequired      = errors.New("session: auth-code repository is required")
	ErrWithinTxRequired   = errors.New("session: transaction runner is required")
	ErrLoggerRequired     = errors.New("session: logger is required")
	ErrNoSession          = errors.New("session: not tied to a login")
	ErrDeadSession        = errors.New("session: character no longer authorized")
	ErrMissingScope       = errors.New("session: missing scope")
)

type TxRunner func(ctx context.Context, fn func(context.Context) error) error

type Options struct {
	SSO        sso.Client
	Characters character.Repository
	Sessions   dbsession.Repository
	Codes      authcode.Repository
	WithinTx   TxRunner
	Logger     log.Logger
}

type Session struct {
	CharacterID int
	SessionID   int64
	characters  character.Repository
	sessions    dbsession.Repository
	codes       authcode.Repository
	withinTx    TxRunner
	sso         sso.Client
	logger      log.Logger
	grants      *grant.Revoker
	grantMu     sync.Mutex
	grant       *grantState
}

func Open(opts Options) (*Session, error) {
	if err := checkOptions(opts); err != nil {
		return nil, err
	}
	grants, err := grant.NewRevoker(grant.Options{
		SSO: opts.SSO, Sessions: opts.Sessions, Codes: opts.Codes, Logger: opts.Logger,
	})
	if err != nil {
		return nil, wrap("Open", err)
	}

	return &Session{
		characters: opts.Characters,
		sessions:   opts.Sessions,
		codes:      opts.Codes,
		withinTx:   opts.WithinTx,
		sso:        opts.SSO,
		logger:     opts.Logger,
		grants:     grants,
		grant:      &grantState{},
	}, nil
}

func checkOptions(opts Options) error {
	switch {
	case opts.SSO == nil:
		return ErrSSORequired
	case opts.Characters == nil:
		return ErrCharactersRequired
	case opts.Sessions == nil:
		return ErrSessionsRequired
	case opts.Codes == nil:
		return ErrCodesRequired
	case opts.WithinTx == nil:
		return ErrWithinTxRequired
	case opts.Logger == nil:
		return ErrLoggerRequired
	default:
		return nil
	}
}

func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{
			MaxIdleConns:        maxConcurrency * idleConnFactor,
			MaxIdleConnsPerHost: maxConcurrency * idleConnFactor,
		},
	}
}

type ctxKey struct{}

func With(ctx context.Context, s *Session) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

func From(ctx context.Context) (*Session, error) {
	s, ok := ctx.Value(ctxKey{}).(*Session)
	if !ok || s == nil {
		return nil, wrap("From", ErrNoSession)
	}

	return s, nil
}

func (s *Session) ForCharacter(characterID int, sessionID int64) *Session {
	return &Session{
		CharacterID: characterID,
		SessionID:   sessionID,
		characters:  s.characters,
		sessions:    s.sessions,
		codes:       s.codes,
		withinTx:    s.withinTx,
		sso:         s.sso,
		logger:      s.logger,
		grants:      s.grants,
		grant:       &grantState{},
	}
}

func (s *Session) Character(ctx context.Context) (*Character, error) {
	if s.CharacterID == 0 || s.SessionID == 0 {
		return nil, wrap("Character", ErrNoSession)
	}
	row, err := s.sessions.LiveByID(ctx, s.SessionID)
	if err != nil || row.CharacterID != int64(s.CharacterID) {
		return nil, wrap("Character", ErrDeadSession)
	}
	ident, err := s.characters.Get(ctx, int64(s.CharacterID))
	if err != nil || !ident.Live() {
		return nil, wrap("Character", ErrDeadSession)
	}
	if err := s.revokeIfScopesFallShort(ctx, row.Scopes); err != nil {
		return nil, wrap("Character", err)
	}

	return &Character{
		CharacterID:   int(ident.ID),
		CharacterName: ident.Name,
		OwnerHash:     ident.OwnerHash,
		Scopes:        row.Scopes,
	}, nil
}

func (s *Session) ExpiresAt(ctx context.Context) (time.Time, error) {
	if s.SessionID == 0 {
		return time.Time{}, wrap("ExpiresAt", ErrNoSession)
	}
	row, err := s.sessions.LiveByID(ctx, s.SessionID)
	if err != nil {
		return time.Time{}, wrap("ExpiresAt", err)
	}

	return row.ValidTil, nil
}

func (s *Session) RequireScope(token *Character, scope, what string) error {
	return s.RequireGranted(token.CharacterName, token.Scopes, scope, what)
}

func (s *Session) RequireGranted(characterName string, scopes []string, scope, what string) error {
	if s.HasGranted(scopes, scope) {
		return nil
	}

	return wrap("RequireScope", fmt.Errorf("%w: %s %s %s", ErrMissingScope, characterName, scope, what))
}

func (s *Session) HasScope(token *Character, scope string) bool {
	return s.HasGranted(token.Scopes, scope)
}

func (s *Session) HasGranted(scopes []string, scope string) bool {
	return slices.Contains(scopes, scope)
}
