package eve

import (
	"errors"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

type Kind int

const (
	KindError Kind = iota + 1
	KindAuth
	KindWriteBlocked
	KindUserRateLimited
	KindESIRateLimited
	KindESI
)

type Reason int

const (
	ReasonGeneric Reason = iota + 1
	ReasonValidation
	ReasonAuth
	ReasonScope
	ReasonGrant
	ReasonNPCCorp
	ReasonCorpRole
	ReasonNoCorporation
	ReasonMailCap
	ReasonConfirmUnknown
	ReasonConfirmArgs
	ReasonConfirmTool
	ReasonCapability
	ReasonAllowanceSpent
	ReasonBudgetSpent
	ReasonESILimit
	ReasonESI
	ReasonUnresolved
	ReasonAmbiguous
	ReasonWriteBlocked
	ReasonCSPAUnpriced
	ReasonCSPAExceeds
	ReasonNoFitting
	ReasonPartialWrite
	ReasonNoRoute
)

// ToolError is a tool call that did not answer. Kind and Reason are what the transport may say
// about it; the cause is for the log. What an adapter said about waiting or a status is
// copied into this package's types, so the transport reads it without the adapter.
type ToolError struct {
	Kind   Kind
	Reason Reason
	detail error
	cause  error
}

func (f ToolError) Error() string { return f.cause.Error() }

func (f ToolError) Unwrap() []error {
	if f.detail == nil {
		return []error{f.cause}
	}

	return []error{f.detail, f.cause}
}

type UserLimitedError struct {
	RetrySec int
	RetryAt  time.Time
}

func (UserLimitedError) Error() string { return "eve: the character's ESI allowance is spent" }

type ESILimitedError struct {
	Status   int
	RetrySec int
	RetryAt  time.Time
	Remain   *int
	ResetSec *int
}

func (ESILimitedError) Error() string { return "eve: CCP's ESI error limit is spent" }

type ESIRefusedError struct {
	Status int
}

func (ESIRefusedError) Error() string { return "eve: ESI refused the request" }

func failed(err error) error {
	return ToolError{Kind: kindOf(err), Reason: reasonOf(err), detail: detailOf(err), cause: err}
}

func kindOf(err error) Kind {
	switch {
	case errors.Is(err, session.ErrNoSession), errors.Is(err, session.ErrDeadSession),
		errors.Is(err, session.ErrMissingScope), errors.Is(err, sso.ErrInvalidGrant),
		errors.Is(err, write.ErrMissingWriteScope):
		return KindAuth
	case errors.Is(err, errNPCCorp), errors.Is(err, errMissingCorpRole), errors.Is(err, errNoCorporation):
		return KindError
	case errors.As(err, new(sso.Error)):
		return KindAuth
	case errors.As(err, new(write.BlockedError)), writeBlocked(err):
		return KindWriteBlocked
	case errors.As(err, new(esi.UserLimitedError)):
		return KindUserRateLimited
	case errors.As(err, new(esi.RateLimitedError)):
		return KindESIRateLimited
	case errors.As(err, new(esi.Error)), errors.As(err, new(PartialWriteError)):
		return KindESI
	default:
		return KindError
	}
}

func writeBlocked(err error) bool {
	return errors.Is(err, write.ErrMailCap) ||
		errors.Is(err, write.ErrConfirmUnknown) ||
		errors.Is(err, write.ErrConfirmArgs) ||
		errors.Is(err, write.ErrConfirmTool) ||
		errors.Is(err, write.ErrUnknownCapability)
}

func detailOf(err error) error {
	if ul, ok := errors.AsType[esi.UserLimitedError](err); ok {
		return UserLimitedError{RetrySec: ul.RetrySec, RetryAt: ul.RetryAt}
	}
	if rl, ok := errors.AsType[esi.RateLimitedError](err); ok {
		return ESILimitedError{
			Status: rl.Status, RetrySec: rl.RetrySec, RetryAt: rl.RetryAt, Remain: rl.Remain, ResetSec: rl.ResetSec,
		}
	}
	if ee, ok := errors.AsType[esi.Error](err); ok {
		return ESIRefusedError{Status: ee.Status}
	}

	return nil
}

func reasonOf(err error) Reason {
	if _, ok := errors.AsType[ValidationError](err); ok {
		return ReasonValidation
	}
	if reason, ok := reasonFromIs(err); ok {
		return reason
	}

	return reasonFromAs(err)
}

func reasonFromIs(err error) (Reason, bool) {
	for _, row := range []struct {
		err    error
		reason Reason
	}{
		{session.ErrNoSession, ReasonAuth},
		{session.ErrDeadSession, ReasonAuth},
		{session.ErrMissingScope, ReasonScope},
		{write.ErrMissingWriteScope, ReasonScope},
		{sso.ErrInvalidGrant, ReasonGrant},
		{errNPCCorp, ReasonNPCCorp},
		{errMissingCorpRole, ReasonCorpRole},
		{errNoCorporation, ReasonNoCorporation},
		{write.ErrMailCap, ReasonMailCap},
		{write.ErrConfirmUnknown, ReasonConfirmUnknown},
		{write.ErrConfirmArgs, ReasonConfirmArgs},
		{write.ErrConfirmTool, ReasonConfirmTool},
		{write.ErrUnknownCapability, ReasonCapability},
		{esi.ErrAllowanceSpent, ReasonAllowanceSpent},
		{esi.ErrBudgetSpent, ReasonBudgetSpent},
		{ErrCSPAUnpriced, ReasonCSPAUnpriced},
		{ErrNoRoute, ReasonNoRoute},
	} {
		if errors.Is(err, row.err) {
			return row.reason, true
		}
	}

	return 0, false
}

func reasonFromAs(err error) Reason {
	switch {
	case errors.As(err, new(esi.RateLimitedError)):
		return ReasonESILimit
	case errors.As(err, new(esi.Error)):
		return ReasonESI
	case errors.As(err, new(PreviewReadError)):
		return ReasonCSPAUnpriced
	case errors.As(err, new(CSPAExceedsError)):
		return ReasonCSPAExceeds
	case errors.As(err, new(UnresolvedError)):
		return ReasonUnresolved
	case errors.As(err, new(AmbiguousError)):
		return ReasonAmbiguous
	case errors.As(err, new(FittingNotFoundError)):
		return ReasonNoFitting
	case errors.As(err, new(PartialWriteError)):
		return ReasonPartialWrite
	case errors.As(err, new(sso.Error)):
		return ReasonAuth
	case errors.As(err, new(write.BlockedError)):
		return ReasonWriteBlocked
	default:
		return ReasonGeneric
	}
}
