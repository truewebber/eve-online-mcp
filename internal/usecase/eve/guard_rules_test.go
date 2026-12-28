package eve

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/domain/confirm"
	"github.com/truewebber/eve-online-mcp/internal/domain/mutation"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/mocks"
)

const (
	testDestination = "Jita"
	argDestination  = "destination"
)

func asks(tool, capability string, args, preview map[string]any, token string, scopes []string) writeAuthz {
	return writeAuthz{Tool: tool, Capability: capability, Args: args, Preview: preview, Token: token, Scopes: scopes}
}

type confirmBox struct {
	tokens map[string]confirm.Confirm
	rows   []mutation.Mutation
}

type guardWithBox struct {
	guard *writeGuard
	box   *confirmBox
}

func testGuard(t *testing.T) guardWithBox {
	t.Helper()
	ctrl := gomock.NewController(t)
	box := &confirmBox{tokens: map[string]confirm.Confirm{}}
	confirms := mocks.NewMockConfirmRepository(ctrl)
	confirms.EXPECT().Put(gomock.Any(), gomock.Any()).DoAndReturn(box.put).AnyTimes()
	confirms.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(box.get).AnyTimes()
	confirms.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(box.drop).AnyTimes()
	confirms.EXPECT().Count(gomock.Any(), gomock.Any()).DoAndReturn(box.countConfirm).AnyTimes()
	mutations := mocks.NewMockMutationRepository(ctrl)
	mutations.EXPECT().CountMailCap(gomock.Any(), gomock.Any()).DoAndReturn(box.countMail).AnyTimes()
	mutations.EXPECT().Append(gomock.Any(), gomock.Any()).DoAndReturn(box.append).AnyTimes()
	mutations.EXPECT().HoldMailCap(gomock.Any(), gomock.Any()).DoAndReturn(box.hold).AnyTimes()
	guard := &writeGuard{
		confirms: confirms, mutations: mutations, characterID: 1, sessionID: 1, logger: mocks.QuietLogger(ctrl),
	}

	return guardWithBox{guard: guard, box: box}
}

func (b *confirmBox) put(_ context.Context, c confirm.Confirm) error {
	b.tokens[c.Value] = c

	return nil
}

func (b *confirmBox) get(_ context.Context, token string) (*confirm.Confirm, error) {
	c, ok := b.tokens[token]
	if !ok {
		return nil, confirm.ErrNotFound
	}
	cp := c

	return &cp, nil
}

func (b *confirmBox) drop(_ context.Context, token string) error {
	delete(b.tokens, token)

	return nil
}

func (b *confirmBox) countConfirm(_ context.Context, sessionID int64) (int, error) {
	n := 0
	for _, c := range b.tokens {
		if c.SessionID == sessionID {
			n++
		}
	}

	return n, nil
}

func (b *confirmBox) countMail(_ context.Context, characterID int64) (int, error) {
	n := 0
	for _, row := range b.rows {
		if row.CharacterID == characterID && row.Tool == write.ToolMailSend && row.Outcome == mutation.OutcomeOK {
			n++
		}
	}

	return n, nil
}

func (b *confirmBox) append(_ context.Context, m mutation.Mutation) error {
	b.rows = append(b.rows, m)

	return nil
}

func (b *confirmBox) hold(ctx context.Context, characterID int64) (*mutation.Hold, error) {
	n, err := b.countMail(ctx, characterID)
	if err != nil {
		return nil, err
	}

	hold, err := mutation.NewHold(n, func(fn func(context.Context) error) error {
		return fn(ctx)
	}, func(error) error { return nil })
	if err != nil {
		return nil, fmt.Errorf("hold: %w", err)
	}

	return hold, nil
}

func recordMail(t *testing.T, g *writeGuard, args map[string]any) {
	t.Helper()
	if err := g.Record(context.Background(), writeRecord{
		Tool: write.ToolMailSend, Capability: write.CapMailSend, Args: args, Outcome: mutation.OutcomeOK,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorizePreviewAndConfirm(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g := guarded.guard
	args := map[string]any{argDestination: testDestination}
	preview := map[string]any{"will_set": testDestination}
	scopes := write.Capabilities()["waypoint"].Scopes

	out, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, preview, "", scopes))
	if err != nil {
		t.Fatal(err)
	}
	if out.Required["status"] != "confirmation_required" || out.Required["will_do"] == nil || out.Required["confirm_token"] == "" {
		t.Fatalf("preview %+v", out)
	}
	token, ok := out.Required["confirm_token"].(string)
	if !ok || token == "" {
		t.Fatalf("preview %+v", out)
	}

	done, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, preview, token, scopes))
	if err != nil || done.Required != nil {
		t.Fatalf("confirm %v %v", done, err)
	}
	_, err = g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, preview, token, scopes))
	if !errors.As(err, new(blockedError)) {
		t.Fatalf("replay want BlockedError, got %v", err)
	}
}

func TestConfirmToolMismatchKeepsToken(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g := guarded.guard
	args := map[string]any{argDestination: testDestination}
	scopes := append([]string{}, write.Capabilities()["waypoint"].Scopes...)
	scopes = append(scopes, write.Capabilities()[write.CapMailSend].Scopes...)
	out, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, nil, "", write.Capabilities()["waypoint"].Scopes))
	if err != nil {
		t.Fatal(err)
	}
	token, ok := out.Required["confirm_token"].(string)
	if !ok || token == "" {
		t.Fatalf("preview %+v", out)
	}
	_, err = g.Authorize(ctx, asks("eve_mail_send", write.CapMailSend, args, nil, token, scopes))
	var blocked blockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.msg, "eve_ui_set_waypoint") {
		t.Fatalf("mismatch %v", err)
	}
	done, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, nil, token, write.Capabilities()["waypoint"].Scopes))
	if err != nil || done.Required != nil {
		t.Fatalf("token should still work: %v %v", done, err)
	}
}

func TestConfirmDigestMismatchDiscards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g := guarded.guard
	scopes := write.Capabilities()["waypoint"].Scopes
	out, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", map[string]any{"d": testDestination}, nil, "", scopes))
	if err != nil {
		t.Fatal(err)
	}
	token, ok := out.Required["confirm_token"].(string)
	if !ok || token == "" {
		t.Fatalf("preview %+v", out)
	}
	_, err = g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", map[string]any{"d": "Amarr"}, nil, token, scopes))
	var blocked blockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.msg, "arguments changed") {
		t.Fatalf("digest %v", err)
	}
	_, err = g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", map[string]any{"d": testDestination}, nil, token, scopes))
	if !errors.As(err, &blocked) {
		t.Fatalf("discarded token still worked: %v", err)
	}
}

func TestConfirmExpiry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g, box := guarded.guard, guarded.box
	args := map[string]any{"d": testDestination}
	out, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, nil, "", write.Capabilities()["waypoint"].Scopes))
	if err != nil {
		t.Fatal(err)
	}
	token, ok := out.Required["confirm_token"].(string)
	if !ok || token == "" {
		t.Fatalf("preview %+v", out)
	}
	stored := box.tokens[token]
	stored.CreatedAt = time.Now().Add(-10 * time.Minute)
	box.tokens[token] = stored
	_, err = g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", args, nil, token, write.Capabilities()["waypoint"].Scopes))
	var blocked blockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.msg, "expired") {
		t.Fatalf("expiry %v", err)
	}
}

func TestSixthMailIsBlocked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g := guarded.guard
	scopes := write.Capabilities()[write.CapMailSend].Scopes
	for range 5 {
		recordMail(t, g, nil)
	}
	_, err := g.Authorize(ctx, asks("eve_mail_send", write.CapMailSend, nil, nil, "", scopes))
	var blocked blockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.msg, "Mail budget exhausted") {
		t.Fatalf("sixth mail %v", err)
	}
	if !strings.Contains(blocked.msg, "rolling hour") {
		t.Fatalf("want actionable message, got %q", blocked.msg)
	}
}

func TestPreviewDoesNotRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g, box := guarded.guard, guarded.box
	scopes := write.Capabilities()["waypoint"].Scopes
	_, err := g.Authorize(ctx, asks("eve_ui_set_waypoint", "waypoint", map[string]any{"d": testDestination}, nil, "", scopes))
	if err != nil {
		t.Fatal(err)
	}
	if len(box.rows) != 0 {
		t.Fatalf("preview recorded %+v", box.rows)
	}
}

func TestRecordFailedESI(t *testing.T) {
	t.Parallel()
	guarded := testGuard(t)
	g, box := guarded.guard, guarded.box
	if err := g.Record(context.Background(), writeRecord{
		Tool: write.ToolMailSend, Capability: write.CapMailSend,
		Args:    map[string]any{fSubject: "Fleet tonight", fBody: "secret body", "recipients": []any{1, 2}},
		Outcome: mutation.OutcomeError, ESIStatus: 520, Error: "ESI 520 on /mail",
	}); err != nil {
		t.Fatal(err)
	}
	if len(box.rows) != 1 {
		t.Fatalf("rows %d", len(box.rows))
	}
	row := box.rows[0]
	if row.Outcome != mutation.OutcomeError || row.ESIStatus != 520 {
		t.Fatalf("row %+v", row)
	}
	if strings.Contains(row.Summary, "secret body") || strings.Contains(row.Error, "secret body") {
		t.Fatalf("body leaked %+v", row)
	}
	n, err := box.countMail(context.Background(), 1)
	if err != nil || n != 0 {
		t.Fatalf("error counted toward cap %d %v", n, err)
	}
}

func TestRecordOmitsMailBody(t *testing.T) {
	t.Parallel()
	guarded := testGuard(t)
	g, box := guarded.guard, guarded.box
	recordMail(t, g, map[string]any{
		fSubject: "Fleet tonight", fBody: "do not store this body",
		"recipients": []any{map[string]any{"id": 1}, map[string]any{"id": 2}},
	})
	if len(box.rows) != 1 {
		t.Fatalf("rows %d", len(box.rows))
	}
	row := box.rows[0]
	if !strings.Contains(row.Summary, "mail to 2 recipients") || !strings.Contains(row.Summary, "Fleet tonight") {
		t.Fatalf("summary %q", row.Summary)
	}
	if strings.Contains(row.Summary, "do not store this body") {
		t.Fatalf("body in summary %q", row.Summary)
	}
}

func TestCheckCapabilityUnknownOnly(t *testing.T) {
	t.Parallel()
	guarded := testGuard(t)
	g := guarded.guard
	if err := g.checkCapability("waypoint"); err != nil {
		t.Fatalf("known capability: %v", err)
	}
	err := g.checkCapability("teleport")
	var blocked blockedError
	if !errors.As(err, &blocked) || !strings.Contains(blocked.msg, "Unknown") {
		t.Fatalf("unknown %v", err)
	}
}

func TestStatusHasNoAuditOrBudget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guarded := testGuard(t)
	g := guarded.guard
	st := g.Status(ctx)
	for _, key := range []string{"write_mode", "disabled_capabilities", "write_budget_per_hour", "writes_last_hour"} {
		if _, ok := st[key]; ok {
			t.Fatalf("status still has %s: %+v", key, st)
		}
	}
	if st["mail_cap_per_hour"] != write.MailCap {
		t.Fatalf("mail cap %+v", st["mail_cap_per_hour"])
	}
	caps, ok := st["capabilities"].([]string)
	if !ok {
		t.Fatalf("capabilities %+v", st["capabilities"])
	}
	if len(caps) != len(write.Capabilities()) {
		t.Fatalf("capabilities %v", caps)
	}
}

func previewed(t *testing.T, g *writeGuard, args map[string]any) string {
	t.Helper()
	out, err := g.Authorize(t.Context(), asks(write.ToolUISetWaypoint, write.CapWaypoint, args, nil, "", write.Capabilities()[write.CapWaypoint].Scopes))
	if err != nil {
		t.Fatal(err)
	}
	token, ok := out.Required["confirm_token"].(string)
	if !ok || token == "" {
		t.Fatalf("preview %+v", out)
	}

	return token
}

type guardRefusal struct {
	name    string
	refused func(*testing.T, *writeGuard) error
	kind    Kind
	reason  Reason
}

func waypointScopes() []string { return write.Capabilities()[write.CapWaypoint].Scopes }

func waypointArgs() map[string]any { return map[string]any{argDestination: testDestination} }

// ruleRefusals are the writes the guard refuses before it looks at a token.
func ruleRefusals() []guardRefusal {
	return []guardRefusal{
		{name: "the grant lacks the write scope", kind: KindAuth, reason: ReasonScope, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			_, err := g.Authorize(t.Context(), asks(write.ToolUISetWaypoint, write.CapWaypoint, waypointArgs(), nil, "", nil))

			return err
		}},
		{name: "a capability nobody declared", kind: KindWriteBlocked, reason: ReasonCapability, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			_, err := g.Authorize(t.Context(), asks(write.ToolUISetWaypoint, "teleport", waypointArgs(), nil, "", waypointScopes()))

			return err
		}},
		{name: "the sixth mail of the hour", kind: KindWriteBlocked, reason: ReasonMailCap, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			for range write.MailCap {
				recordMail(t, g, nil)
			}
			_, err := g.Authorize(t.Context(), asks(write.ToolMailSend, write.CapMailSend, nil, nil, "", write.Capabilities()[write.CapMailSend].Scopes))

			return err
		}},
	}
}

// tokenRefusals are the confirm tokens the guard does not take.
func tokenRefusals() []guardRefusal {
	return []guardRefusal{
		{name: "a token nobody issued", kind: KindWriteBlocked, reason: ReasonConfirmUnknown, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			_, err := g.Authorize(t.Context(), asks(write.ToolUISetWaypoint, write.CapWaypoint, waypointArgs(), nil, "made-up", waypointScopes()))

			return err
		}},
		{name: "a token another session was given", kind: KindWriteBlocked, reason: ReasonConfirmUnknown, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			token := previewed(t, g, waypointArgs())
			other := &writeGuard{confirms: g.confirms, mutations: g.mutations, characterID: g.characterID, sessionID: g.sessionID + 1, logger: g.logger}
			_, err := other.Authorize(t.Context(), asks(write.ToolUISetWaypoint, write.CapWaypoint, waypointArgs(), nil, token, waypointScopes()))

			return err
		}},
		{name: "a token issued for another tool", kind: KindWriteBlocked, reason: ReasonConfirmTool, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			_, err := g.Authorize(t.Context(), asks(write.ToolUIOpenWindow, write.CapWaypoint, waypointArgs(), nil, previewed(t, g, waypointArgs()), waypointScopes()))

			return err
		}},
		{name: "arguments changed after the preview", kind: KindWriteBlocked, reason: ReasonConfirmArgs, refused: func(t *testing.T, g *writeGuard) error {
			t.Helper()
			_, err := g.Authorize(t.Context(), asks(write.ToolUISetWaypoint, write.CapWaypoint, map[string]any{argDestination: "Amarr"}, nil, previewed(t, g, waypointArgs()), waypointScopes()))

			return err
		}},
	}
}

func TestEveryRefusalOfTheGuardHasItsKindAndReason(t *testing.T) {
	t.Parallel()
	for _, tc := range slices.Concat(ruleRefusals(), tokenRefusals()) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.refused(t, testGuard(t).guard)
			if !errors.As(err, new(blockedError)) {
				t.Fatalf("not a refusal: %v", err)
			}
			checkRefused(t, failed(err), tc.kind, tc.reason)
		})
	}
}
