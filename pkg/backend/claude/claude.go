package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"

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

	// Transform raw line events into structured backend events
	events := make(chan backend.Event, 64)
	go func() {
		defer close(events)
		for raw := range rawEvents {
			if raw.Type == backend.EventError || raw.Type == backend.EventDone {
				events <- raw
				continue
			}
			// Parse Claude's streaming JSON output
			parsed := b.parseStreamEvent(raw.Content)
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

// claudeStreamEvent represents a JSON event from claude --output-format stream-json.
type claudeStreamEvent struct {
	Type    string `json:"type"`
	Content string `json:"content,omitempty"`
	Message string `json:"message,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Input   any    `json:"input,omitempty"`
	Output  any    `json:"output,omitempty"`
}

func (b *Backend) parseStreamEvent(line string) *backend.Event {
	var ev claudeStreamEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		// Not JSON — treat as raw text
		return &backend.Event{Type: backend.EventTextChunk, Content: line}
	}

	switch ev.Type {
	case "assistant", "text":
		content := ev.Content
		if content == "" {
			content = ev.Message
		}
		if content == "" {
			return nil
		}
		return &backend.Event{Type: backend.EventTextChunk, Content: content}
	case "tool_use":
		meta := map[string]string{"tool": ev.Tool}
		inputJSON, _ := json.Marshal(ev.Input)
		return &backend.Event{
			Type:    backend.EventToolCall,
			Content: string(inputJSON),
			Meta:    meta,
		}
	case "tool_result":
		outputJSON, _ := json.Marshal(ev.Output)
		return &backend.Event{
			Type:    backend.EventToolResult,
			Content: string(outputJSON),
			Meta:    map[string]string{"tool": ev.Tool},
		}
	case "result":
		content := ev.Content
		if content == "" {
			content = ev.Message
		}
		return &backend.Event{Type: backend.EventTextChunk, Content: content}
	default:
		return nil
	}
}
