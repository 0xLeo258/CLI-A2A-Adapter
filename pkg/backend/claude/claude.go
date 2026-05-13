package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/process"
)

// Backend wraps Claude Code CLI as an A2A-compatible backend.
type Backend struct {
	pm    *process.Manager
	model string
}

// New creates a new Claude Code backend.
func New(model string) *Backend {
	return &Backend{
		pm:    process.NewManager(),
		model: model,
	}
}

func (b *Backend) Name() string { return "claude" }

func (b *Backend) Healthy() bool {
	_, err := exec.LookPath("claude")
	return err == nil
}

func (b *Backend) Execute(ctx context.Context, sessionID, message string, opts backend.ExecuteOpts) (<-chan backend.Event, error) {
	args := []string{
		"--print",
		"--output-format", "stream-json",
		"--message", message,
	}

	if b.model != "" {
		args = append(args, "--model", b.model)
	}
	if opts.SystemPrompt != "" {
		args = append(args, "--system-prompt", opts.SystemPrompt)
	}

	var env []string
	for k, v := range opts.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	rawEvents, err := b.pm.Run(ctx, sessionID, process.RunOpts{
		Cmd:     "claude",
		Args:    args,
		Env:     env,
		WorkDir: opts.WorkDir,
	})
	if err != nil {
		return nil, fmt.Errorf("launch claude: %w", err)
	}

	events := make(chan backend.Event, 64)
	go func() {
		defer close(events)
		for raw := range rawEvents {
			if raw.Type == backend.EventError || raw.Type == backend.EventDone {
				events <- raw
				continue
			}
			// Parse Claude's streaming JSON output into structured events
			parsed := parseClaudeEvent(raw.Content)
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

// claudeStreamEvent represents a JSON event from `claude --output-format stream-json`.
type claudeStreamEvent struct {
	Type       string `json:"type"`
	Subtype    string `json:"subtype,omitempty"`
	Content    string `json:"content,omitempty"`
	Message    string `json:"message,omitempty"`
	ToolID     string `json:"tool_use_id,omitempty"`
	ToolName   string `json:"name,omitempty"`
	Input      any    `json:"input,omitempty"`
	Output     any    `json:"output,omitempty"`
	IsError    bool   `json:"is_error,omitempty"`
	CostUSD    any    `json:"cost_usd,omitempty"`
	DurationMS any    `json:"duration_ms,omitempty"`
}

func parseClaudeEvent(line string) *backend.Event {
	var ev claudeStreamEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		// Not JSON — treat as raw text
		return &backend.Event{
			Type:      backend.EventTextChunk,
			Timestamp: time.Now(),
			Content:   line,
		}
	}

	now := time.Now()

	switch ev.Type {
	case "assistant":
		// Agent text output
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

	case "tool_use":
		// Agent is calling a tool
		inputMap := toMap(ev.Input)
		return &backend.Event{
			Type:      backend.EventToolCall,
			Timestamp: now,
			Tool: &backend.ToolCall{
				ID:    ev.ToolID,
				Name:  ev.ToolName,
				Input: inputMap,
			},
		}

	case "tool_result":
		// Tool returned a result
		outputMap := toMap(ev.Output)
		return &backend.Event{
			Type:      backend.EventToolResult,
			Timestamp: now,
			Result: &backend.ToolResult{
				CallID:  ev.ToolID,
				Name:    ev.ToolName,
				Output:  outputMap,
				IsError: ev.IsError,
			},
		}

	case "thinking":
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

	case "result":
		// Final result message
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
			Meta:      map[string]string{"final": "true"},
		}

	default:
		return nil
	}
}

// toMap converts an arbitrary value to map[string]any.
func toMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	// Fallback: marshal and re-unmarshal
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
