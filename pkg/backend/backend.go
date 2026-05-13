package backend

import (
	"context"
	"time"
)

// EventType classifies streaming events from a CLI backend.
type EventType int

const (
	EventTextChunk  EventType = iota // Partial text output from the agent
	EventToolCall                    // Agent is invoking a tool
	EventToolResult                  // Tool invocation completed
	EventThinking                    // Agent is thinking/reasoning (not final output)
	EventDone                        // Execution completed successfully
	EventError                       // Execution failed
)

// ToolCall represents a structured tool invocation by the CLI agent.
type ToolCall struct {
	// ID is a unique identifier for this tool call (for correlating call → result).
	ID string
	// Name is the tool name (e.g. "file_edit", "bash", "web_search", "read_file").
	Name string
	// Input is the structured input to the tool.
	Input map[string]any
}

// ToolResult represents the outcome of a tool invocation.
type ToolResult struct {
	// CallID correlates this result back to the originating ToolCall.ID.
	CallID string
	// Name is the tool name (for convenience).
	Name string
	// Output is the structured output (may contain "content", "diff", "stdout", etc.).
	Output map[string]any
	// IsError indicates the tool call failed.
	IsError bool
}

// Event represents a single streaming event from the CLI process.
// All backends MUST emit events using this unified structure.
// The executor translates these into A2A protocol events.
type Event struct {
	// Type classifies this event.
	Type EventType
	// Timestamp of when this event was produced.
	Timestamp time.Time

	// Content holds text data (for EventTextChunk, EventThinking, EventError).
	Content string

	// Tool holds structured tool call data (for EventToolCall).
	Tool *ToolCall
	// Result holds structured tool result data (for EventToolResult).
	Result *ToolResult

	// Meta holds optional key-value metadata.
	Meta map[string]string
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
// Each implementation is responsible for parsing its CLI's native output
// format into the unified Event stream. The executor layer handles
// translating these events into A2A protocol messages.
type Backend interface {
	// Name returns the backend identifier (e.g. "claude", "codex", "generic").
	Name() string

	// Execute sends a message to the CLI and streams response events.
	// Implementations MUST:
	//   - Emit EventToolCall before each tool invocation
	//   - Emit EventToolResult after each tool invocation
	//   - Emit EventTextChunk for agent text output
	//   - Emit exactly one EventDone or EventError before closing the channel
	// The returned channel is closed when execution completes.
	Execute(ctx context.Context, sessionID string, message string, opts ExecuteOpts) (<-chan Event, error)

	// Cancel terminates an ongoing execution for the given session.
	Cancel(ctx context.Context, sessionID string) error

	// Healthy reports whether the backend is ready to accept requests.
	Healthy() bool
}
