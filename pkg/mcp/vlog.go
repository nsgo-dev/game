//go:build !release

package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/nsgo/automation"
)

var schemaVLogRead = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "entity": {"type": "string", "description": "Optional stable entity id. Empty matches every entity."},
    "category": {"type": "string", "description": "Optional category filter for entries."},
    "from": {"type": "integer", "minimum": 0, "description": "Inclusive first fixed step. Defaults to 0."},
    "to": {"type": "integer", "minimum": 0, "description": "Inclusive last fixed step. Zero means no upper bound."}
  }
}`)

func (b *Bridge) vlogTools() []automation.Tool {
	return []automation.Tool{{
		Name:        ToolVLogRead,
		Description: "Read the bounded gameplay visual log for an entity and fixed-step range, including category snapshots, messages and debug shapes for timeline scrubbing.",
		InputSchema: schemaVLogRead,
		Handler:     b.handleVLogRead,
	}}
}

type vlogReadArgs struct {
	Entity   string `json:"entity"`
	Category string `json:"category"`
	From     uint64 `json:"from"`
	To       uint64 `json:"to"`
}

func (b *Bridge) handleVLogRead(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[vlogReadArgs](raw)
	if err != nil {
		return nil, err
	}
	if args.To != 0 && args.To < args.From {
		return nil, fmt.Errorf("mcp: vlog to step %d is before from step %d", args.To, args.From)
	}
	log := b.cfg.VLog
	if b.cfg.VLogFunc != nil {
		if dynamic := b.cfg.VLogFunc(); dynamic != nil {
			log = dynamic
		}
	}
	result := VLogReadResult{Entity: args.Entity, Category: args.Category, From: args.From, To: args.To}
	if log == nil {
		return result, nil
	}
	result.Configured = true
	result.Entries = log.Entries(args.Entity, args.Category, args.From, args.To)
	result.Shapes = log.Shapes(args.Entity, args.From, args.To)
	return result, nil
}
