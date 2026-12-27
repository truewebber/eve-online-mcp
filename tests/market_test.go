package tests

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/truewebber/eve-online-mcp/internal/j"
)

const (
	unsoldAtJita = "Shield Boost Amplifier I Blueprint"
	argItem      = "item"
	toolMarket   = "eve_market_price"
)

// The recorded book for this blueprint has 39 sell orders in The Forge and none at Jita 4-4.
func TestMarketPriceUnsoldAtJitaLeadsToTheRegion(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	hub := marketPrice(t, e, map[string]any{argItem: unsoldAtJita})
	if _, has := hub["best_sell_isk"]; has || j.Str(hub[keyPricedAt]) != jita44Full {
		t.Fatalf("a region price under the Jita label: %+v", hub)
	}
	note := j.Str(hub["note"])
	if !strings.Contains(note, "No sell orders at "+jita44Full+" and no buy orders reach it") || !strings.Contains(note, "whole_region=true") {
		t.Fatalf("note %q", note)
	}
	region := marketPrice(t, e, map[string]any{argItem: unsoldAtJita, "whole_region": true})
	if j.Float(region["best_sell_isk"]) != 3_500_000 || j.Str(region["priced_at"]) != "all of The Forge" {
		t.Fatalf("%+v", region)
	}
}

// The PLEX book and history are recorded from region 19000001.
func TestMarketPricePLEXIsOneMarketWhateverRegionIsAsked(t *testing.T) {
	t.Parallel()
	e := openEnv(t)
	got := marketPrice(t, e, map[string]any{argItem: "PLEX", argRegion: "Domain", "history_days": 30})
	if j.Float(got["best_sell_isk"]) != 5_501_000 || j.Float(got["best_buy_isk"]) != 5_237_000 {
		t.Fatalf("%+v", got)
	}
	if j.Str(got["priced_at"]) != "the global PLEX market" {
		t.Fatalf("priced_at %v", got["priced_at"])
	}
	note := j.Str(got["note"])
	if !strings.Contains(note, "one market for all regions") || !strings.Contains(note, "ignored for PLEX") {
		t.Fatalf("note %q", note)
	}
	history := j.Map(got["history"])
	if j.Int(history["days"]) != 30 || j.Str(history["average_price"]) != "5.05m" {
		t.Fatalf("history %+v", got["history"])
	}
}

func marketPrice(t *testing.T, e *env, args map[string]any) map[string]any {
	t.Helper()
	res, err := e.client.CallTool(t.Context(), &mcp.CallToolParams{Name: toolMarket, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}

	return parseTool(t, res)
}
