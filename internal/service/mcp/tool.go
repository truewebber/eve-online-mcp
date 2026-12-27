package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/truewebber/eve-online-mcp/internal/usecase/eve"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addTool[In any](s *mcp.Server, t *mcp.Tool, h mcp.ToolHandlerFor[In, any]) {
	schema, err := jsonschema.For[In](nil)
	if err == nil {
		patchBounds(schema)
		t.InputSchema = schema
	}
	mcp.AddTool(s, t, h)
}

// effect is what a call to a tool that changes something can do; docs/TOOLS.md, Conventions, has the rules.
type effect struct {
	Destructive bool
	OpenWorld   bool
}

// reading announces a tool that changes nothing in game or in the connection.
func reading(t *mcp.Tool) *mcp.Tool {
	t.Annotations = &mcp.ToolAnnotations{
		Title: t.Title, ReadOnlyHint: true,
		DestructiveHint: new(false), OpenWorldHint: new(false),
	}

	return t
}

// changing announces a tool whose call can change something.
func changing(t *mcp.Tool, e effect) *mcp.Tool {
	t.Annotations = &mcp.ToolAnnotations{
		Title: t.Title, ReadOnlyHint: false,
		DestructiveHint: new(e.Destructive), OpenWorldHint: new(e.OpenWorld),
	}

	return t
}

func call[In any](tool func(context.Context, In) (any, error)) mcp.ToolHandlerFor[In, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := tool(ctx, in)
		if err != nil {
			return answer(refusal(err))
		}

		return answer(out)
	}
}

func answer(v any) (*mcp.CallToolResult, any, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("mcp: answer: %w", err)
	}

	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
}

func patchBounds(schema *jsonschema.Schema) {
	if schema == nil {
		return
	}
	for name, prop := range schema.Properties {
		if prop == nil {
			continue
		}
		switch name {
		case "limit":
			prop.Minimum, prop.Maximum = new(1.0), new(eve.ArgLimitMax)
		case "items":
			prop.Minimum, prop.Maximum = new(1.0), new(eve.ArgItemsMax)
		case "division":
			prop.Minimum, prop.Maximum = new(1.0), new(eve.ArgDivisionMax)
		case "price_band_pct":
			prop.Minimum, prop.Maximum = new(0.0), new(float64(eve.MaxPriceBandPct))
		case "history_days":
			prop.Minimum, prop.Maximum = new(0.0), new(eve.ArgHistoryDaysMax)
		case "approved_cost", "min_value":
			prop.Minimum = new(0.0)
		case "standing":
			prop.Minimum, prop.Maximum = new(eve.ArgStandingMin), new(eve.ArgStandingMax)
		case "from_event", "event_id", "mail_id", "fitting_id", "page", "last_mail_id", "quantity":
			prop.Minimum = new(1.0)
		case "offset":
			prop.Minimum = new(0.0)
		}
	}
}
