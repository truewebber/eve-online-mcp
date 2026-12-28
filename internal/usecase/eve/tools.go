package eve

import (
	"context"
	"errors"
	"sync"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/domain/confirm"
	"github.com/truewebber/eve-online-mcp/internal/domain/mutation"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

var (
	errESIRequired       = errors.New("eve: ESI client is required")
	errResolverRequired  = errors.New("eve: name resolver is required")
	errConfirmsRequired  = errors.New("eve: confirm repository is required")
	errMutationsRequired = errors.New("eve: mutation repository is required")
	errLoggerRequired    = errors.New("eve: logger is required")
)

type Options struct {
	ESI       esi.Client
	Resolver  esi.Resolver
	Confirms  confirm.Repository
	Mutations mutation.Repository
	Logger    log.Logger
}

type Tools struct {
	esi       esi.Client
	resolver  esi.Resolver
	confirms  confirm.Repository
	mutations mutation.Repository
	logger    log.Logger
	mu        sync.Mutex
	actors    map[int]*actor
}

func New(opts Options) (*Tools, error) {
	switch {
	case opts.ESI == nil:
		return nil, errESIRequired
	case opts.Resolver == nil:
		return nil, errResolverRequired
	case opts.Confirms == nil:
		return nil, errConfirmsRequired
	case opts.Mutations == nil:
		return nil, errMutationsRequired
	case opts.Logger == nil:
		return nil, errLoggerRequired
	}

	return &Tools{
		esi:       opts.ESI,
		resolver:  opts.Resolver,
		confirms:  opts.Confirms,
		mutations: opts.Mutations,
		logger:    opts.Logger,
		actors:    map[int]*actor{},
	}, nil
}

// actor is one character calling the tools. Its ESI client carries the character's request
// allowance and error budget, so it is kept for as long as the session is.
type actor struct {
	*session.Session

	ESI      esi.Client
	Resolver esi.Resolver
	Guard    *writeGuard
	Logger   log.Logger
	guarded  int64
}

func (a *actor) scopedCharacter(ctx context.Context, scope, what string) (*session.Character, error) {
	token, err := a.Character(ctx)
	if err != nil {
		return nil, wrap("scopedCharacter", err)
	}
	if err := a.RequireScope(token, scope, what); err != nil {
		return nil, wrap("scopedCharacter", err)
	}

	return token, nil
}

type sessionTokens struct{ session *session.Session }

func (t sessionTokens) AccessToken(ctx context.Context, _ int) (string, error) {
	token, err := t.session.AccessToken(ctx)

	return token, wrap("AccessToken", err)
}

func (t *Tools) actorOf(sess *session.Session) *actor {
	t.mu.Lock()
	defer t.mu.Unlock()
	known, kept := t.actors[sess.CharacterID]
	kept = kept && known.Session == sess
	if kept && known.guarded == sess.SessionID {
		return known
	}
	guard := &writeGuard{
		confirms: t.confirms, mutations: t.mutations, logger: t.logger,
		characterID: int64(sess.CharacterID), sessionID: sess.SessionID,
	}
	a := &actor{Session: sess, Guard: guard, Logger: t.logger, guarded: sess.SessionID}
	if kept {
		a.ESI, a.Resolver = known.ESI, known.Resolver
	} else {
		a.ESI = t.esi.ForUser(sessionTokens{session: sess})
		a.Resolver = t.resolver.ForUser(a.ESI)
	}
	t.actors[sess.CharacterID] = a

	return a
}

func run[In any](ctx context.Context, t *Tools, in In, tool func(context.Context, *actor, In) (any, error)) (any, error) {
	sess, err := session.From(ctx)
	if err != nil {
		return nil, failed(err)
	}
	a := t.actorOf(sess)
	out, err := tool(ctx, a, in)
	if err != nil {
		t.logger.Error("eve: tool", "err", err, "character", sess.CharacterID)

		return nil, failed(err)
	}

	return out, nil
}
