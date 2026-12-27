package grant

import (
	"context"
	"errors"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/authcode"
	"github.com/truewebber/eve-online-mcp/internal/domain/session"
)

var (
	errSSORequired      = errors.New("grant: SSO client is required")
	errSessionsRequired = errors.New("grant: session repository is required")
	errCodesRequired    = errors.New("grant: auth-code repository is required")
	errLoggerRequired   = errors.New("grant: logger is required")
)

type Cleared struct {
	CharacterID  int64
	RefreshToken string
}

type Options struct {
	SSO      sso.Client
	Sessions session.Repository
	Codes    authcode.Repository
	Logger   log.Logger
}

type Revoker struct {
	sso      sso.Client
	sessions session.Repository
	codes    authcode.Repository
	logger   log.Logger
}

func NewRevoker(opts Options) (*Revoker, error) {
	switch {
	case opts.SSO == nil:
		return nil, errSSORequired
	case opts.Sessions == nil:
		return nil, errSessionsRequired
	case opts.Codes == nil:
		return nil, errCodesRequired
	case opts.Logger == nil:
		return nil, errLoggerRequired
	}

	return &Revoker{sso: opts.SSO, sessions: opts.Sessions, codes: opts.Codes, logger: opts.Logger}, nil
}

// Revoke asks CCP to end the grants of the cleared tokens. One revoke ends every grant CCP
// holds for the character, so nothing is sent for a character that is signed in or signing in:
// the request would end that sign-in too.
func (r *Revoker) Revoke(ctx context.Context, cleared []Cleared) {
	for _, c := range cleared {
		r.sso.ForgetAccess(c.RefreshToken)
		inUse, err := r.signedInOrSigningIn(ctx, c.CharacterID)
		if err != nil {
			r.logger.Error("grant: revoke at CCP not sent", "character_id", c.CharacterID, "err", err)

			continue
		}
		if inUse {
			continue
		}
		if err := r.sso.Revoke(ctx, c.RefreshToken); err != nil {
			r.logger.Error("grant: revoke at CCP", "character_id", c.CharacterID, "err", err)
		}
	}
}

func (r *Revoker) Forget(cleared []Cleared) {
	for _, c := range cleared {
		r.sso.ForgetAccess(c.RefreshToken)
	}
}

func (r *Revoker) signedInOrSigningIn(ctx context.Context, characterID int64) (bool, error) {
	signedIn, err := r.sessions.HasLive(ctx, characterID)
	if err != nil {
		return false, wrap("signedInOrSigningIn", err)
	}
	if signedIn {
		return true, nil
	}
	signingIn, err := r.codes.HasUnexpired(ctx, characterID)

	return signingIn, wrap("signedInOrSigningIn", err)
}
