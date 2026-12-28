package tests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/adapter/esi/http/esitest"
)

const (
	toolAuthStatus  = "eve_auth_status"
	liveValidTilSQL = `SELECT valid_til FROM sessions WHERE character_id = $1 AND revoked_at IS NULL`
)

func TestConnectionStatusSaysWhenTheSessionExpires(t *testing.T) {
	t.Parallel()
	e := openAtCCP(t, "")
	conn := e.signIn(t, fixturePilot(ownerHash))
	res, err := conn.CallTool(t.Context(), &mcp.CallToolParams{Name: toolAuthStatus})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("status answered %s", toolText(res))
	}
	var status struct {
		SessionExpiresAt time.Time `json:"session_expires_at"`
	}
	if err := json.Unmarshal([]byte(toolText(res)), &status); err != nil {
		t.Fatalf("status %s: %v", toolText(res), err)
	}
	var validTil time.Time
	if err := e.db.Pool().QueryRow(t.Context(), liveValidTilSQL, esitest.FixtureCharacterID).Scan(&validTil); err != nil {
		t.Fatal(err)
	}
	if !status.SessionExpiresAt.Equal(validTil.Truncate(time.Second)) {
		t.Fatalf("session_expires_at %s, the session is valid until %s", status.SessionExpiresAt, validTil)
	}
}
