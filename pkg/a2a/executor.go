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
// to a CLI backend and translating structured events into A2A protocol messages.
type CLIExecutor struct {
	b backend.Backend
}

// NewCLIExecutor creates a new executor backed by the given CLI backend.
func NewCLIExecutor(b backend.Backend) *CLIExecutor {
	return &CLIExecutor{b: b}
}

// Execute handles an incoming A2A message by running the CLI backend and
// streaming structured events (tool calls, results, text) through the A2A event queue.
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

	// Stream events as A2A artifacts and status updates
	var finalText strings.Builder
	var artifactID a2a.ArtifactID

	for ev := range events {
		switch ev.Type {
		case backend.EventTextChunk:
			finalText.WriteString(ev.Content)
			finalText.WriteString("\n")

			// Stream text as artifact update
			var artEvent *a2a.TaskArtifactUpdateEvent
			if artifactID == "" {
				artEvent = a2a.NewArtifactEvent(reqCtx, a2a.TextPart{Text: ev.Content})
				artifactID = artEvent.Artifact.ID
			} else {
				artEvent = a2a.NewArtifactUpdateEvent(reqCtx, artifactID, a2a.TextPart{Text: ev.Content})
			}
			if err := queue.Write(ctx, artEvent); err != nil {
				return fmt.Errorf("write text artifact: %w", err)
			}

		case backend.EventToolCall:
			// Emit tool call as a structured DataPart in a working status message
			data := map[string]any{
				"type": "function_call",
				"name": ev.Tool.Name,
				"id":   ev.Tool.ID,
			}
			if ev.Tool.Input != nil {
				data["input"] = ev.Tool.Input
			}

			msg := a2a.NewMessage(a2a.MessageRoleAgent,
				a2a.DataPart{
					Data:     data,
					Metadata: map[string]any{"type": "function_call"},
				},
			)
			statusEv := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateWorking, msg)
			if err := queue.Write(ctx, statusEv); err != nil {
				return fmt.Errorf("write tool_call event: %w", err)
			}

		case backend.EventToolResult:
			// Emit tool result as a structured DataPart
			data := map[string]any{
				"type":     "function_response",
				"name":     ev.Result.Name,
				"call_id":  ev.Result.CallID,
				"is_error": ev.Result.IsError,
			}
			if ev.Result.Output != nil {
				data["output"] = ev.Result.Output
			}

			msg := a2a.NewMessage(a2a.MessageRoleAgent,
				a2a.DataPart{
					Data:     data,
					Metadata: map[string]any{"type": "function_response"},
				},
			)
			statusEv := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateWorking, msg)
			if err := queue.Write(ctx, statusEv); err != nil {
				return fmt.Errorf("write tool_result event: %w", err)
			}

		case backend.EventThinking:
			// Emit thinking as artifact (separate from main output)
			thinkPart := a2a.DataPart{
				Data: map[string]any{
					"type":    "thinking",
					"content": ev.Content,
				},
				Metadata: map[string]any{"type": "thinking"},
			}
			msg := a2a.NewMessage(a2a.MessageRoleAgent, thinkPart)
			statusEv := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateWorking, msg)
			if err := queue.Write(ctx, statusEv); err != nil {
				return fmt.Errorf("write thinking event: %w", err)
			}

		case backend.EventError:
			failEv := a2a.NewStatusUpdateEvent(reqCtx, a2a.TaskStateFailed,
				a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: ev.Content}))
			failEv.Final = true
			return queue.Write(ctx, failEv)

		case backend.EventDone:
			// handled after loop
		}
	}

	// Emit completed with final text summary
	result := strings.TrimSpace(finalText.String())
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
