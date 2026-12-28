package eve

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/truewebber/gopkg/log"

	"github.com/truewebber/eve-online-mcp/internal/domain/confirm"
	"github.com/truewebber/eve-online-mcp/internal/domain/mutation"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
)

const msgConfirmUnknown = "That confirm_token is unknown or has expired. Call the tool again without a token to get a fresh preview."

var (
	ErrMailCap           = errors.New("eve: mail cap")
	errMailHoldAbandoned = errors.New("eve: abandoned mail-cap hold")
	errConfirmUnknown    = errors.New("eve: confirm unknown")
	errConfirmArgs       = errors.New("eve: confirm args changed")
	errConfirmTool       = errors.New("eve: confirm tool mismatch")
	errUnknownCapability = errors.New("eve: unknown capability")
	errMissingWriteScope = errors.New("eve: missing write scope")
)

type blockedError struct {
	msg string
	why error
}

func (e blockedError) Error() string { return e.msg }

func (e blockedError) Unwrap() error { return e.why }

type writeDecision struct {
	Required map[string]any
}

type writeRecord struct {
	Tool       string
	Capability string
	Args       map[string]any
	Outcome    string
	ESIStatus  int
	Error      string
}

// writeGuard stands before every write of one session: the confirm cycle, the mail cap and the audit row.
type writeGuard struct {
	confirms    confirm.Repository
	mutations   mutation.Repository
	characterID int64
	sessionID   int64
	logger      log.Logger
	mailHold    *mutation.Hold
}

type writeAuthz struct {
	Tool, Capability string
	Args, Preview    map[string]any
	Token            string
	Scopes           []string
}

func (g *writeGuard) Authorize(ctx context.Context, in writeAuthz) (writeDecision, error) {
	if relErr := g.releaseMailHold(errMailHoldAbandoned); relErr != nil {
		g.logger.Error("eve: mail-cap hold", "err", relErr)
	}
	err := g.checkCapability(in.Capability)
	if err != nil {
		return writeDecision{}, err
	}
	err = g.checkScope(in.Capability, in.Scopes)
	if err != nil {
		return writeDecision{}, err
	}
	if err := g.gateMailCap(ctx, in); err != nil {
		return writeDecision{}, err
	}
	digest, err := digestArgs(in.Args)
	if err != nil {
		if relErr := g.releaseMailHold(err); relErr != nil {
			g.logger.Error("eve: mail-cap hold", "err", relErr)
		}

		return writeDecision{}, err
	}
	if in.Token != "" {
		return g.confirmWrite(ctx, in, digest)
	}

	return g.previewWrite(ctx, in, digest)
}

func (g *writeGuard) Record(ctx context.Context, rec writeRecord) error {
	appendRow := func(ctx context.Context) error {
		return g.appendRecord(ctx, rec)
	}
	var err error
	if g.mailHold != nil {
		err = g.mailHold.Do(appendRow)
	} else {
		err = appendRow(ctx)
	}
	if relErr := g.releaseMailHold(err); err == nil {
		err = relErr
	}

	return err
}

func (g *writeGuard) Status(ctx context.Context) map[string]any {
	ref := map[string]string{}
	for name, capability := range write.Capabilities() {
		ref[name] = capability.Summary
	}
	mails, pending := 0, 0
	if n, err := g.mutations.CountMailCap(ctx, g.characterID); err == nil {
		mails = n
	}
	if n, err := g.confirms.Count(ctx, g.sessionID); err == nil {
		pending = n
	}
	remaining := max(write.MailCap-mails, 0)

	return map[string]any{
		"capabilities":              write.CapabilityNames(),
		"capability_reference":      ref,
		"mails_last_hour":           mails,
		"mails_remaining_this_hour": remaining,
		"mail_cap_per_hour":         write.MailCap,
		"pending_confirmations":     pending,
		"confirm_ttl_seconds":       int(confirm.TTL / time.Second),
		"confirm":                   "Each mutating tool returns a preview and confirm_token on the first call; a second call with identical arguments plus the token executes it. Mail is capped at 5 per rolling hour.",
	}
}

func (g *writeGuard) checkCapability(capability string) error {
	if _, ok := write.Capabilities()[capability]; !ok {
		return blockedError{why: errUnknownCapability, msg: fmt.Sprintf("Unknown write capability %q.", capability)}
	}

	return nil
}

func (g *writeGuard) checkScope(capability string, granted []string) error {
	need := write.Capabilities()[capability]
	have := map[string]struct{}{}
	for _, s := range granted {
		have[s] = struct{}{}
	}
	var missing []string
	for _, s := range need.Scopes {
		if _, ok := have[s]; !ok {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		return blockedError{why: errMissingWriteScope, msg: fmt.Sprintf("This character was not authorized with %s. Re-authenticate the MCP server (Authentication required) and approve the full scope set.", strings.Join(missing, ", "))}
	}

	return nil
}

func (g *writeGuard) gateMailCap(ctx context.Context, in writeAuthz) error {
	if in.Capability != write.CapMailSend {
		return nil
	}
	if in.Token != "" {
		return g.holdMailCap(ctx)
	}

	return g.checkMailCap(ctx)
}

func (g *writeGuard) confirmWrite(ctx context.Context, in writeAuthz, digest string) (writeDecision, error) {
	err := g.consumeConfirm(ctx, in.Tool, digest, in.Token)
	if err != nil {
		if relErr := g.releaseMailHold(err); relErr != nil {
			g.logger.Error("eve: mail-cap hold", "err", relErr)
		}

		return writeDecision{}, err
	}

	return writeDecision{}, nil
}

func (g *writeGuard) previewWrite(ctx context.Context, in writeAuthz, digest string) (writeDecision, error) {
	token, err := randomToken()
	if err != nil {
		return writeDecision{}, err
	}
	err = g.confirms.Put(ctx, confirm.Confirm{
		Value: token, SessionID: g.sessionID, Tool: in.Tool,
		ArgsDigest: digest, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return writeDecision{}, wrap("Authorize", err)
	}
	ttlSec := int(confirm.TTL / time.Second)

	return writeDecision{Required: map[string]any{
		"status": "confirmation_required", "tool": in.Tool, "capability": in.Capability,
		"will_do": in.Preview, "confirm_token": token,
		"expires_in_seconds": ttlSec,
		"next_step": fmt.Sprintf(
			"Show 'will_do' to the user and get their explicit go-ahead, then call %s again with identical arguments plus confirm_token='%s'.",
			in.Tool, token,
		),
	}}, nil
}

func (g *writeGuard) appendRecord(ctx context.Context, rec writeRecord) error {
	digest, err := digestArgs(rec.Args)
	if err != nil {
		return err
	}
	outcome := rec.Outcome
	if outcome == "" {
		outcome = mutation.OutcomeOK
	}

	return wrap("Record", g.mutations.Append(ctx, mutation.Mutation{
		CharacterID: g.characterID,
		SessionID:   g.sessionID,
		Tool:        rec.Tool,
		Capability:  rec.Capability,
		ArgsDigest:  digest,
		Summary:     truncate(summarize(rec.Tool, rec.Args), auditFieldMax),
		Outcome:     outcome,
		ESIStatus:   rec.ESIStatus,
		Error:       truncate(rec.Error, auditFieldMax),
	}))
}

func (g *writeGuard) checkMailCap(ctx context.Context) error {
	n, err := g.mutations.CountMailCap(ctx, g.characterID)
	if err != nil {
		return wrap("checkMailCap", err)
	}
	if n >= write.MailCap {
		return mailCapBlocked()
	}

	return nil
}

func (g *writeGuard) holdMailCap(ctx context.Context) error {
	hold, err := g.mutations.HoldMailCap(ctx, g.characterID)
	if err != nil {
		return wrap("holdMailCap", err)
	}
	if hold.Count >= write.MailCap {
		if relErr := hold.Release(ErrMailCap); relErr != nil {
			g.logger.Error("eve: mail-cap hold", "err", relErr)
		}

		return mailCapBlocked()
	}
	g.mailHold = hold

	return nil
}

func (g *writeGuard) releaseMailHold(err error) error {
	if g.mailHold == nil {
		return nil
	}
	relErr := g.mailHold.Release(err)
	g.mailHold = nil

	return wrap("releaseMailHold", relErr)
}

func mailCapBlocked() blockedError {
	return blockedError{why: ErrMailCap, msg: fmt.Sprintf("Mail budget exhausted: %d mails in the last hour. Wait until an earlier send drops out of the rolling hour, then try again.", write.MailCap)}
}

func (g *writeGuard) consumeConfirm(ctx context.Context, tool, digest, confirmToken string) error {
	pending, err := g.confirms.Get(ctx, confirmToken)
	if errors.Is(err, confirm.ErrNotFound) || pending == nil {
		return blockedError{why: errConfirmUnknown, msg: msgConfirmUnknown}
	}
	if err != nil {
		return wrap("consumeConfirm", err)
	}
	if pending.SessionID != g.sessionID {
		return blockedError{why: errConfirmUnknown, msg: msgConfirmUnknown}
	}
	if time.Since(pending.CreatedAt) > confirm.TTL {
		if err := g.confirms.Delete(ctx, confirmToken); err != nil {
			return wrap("consumeConfirm", err)
		}

		return blockedError{why: errConfirmUnknown, msg: msgConfirmUnknown}
	}
	if pending.Tool != tool {
		return blockedError{why: errConfirmTool, msg: fmt.Sprintf("confirm_token was issued for %q, not %q.", pending.Tool, tool)}
	}
	if pending.ArgsDigest != digest {
		if err := g.confirms.Delete(ctx, confirmToken); err != nil {
			return wrap("consumeConfirm", err)
		}

		return blockedError{why: errConfirmArgs, msg: "The arguments changed since the preview was generated, so the token was discarded. Request a new preview and confirm that one."}
	}
	if err := g.confirms.Delete(ctx, confirmToken); err != nil {
		return wrap("consumeConfirm", err)
	}

	return nil
}

func digestArgs(payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", wrap("digestArgs", err)
	}
	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:])[:16], nil
}

func randomToken() (string, error) {
	var b [9]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", wrap("randomToken", err)
	}

	return strings.TrimRight(hex.EncodeToString(b[:]), "="), nil
}
