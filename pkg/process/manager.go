package process

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
)

// Session represents a running CLI process tied to a session ID.
type Session struct {
	ID     string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	cancel context.CancelFunc
	mu     sync.Mutex
}

// Manager handles the lifecycle of CLI subprocess sessions.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewManager creates a new process manager.
func NewManager() *Manager {
	return &Manager{
		sessions: make(map[string]*Session),
	}
}

// RunOpts configures a CLI process execution.
type RunOpts struct {
	Cmd     string
	Args    []string
	Env     []string
	WorkDir string
	Stdin   string // Input to write to stdin after process starts
}

// Run starts a CLI process and streams its stdout as events.
func (m *Manager) Run(ctx context.Context, sessionID string, opts RunOpts) (<-chan backend.Event, error) {
	ctx, cancel := context.WithCancel(ctx)

	cmd := exec.CommandContext(ctx, opts.Cmd, opts.Args...)
	if opts.WorkDir != "" {
		cmd.Dir = opts.WorkDir
	}
	if len(opts.Env) > 0 {
		cmd.Env = append(cmd.Environ(), opts.Env...)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	var stdin io.WriteCloser
	if opts.Stdin != "" {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			cancel()
			return nil, fmt.Errorf("stdin pipe: %w", err)
		}
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start process: %w", err)
	}

	session := &Session{
		ID:     sessionID,
		cmd:    cmd,
		stdin:  stdin,
		cancel: cancel,
	}

	m.mu.Lock()
	m.sessions[sessionID] = session
	m.mu.Unlock()

	// Write stdin if provided
	if opts.Stdin != "" && stdin != nil {
		go func() {
			_, _ = io.WriteString(stdin, opts.Stdin)
			_ = stdin.Close()
		}()
	}

	events := make(chan backend.Event, 64)

	go func() {
		defer close(events)
		defer cancel()
		defer func() {
			m.mu.Lock()
			delete(m.sessions, sessionID)
			m.mu.Unlock()
		}()

		// Stream stdout
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 1024*1024), 1024*1024) // 1MB buffer
		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			case events <- backend.Event{
				Type:      backend.EventTextChunk,
				Timestamp: time.Now(),
				Content:   scanner.Text(),
			}:
			}
		}

		// Collect stderr
		stderrBytes, _ := io.ReadAll(stderr)

		// Wait for process to exit
		if err := cmd.Wait(); err != nil {
			errMsg := string(stderrBytes)
			if errMsg == "" {
				errMsg = err.Error()
			}
			events <- backend.Event{
				Type:      backend.EventError,
				Timestamp: time.Now(),
				Content:   errMsg,
			}
			return
		}

		events <- backend.Event{Type: backend.EventDone, Timestamp: time.Now()}
	}()

	return events, nil
}

// Cancel kills the process for the given session.
func (m *Manager) Cancel(sessionID string) error {
	m.mu.RLock()
	session, ok := m.sessions[sessionID]
	m.mu.RUnlock()

	if !ok {
		return fmt.Errorf("session %q not found", sessionID)
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	session.cancel()
	return nil
}
