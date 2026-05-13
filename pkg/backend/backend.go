package backend

import "context"

// EventType classifies streaming events from a CLI backend.
type EventType int

const (
	EventTextChunk  EventType = iota // Partial text output
	EventToolCall                    // CLI is calling a tool (file edit, command, etc.)
	EventToolResult                  // Tool call result
	EventDone                        // Execution completed
	EventError                       // Execution failed
)

// Event represents a single streaming event from the CLI process.
type Event struct {
	Type    EventType
	Content string
	Meta    map[string]string
}

// ExecuteOpts holds optional parameters for backend execution.
type ExecuteOpts struct {
	// WorkDir sets the working directory for the CLI process.
	WorkDir string
	// Env sets additional environment variables.
	Env map[string]string
	// SystemPrompt overrides the default system prompt if supported.
	SystemPrompt string
}

// Backend is the interface that all CLI adapters must implement.
type Backend interface {
	// Name returns the backend identifier (e.g. "claude", "codex", "generic").
	Name() string

	// Execute sends a message to the CLI and streams response events.
	// The returned channel is closed when execution completes.
	Execute(ctx context.Context, sessionID string, message string, opts ExecuteOpts) (<-chan Event, error)

	// Cancel terminates an ongoing execution for the given session.
	Cancel(ctx context.Context, sessionID string) error

	// Healthy reports whether the backend is ready to accept requests.
	Healthy() bool
}
