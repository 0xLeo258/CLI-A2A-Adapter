package generic

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/process"
)

// Backend wraps an arbitrary CLI command as an A2A-compatible backend.
// The user message is passed via stdin.
type Backend struct {
	pm   *process.Manager
	cmd  string
	args []string
}

// New creates a new generic CLI backend.
// args may contain "{message}" which will be replaced with the user message.
func New(cmd string, args []string) *Backend {
	return &Backend{
		pm:   process.NewManager(),
		cmd:  cmd,
		args: args,
	}
}

func (b *Backend) Name() string { return "generic" }

func (b *Backend) Healthy() bool {
	_, err := exec.LookPath(b.cmd)
	return err == nil
}

func (b *Backend) Execute(ctx context.Context, sessionID, message string, opts backend.ExecuteOpts) (<-chan backend.Event, error) {
	// Replace {message} placeholder in args
	args := make([]string, len(b.args))
	for i, arg := range b.args {
		args[i] = strings.ReplaceAll(arg, "{message}", message)
	}

	var env []string
	for k, v := range opts.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	// Determine if message should go via stdin or args
	useStdin := true
	for _, arg := range b.args {
		if strings.Contains(arg, "{message}") {
			useStdin = false
			break
		}
	}

	stdin := ""
	if useStdin {
		stdin = message
	}

	rawEvents, err := b.pm.Run(ctx, sessionID, process.RunOpts{
		Cmd:     b.cmd,
		Args:    args,
		Env:     env,
		WorkDir: opts.WorkDir,
		Stdin:   stdin,
	})
	if err != nil {
		return nil, fmt.Errorf("launch %s: %w", b.cmd, err)
	}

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
