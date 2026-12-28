package write_test

import (
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/domain/write"
)

func TestRequestedScopesIncludesCorpAndWrites(t *testing.T) {
	t.Parallel()
	scopes := write.RequestedScopes()
	want := map[string]struct{}{}
	for _, s := range write.ReadScopes() {
		want[s] = struct{}{}
	}
	for _, s := range write.CorpReadScopes() {
		want[s] = struct{}{}
	}
	for _, capability := range write.Capabilities() {
		for _, s := range capability.Scopes {
			want[s] = struct{}{}
		}
	}
	if len(scopes) != len(want) {
		t.Fatalf("got %d scopes, want %d", len(scopes), len(want))
	}
	for _, s := range scopes {
		if _, ok := want[s]; !ok {
			t.Fatalf("unexpected scope %s", s)
		}
	}
}

func TestMissingScopesSortedDifference(t *testing.T) {
	t.Parallel()
	if got := write.MissingScopes(write.RequestedScopes()); len(got) != 0 {
		t.Fatalf("full grant %v", got)
	}
	got := write.MissingScopes(nil)
	if len(got) != len(write.RequestedScopes()) {
		t.Fatalf("empty grant %d want %d", len(got), len(write.RequestedScopes()))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Fatalf("unsorted %v", got)
		}
	}
	short := append([]string{}, write.RequestedScopes()...)
	drop := short[len(short)-1]
	short = short[:len(short)-1]
	got = write.MissingScopes(short)
	if len(got) != 1 || got[0] != drop {
		t.Fatalf("one missing %v want %s", got, drop)
	}
}
