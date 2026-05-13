package a2a

import (
	"context"
	"fmt"
	"strings"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
)

// CLIExecutor implements the a2asrv.AgentExecutor interface by delegating
// to a CLI backend.
type CLIExecutor struct {
	b backend.Backend
}

// NewCLIExecutor creates a new executor backed by the given CLI backend.
func NewCLIExecutor(b backend.Backend) *CLIExecutor {
	return &CLIExecutor{b: b}
}

// Execute handles an incoming A2A message by running the CLI backend and
// streaming events back through the event queue.
func (e *CLIExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, queue eventqueue.Queue) error {
	message := extractUserMessage(reqCtx)
	if message == "" {
		ev := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateFailed,
			a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: "no user message provided"}))
		ev.Final = true
		return queue.Write(ctx, ev)
	}

	// Emit working status
	if err := queue.Write(ctx, a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateWorking, nil)); err != nil {
		return fmt.Errorf("write working event: %w", err)
	}

	sessionID := string(reqCtx.TaskID)
	events, err := e.b.Execute(ctx, sessionID, message, backend.ExecuteOpts{})
	if err != nil {
		ev := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateFailed,
			a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: fmt.Sprintf("backend error: %v", err)}))
		ev.Final = true
		return queue.Write(ctx, ev)
	}

	// Stream artifact chunks, accumulate for final message
	var output strings.Builder
	var artifactID a2a.ArtifactID

	for ev := range events {
		switch ev.Type {
		case backend.EventTextChunk:
			output.WriteString(ev.Content)
			output.WriteString("\n")
			// Stream as artifact update
			var artEvent *a2a.TaskArtifactUpdateEvent
			if artifactID == "" {
				artEvent = a2a.NewArtifactEvent(reqCtx, a2a.TextPart{Text: ev.Content})
				artifactID = artEvent.Artifact.ID
			} else {
				artEvent = a2a.NewArtifactUpdateEvent(reqCtx, artifactID, a2a.TextPart{Text: ev.Content})
			}
			if err := queue.Write(ctx, artEvent); err != nil {
				return fmt.Errorf("write artifact event: %w", err)
			}

		case backend.EventToolCall:
			chunk := fmt.Sprintf("[tool_call: %s] %s", ev.Meta["tool"], ev.Content)
			output.WriteString(chunk)
			output.WriteString("\n")

		case backend.EventToolResult:
			chunk := fmt.Sprintf("[tool_result: %s] %s", ev.Meta["tool"], ev.Content)
			output.WriteString(chunk)
			output.WriteString("\n")

		case backend.EventError:
			failEv := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateFailed,
				a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: ev.Content}))
			failEv.Final = true
			return queue.Write(ctx, failEv)

		case backend.EventDone:
			// handled after loop
		}
	}

	// Emit completed
	result := strings.TrimSpace(output.String())
	if result == "" {
		result = "(no output)"
	}
	completeEv := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateCompleted,
		a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: result}))
	completeEv.Final = true
	return queue.Write(ctx, completeEv)
}

// Cancel terminates an ongoing execution.
func (e *CLIExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, queue eventqueue.Queue) error {
	sessionID := string(reqCtx.TaskID)
	_ = e.b.Cancel(ctx, sessionID)

	ev := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateCanceled, nil)
	ev.Final = true
	return queue.Write(ctx, ev)
}

// extractUserMessage pulls the text content from the A2A request.
func extractUserMessage(reqCtx *a2asrv.RequestContext) string {
	msg := reqCtx.Message
	if msg == nil {
		return ""
	}
	var parts []string
	for _, part := range msg.Parts {
		if tp, ok := part.(a2a.TextPart); ok {
			parts = append(parts, tp.Text)
		}
	}
	return strings.Join(parts, "\n")
}
