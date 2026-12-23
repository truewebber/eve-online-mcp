package tests

import (
	"strings"
	"testing"

	"github.com/truewebber/eve-online-mcp/internal/j"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const unsoldAtJita = "Shield Boost Amplifier I Blueprint"

// The recorded book for this blueprint has 39 sell orders in The Forge and none at Jita 4-4.
func TestMarketPriceUnsoldAtJitaLeadsToTheRegion(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	hub := marketPrice(t, e, map[string]any{"item": unsoldAtJita})
	if _, has := hub["best_sell_isk"]; has || j.Str(hub["priced_at"]) != "Jita IV-4" {
		t.Fatalf("a region price under the Jita label: %+v", hub)
	}
	note := j.Str(hub["note"])
	if !strings.Contains(note, "Jita IV-4") || !strings.Contains(note, "whole_region=true") {
		t.Fatalf("note %q", note)
	}
	region := marketPrice(t, e, map[string]any{"item": unsoldAtJita, "whole_region": true})
	if j.Float(region["best_sell_isk"]) != 3_500_000 || j.Str(region["priced_at"]) != "all of The Forge" {
		t.Fatalf("%+v", region)
	}
}

func marketPrice(t *testing.T, e *env, args map[string]any) map[string]any {
	t.Helper()
	res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: "eve_market_price", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}

	return parseTool(t, res)
}
