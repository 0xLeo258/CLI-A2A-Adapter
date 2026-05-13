package codex

import (
	"context"
	"fmt"
	"os/exec"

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

	// Pass through raw events (codex output is mostly plain text)
	events := make(chan backend.Event, 64)
	go func() {
		defer close(events)
		for raw := range rawEvents {
			events <- raw
		}
	}()

	return events, nil
}

func (b *Backend) Cancel(ctx context.Context, sessionID string) error {
	return b.pm.Cancel(sessionID)
}
