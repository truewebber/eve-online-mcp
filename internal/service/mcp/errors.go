package mcp

import (
	"errors"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
)

const (
	sentenceAuth         = "This connection is not authorized. Re-authenticate the MCP server (Authentication required) and try again."
	sentenceScope        = "This character is missing a required ESI scope. Re-authenticate the MCP server (Authentication required) and approve the full scope set."
	sentenceGrant        = "This connection's EVE grant was revoked or expired. Re-authenticate the MCP server (Authentication required) and try again."
	sentenceNPC          = "This character is in an NPC corporation. ESI corporation hangars, wallets and jobs only exist for player-created corporations. There is nothing for eve_corp_* to read. Call eve_corp_overview."
	sentenceRole         = "This character does not hold the corporation role ESI requires. Location-specific roles do not unlock these endpoints. Call eve_corp_overview."
	sentenceCorp         = "ESI did not return a corporation for this character. Try again shortly."
	sentenceMail         = "Mail budget exhausted: 5 mails in the last hour. Wait until an earlier send drops out of the rolling hour, then try again."
	sentenceConfirm      = "That confirm_token is unknown or has expired. Call the tool again without a token to get a fresh preview."
	sentenceConfirmArgs  = "The arguments changed since the preview was generated, so the token was discarded. Request a new preview and confirm that one."
	sentenceConfirmTool  = "This confirm_token was issued for a different tool. Call the intended tool again without a token to get a fresh preview."
	sentenceCapability   = "Unknown write capability."
	sentenceAllowance    = "This character's ESI request allowance is spent. Wait until retry_at, then call the same tool once. Do not retry in a loop."
	sentenceBudget       = "This character's ESI error budget is spent. Wait until retry_at, then call the same tool once. Do not retry in a loop."
	sentenceESILimit     = "CCP's ESI error limit is shared for this server's public IP. Wait until retry_at, then call the same tool once. Do not retry in a loop."
	sentenceESI          = "ESI rejected this request. Call eve_auth_status if this keeps happening."
	sentenceUnresolved   = "That name could not be resolved. Names must be exact — call eve_universe_search."
	sentenceAmbiguous    = "More than one match; confirm which one is meant with eve_universe_search."
	sentenceWrite        = "This write was blocked. Call the same tool again without a confirm_token to get a fresh preview."
	sentenceCSPAUnpriced = "The CSPA charge could not be priced, so nothing was attempted. Call eve_mail_send again shortly."
	sentenceCSPAExceeds  = "The priced CSPA charge exceeds approved_cost. Raise approved_cost or drop recipients."
	sentenceNoFitting    = "No fitting with that id. Call eve_fitting_list."
	sentencePartialWrite = "Partially applied. Call eve_contacts_set again with the same arguments."
	sentenceNoRoute      = "No gate route exists between those systems. They may be in wormhole space, or every path is excluded by `avoid`."
	sentenceGeneric      = "The request failed. Call eve_auth_status, then retry the same tool."
)

const (
	hintUserLimited = "Wait until retry_at, then call the same tool once. Do not retry in a loop."
	hintESILimited  = "CCP's ESI error limit is shared for this server's public IP. Wait until retry_at, then call the same tool once. Do not retry in a loop."
)

func kindName(kind eve.Kind) string {
	switch kind {
	case eve.KindAuth:
		return "AuthError"
	case eve.KindWriteBlocked:
		return "WriteBlocked"
	case eve.KindUserRateLimited:
		return "UserRateLimited"
	case eve.KindESIRateLimited:
		return "EsiRateLimited"
	case eve.KindESI:
		return "EsiError"
	case eve.KindError:
		return "Error"
	default:
		return "Error"
	}
}

// reasonSentences is the catalog: the one sentence the user reads for a reason.
// A validation failure names its field instead, in sentence.
func reasonSentences() map[eve.Reason]string {
	return map[eve.Reason]string{
		eve.ReasonGeneric:        sentenceGeneric,
		eve.ReasonValidation:     sentenceGeneric,
		eve.ReasonAuth:           sentenceAuth,
		eve.ReasonScope:          sentenceScope,
		eve.ReasonGrant:          sentenceGrant,
		eve.ReasonNPCCorp:        sentenceNPC,
		eve.ReasonCorpRole:       sentenceRole,
		eve.ReasonNoCorporation:  sentenceCorp,
		eve.ReasonMailCap:        sentenceMail,
		eve.ReasonConfirmUnknown: sentenceConfirm,
		eve.ReasonConfirmArgs:    sentenceConfirmArgs,
		eve.ReasonConfirmTool:    sentenceConfirmTool,
		eve.ReasonCapability:     sentenceCapability,
		eve.ReasonAllowanceSpent: sentenceAllowance,
		eve.ReasonBudgetSpent:    sentenceBudget,
		eve.ReasonESILimit:       sentenceESILimit,
		eve.ReasonESI:            sentenceESI,
		eve.ReasonUnresolved:     sentenceUnresolved,
		eve.ReasonAmbiguous:      sentenceAmbiguous,
		eve.ReasonWriteBlocked:   sentenceWrite,
		eve.ReasonCSPAUnpriced:   sentenceCSPAUnpriced,
		eve.ReasonCSPAExceeds:    sentenceCSPAExceeds,
		eve.ReasonNoFitting:      sentenceNoFitting,
		eve.ReasonPartialWrite:   sentencePartialWrite,
		eve.ReasonNoRoute:        sentenceNoRoute,
	}
}

// refusal is the answer to a tool call that failed: a kind and a sentence from the catalog,
// and the figures the caller needs to act on it.
func refusal(err error) map[string]any {
	failure, classified := errors.AsType[eve.ToolError](err)
	if !classified {
		return map[string]any{"kind": kindName(eve.KindError), "error": sentenceGeneric}
	}
	out := map[string]any{"kind": kindName(failure.Kind), "error": sentence(failure.Reason, err)}
	addWait(out, failure.Kind, err)
	if unresolved, ok := errors.AsType[eve.UnresolvedError](err); ok && len(unresolved.Names) > 0 {
		out["names"] = unresolved.Names
	}
	if ambiguous, ok := errors.AsType[eve.AmbiguousError](err); ok {
		out["matches"] = ambiguous.Matches
	}
	if invalid, ok := errors.AsType[eve.ValidationError](err); ok {
		out["field"] = invalid.Field
	}
	if missing, ok := errors.AsType[eve.FittingNotFoundError](err); ok {
		out["fitting_id"] = missing.FittingID
	}
	if partial, ok := errors.AsType[eve.PartialWriteError](err); ok {
		out["status"] = partial.Status
		out["standing"] = partial.Standing
		out["updated"] = partial.Updated
		out["added"] = partial.Added
	}
	if charge, ok := errors.AsType[eve.CSPAExceedsError](err); ok {
		out["priced_cspa_cost_isk"] = charge.Cost
		out["approved_cost"] = charge.Approved
		out["shortfall_isk"] = charge.Cost - float64(charge.Approved)
	}

	return out
}

func sentence(reason eve.Reason, err error) string {
	if invalid, ok := errors.AsType[eve.ValidationError](err); ok && reason == eve.ReasonValidation {
		return invalid.Field + " " + invalid.Invariant
	}
	if text, ok := reasonSentences()[reason]; ok {
		return text
	}

	return sentenceGeneric
}

func addWait(out map[string]any, kind eve.Kind, err error) {
	switch kind {
	case eve.KindUserRateLimited:
		if limited, ok := errors.AsType[eve.UserLimitedError](err); ok {
			out["retry_after_seconds"] = limited.RetrySec
			out["retry_at"] = limited.RetryAt.UTC().Format(time.RFC3339)
			out["hint"] = hintUserLimited
		}
	case eve.KindESIRateLimited:
		if limited, ok := errors.AsType[eve.ESILimitedError](err); ok {
			addESILimit(out, limited)
		}
	case eve.KindESI:
		if refused, ok := errors.AsType[eve.ESIRefusedError](err); ok {
			out["status"] = refused.Status
		}
	case eve.KindError, eve.KindAuth, eve.KindWriteBlocked:
	}
}

func addESILimit(out map[string]any, limited eve.ESILimitedError) {
	out["status"] = limited.Status
	out["retry_after_seconds"] = limited.RetrySec
	out["retry_at"] = limited.RetryAt.UTC().Format(time.RFC3339)
	out["hint"] = hintESILimited
	if limited.Remain != nil {
		out["error_limit_remain"] = *limited.Remain
	}
	if limited.ResetSec != nil {
		out["error_limit_reset_seconds"] = *limited.ResetSec
	}
}
