package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/process"
)

// Backend wraps the OpenAI Codex CLI as an A2A-compatible backend.
type Backend struct {
	pm    *process.Manager
	model string
}

// New creates a new Codex backend.
func New(model string) *Backend {
	return &Backend{
		pm:    process.NewManager(),
		model: model,
	}
}

func (b *Backend) Name() string { return "codex" }

func (b *Backend) Healthy() bool {
	_, err := exec.LookPath("codex")
	return err == nil
}

func (b *Backend) Execute(ctx context.Context, sessionID, message string, opts backend.ExecuteOpts) (<-chan backend.Event, error) {
	args := []string{
		"--quiet",
		"--full-stdout",
		"--json",
	}

	if b.model != "" {
		args = append(args, "--model", b.model)
	}

	// Codex takes the prompt as the last positional argument
	args = append(args, message)

	var env []string
	for k, v := range opts.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	rawEvents, err := b.pm.Run(ctx, sessionID, process.RunOpts{
		Cmd:     "codex",
		Args:    args,
		Env:     env,
		WorkDir: opts.WorkDir,
	})
	if err != nil {
		return nil, fmt.Errorf("launch codex: %w", err)
	}

	events := make(chan backend.Event, 64)
	go func() {
		defer close(events)
		for raw := range rawEvents {
			if raw.Type == backend.EventError || raw.Type == backend.EventDone {
				events <- raw
				continue
			}
			parsed := parseCodexEvent(raw.Content)
			if parsed != nil {
				events <- *parsed
			}
		}
	}()

	return events, nil
}

func (b *Backend) Cancel(ctx context.Context, sessionID string) error {
	return b.pm.Cancel(sessionID)
}

// codexStreamEvent represents a JSON event from `codex --json`.
type codexStreamEvent struct {
	Type    string `json:"type"`
	Content string `json:"content,omitempty"`
	Message string `json:"message,omitempty"`
	Tool    string `json:"tool,omitempty"`
	ToolID  string `json:"call_id,omitempty"`
	Input   any    `json:"input,omitempty"`
	Output  any    `json:"output,omitempty"`
	Status  string `json:"status,omitempty"`
}

func parseCodexEvent(line string) *backend.Event {
	var ev codexStreamEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		// Not JSON — treat as raw text output
		return &backend.Event{
			Type:      backend.EventTextChunk,
			Timestamp: time.Now(),
			Content:   line,
		}
	}

	now := time.Now()

	switch ev.Type {
	case "message", "text", "assistant":
		content := ev.Content
		if content == "" {
			content = ev.Message
		}
		if content == "" {
			return nil
		}
		return &backend.Event{
			Type:      backend.EventTextChunk,
			Timestamp: now,
			Content:   content,
		}

	case "function_call", "tool_call":
		inputMap := toMap(ev.Input)
		return &backend.Event{
			Type:      backend.EventToolCall,
			Timestamp: now,
			Tool: &backend.ToolCall{
				ID:    ev.ToolID,
				Name:  ev.Tool,
				Input: inputMap,
			},
		}

	case "function_call_output", "tool_result":
		outputMap := toMap(ev.Output)
		isErr := ev.Status == "error"
		return &backend.Event{
			Type:      backend.EventToolResult,
			Timestamp: now,
			Result: &backend.ToolResult{
				CallID:  ev.ToolID,
				Name:    ev.Tool,
				Output:  outputMap,
				IsError: isErr,
			},
		}

	case "reasoning", "thinking":
		content := ev.Content
		if content == "" {
			content = ev.Message
		}
		if content == "" {
			return nil
		}
		return &backend.Event{
			Type:      backend.EventThinking,
			Timestamp: now,
			Content:   content,
		}

	default:
		return nil
	}
}

func toMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"raw": fmt.Sprintf("%v", v)}
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return map[string]any{"raw": string(raw)}
	}
	return m
}
