package mcp

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi"
	"github.com/truewebber/eve-online-mcp/internal/adapter/sso"
	"github.com/truewebber/eve-online-mcp/internal/domain/write"
	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"
	"github.com/truewebber/eve-online-mcp/internal/usecase/session"
)

var errInner = errors.New("dial tcp 10.0.0.1:5432: pgx-detail")

const (
	misspelledName = "Riftr"
	kindError      = "Error"
	kindESI        = "EsiError"
	kindUserLimit  = "UserRateLimited"
	kindESILimit   = "EsiRateLimited"
	kindAuth       = "AuthError"
)

func TestRefusalKeepsKindAndHidesInner(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		kind string
		has  string
	}{
		{session.ErrNoSession, kindAuth, sentenceAuth},
		{sso.ErrInvalidGrant, kindAuth, sentenceGrant},
		{write.ErrMailCap, "WriteBlocked", sentenceMail},
		{esi.UserLimitedError{RetrySec: 3, RetryAt: time.Unix(0, 0).UTC(), Reason: esi.ErrAllowanceSpent}, kindUserLimit, sentenceAllowance},
		{esi.UserLimitedError{RetrySec: 3, RetryAt: time.Unix(0, 0).UTC(), Reason: esi.ErrBudgetSpent}, kindUserLimit, sentenceBudget},
		{esi.RateLimitedError{Msg: "ccp-detail", Status: 420, RetrySec: 8, RetryAt: time.Unix(0, 0).UTC()}, kindESILimit, sentenceESILimit},
		{esi.Error{Msg: "Network error: " + errInner.Error(), Status: 502}, kindESI, sentenceESI},
		{eve.UnresolvedError{Names: []string{misspelledName}}, kindError, sentenceUnresolved},
		{eve.AmbiguousError{Matches: []string{misspelledName}}, kindError, sentenceAmbiguous},
		{eve.ValidationError{Field: "character_id", Invariant: "must be a positive integer"}, kindError, "character_id must be a positive integer"},
		{eve.ErrCSPAUnpriced, kindError, "CSPA charge could not be priced"},
		{eve.CSPAExceedsError{Cost: 10, Approved: 0}, kindError, "exceeds approved_cost"},
		{eve.FittingNotFoundError{FittingID: 9}, kindError, "No fitting with that id. Call eve_fitting_list."},
		{eve.PartialWriteError{Status: 502, Updated: 1}, kindESI, "Partially applied. Call eve_contacts_set again with the same arguments."},
		{eve.ErrNoRoute, kindError, "No gate route exists between those systems."},
		{errInner, kindError, sentenceGeneric},
	}
	for _, tc := range cases {
		got := refusedWith(t, tc.err)
		if got.body["kind"] != tc.kind {
			t.Fatalf("%v kind %v want %s", tc.err, got.body["kind"], tc.kind)
		}
		msg, ok := got.body["error"].(string)
		if !ok || !strings.Contains(msg, tc.has) {
			t.Fatalf("%v sentence %q", tc.err, msg)
		}
		if strings.Contains(got.raw, errInner.Error()) || strings.Contains(got.raw, "pgx-detail") || strings.Contains(got.raw, "ccp-detail") {
			t.Fatalf("inner leaked: %s", got.raw)
		}
	}
}

func TestEveryReasonHasItsOwnSentence(t *testing.T) {
	t.Parallel()
	seen := map[string]eve.Reason{}
	for reason := eve.ReasonGeneric; reason <= eve.ReasonNoRoute; reason++ {
		if reason == eve.ReasonValidation {
			continue
		}
		text, ok := reasonSentences()[reason]
		if !ok || text == "" {
			t.Fatalf("reason %d has no sentence", reason)
		}
		if other, dup := seen[text]; dup && text != sentenceCSPAUnpriced {
			t.Fatalf("reasons %d and %d share a sentence", other, reason)
		}
		seen[text] = reason
	}
	if !strings.Contains(reasonSentences()[eve.ReasonNPCCorp], "eve_corp_overview") {
		t.Fatalf("NPC corporation sentence %q", reasonSentences()[eve.ReasonNPCCorp])
	}
}

func TestRefusalCSPAExceedsExtras(t *testing.T) {
	t.Parallel()
	out := refusedWith(t, eve.CSPAExceedsError{Cost: 2950, Approved: 1000}).body
	if out["priced_cspa_cost_isk"] != float64(2950) || out["approved_cost"] != float64(1000) || out["shortfall_isk"] != float64(1950) {
		t.Fatalf("%+v", out)
	}
}

func TestRefusalUnresolvedNamesAreData(t *testing.T) {
	t.Parallel()
	out := refusedWith(t, eve.UnresolvedError{Names: []string{misspelledName}}).body
	names, ok := out["names"].([]any)
	if !ok || len(names) != 1 || names[0] != misspelledName {
		t.Fatalf("names %+v", out["names"])
	}
	msg, ok := out["error"].(string)
	if !ok || strings.Contains(msg, misspelledName) {
		t.Fatalf("name spliced into sentence: %q", msg)
	}
}

func TestRefusalAmbiguousMatchesAreData(t *testing.T) {
	t.Parallel()
	const described = `"Jita Trader" is a character (#11) and also a corporation (#22)`
	out := refusedWith(t, eve.AmbiguousError{Matches: []string{described}}).body
	matches, ok := out["matches"].([]any)
	if !ok || len(matches) != 1 || matches[0] != described {
		t.Fatalf("matches %+v", out["matches"])
	}
	if out["kind"] != kindError || out["error"] != sentenceAmbiguous {
		t.Fatalf("kind %v error %v", out["kind"], out["error"])
	}
}

func TestRefusalCarriesTheFiguresOfAWriteThatStoppedHalfway(t *testing.T) {
	t.Parallel()
	out := refusedWith(t, eve.PartialWriteError{Status: 502, Standing: 5, Updated: 1, Added: 2}).body
	for field, want := range map[string]float64{"status": 502, "standing": 5, "updated": 1, "added": 2} {
		if out[field] != want {
			t.Fatalf("%s %v want %v in %+v", field, out[field], want, out)
		}
	}
}

func TestRefusalNamesTheFittingThatIsNotThere(t *testing.T) {
	t.Parallel()
	if out := refusedWith(t, eve.FittingNotFoundError{FittingID: 9}).body; out["fitting_id"] != float64(9) {
		t.Fatalf("%+v", out)
	}
}

func TestRefusalEsiRateLimitedErrorLimitFields(t *testing.T) {
	t.Parallel()
	remain, reset := 12, 8
	out := refusedWith(t, esi.RateLimitedError{
		Status: 420, RetrySec: 8, RetryAt: time.Unix(0, 0).UTC(),
		Remain: &remain, ResetSec: &reset,
	}).body
	if out["kind"] != kindESILimit {
		t.Fatalf("kind %v", out["kind"])
	}
	if out["status"] != float64(420) || out["retry_after_seconds"] != float64(8) || out["retry_at"] != "1970-01-01T00:00:00Z" {
		t.Fatalf("%+v", out)
	}
	if out["error_limit_remain"] != float64(12) || out["error_limit_reset_seconds"] != float64(8) {
		t.Fatalf("error_limit extras %+v", out)
	}
}

func TestRefusalEsiErrorCarriesItsStatus(t *testing.T) {
	t.Parallel()
	out := refusedWith(t, esi.Error{Msg: "bad gateway", Status: 502}).body
	if out["kind"] != kindESI || out["status"] != float64(502) {
		t.Fatalf("%+v", out)
	}
}

func TestRefusalKindsExcludeCharacterNotFound(t *testing.T) {
	t.Parallel()
	for _, err := range []error{
		session.ErrNoSession, write.ErrMailCap, esi.ErrAllowanceSpent,
		esi.RateLimitedError{}, esi.Error{Status: 500}, eve.UnresolvedError{},
	} {
		if kind := refusedWith(t, err).body["kind"]; kind == "CharacterNotFound" {
			t.Fatalf("%v mapped to CharacterNotFound", err)
		}
	}
}

func TestRefusalUserRateLimitedExtras(t *testing.T) {
	t.Parallel()
	retryAt := time.Date(2026, 9, 1, 1, 0, 0, 0, time.UTC)
	got := refusedWith(t, esi.UserLimitedError{
		Msg: "inner spent", RetrySec: 12, RetryAt: retryAt, Reason: esi.ErrBudgetSpent,
	})
	out := got.body
	if out["kind"] != kindUserLimit || out["retry_after_seconds"] != float64(12) || out["retry_at"] != "2026-09-01T01:00:00Z" {
		t.Fatalf("%+v", out)
	}
	if _, ok := out["error_limit_remain"]; ok {
		t.Fatal("UserRateLimited must not carry CCP error-limit fields")
	}
	if strings.Contains(got.raw, "inner spent") {
		t.Fatalf("inner leaked: %s", got.raw)
	}
}

func TestCallWithoutASessionIsAnAuthError(t *testing.T) {
	t.Parallel()
	res, _, err := call(testTools(t).ServerStatus)(t.Context(), nil, eve.NoArgs{})
	if err != nil {
		t.Fatal(err)
	}
	out := asMap(t, json.RawMessage(toolText(res)))
	if out["kind"] != kindAuth || out["error"] != sentenceAuth {
		t.Fatalf("%+v", out)
	}
}
