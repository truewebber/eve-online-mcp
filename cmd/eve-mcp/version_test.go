package main

import (
	"strings"
	"testing"
)

func TestBuildVersionIsNeverEmpty(t *testing.T) {
	t.Parallel()
	got := buildVersion()
	if got == "" || strings.ContainsAny(got, " ()") {
		t.Fatalf("version %q", got)
	}
}
