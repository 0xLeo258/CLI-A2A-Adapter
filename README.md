# CLI-A2A-Adapter

A generic adapter that wraps CLI-based AI agents (Claude Code, Codex, or any custom CLI) and exposes them as [A2A (Agent-to-Agent)](https://github.com/a2aproject/a2a-spec) compatible endpoints, ready for deployment in [kagent](https://github.com/kagent-dev/kagent) as BYO agents.

## Architecture

```
┌─────────────────────────────────────────────────┐
│  CLI-A2A-Adapter                                 │
│                                                  │
│  :8080 A2A JSON-RPC Server                       │
│    ├─ /.well-known/agent.json (agent card)       │
│    ├─ /health                                    │
│    └─ / (JSON-RPC: message/send, tasks/get)      │
│                                                  │
│  Backend Interface                               │
│    ├─ claude  → wraps `claude` CLI               │
│    ├─ codex   → wraps `codex` CLI                │
│    └─ generic → wraps any stdin/stdout CLI       │
└─────────────────────────────────────────────────┘
```

## Quick Start

### Prerequisites

- Go 1.23+
- The CLI tool you want to wrap (e.g., `claude`, `codex`)

### Run locally

```bash
# Claude Code backend
export ADAPTER_BACKEND=claude
export ANTHROPIC_API_KEY=sk-ant-...
make run

# Codex backend
export ADAPTER_BACKEND=codex
export OPENAI_API_KEY=sk-...
make run

# Generic backend (any CLI)
export ADAPTER_BACKEND=generic
export GENERIC_CMD=/usr/local/bin/my-agent
make run
```

### Test the endpoint

```bash
# Check agent card
curl -s http://localhost:8080/.well-known/agent.json | jq .

# Send a message (A2A JSON-RPC)
curl -s http://localhost:8080/ -X POST -H "Content-Type: application/json" -d '{
  "jsonrpc": "2.0",
  "id": "1",
  "method": "message/send",
  "params": {
    "message": {
      "role": "user",
      "parts": [{"type": "text", "text": "Hello, what can you do?"}]
    }
  }
}'
```

## Deploy in kagent

```yaml
apiVersion: kagent.dev/v1alpha2
kind: Agent
metadata:
  name: claude-code
spec:
  type: byo
  description: "Claude Code agent via CLI-A2A-Adapter"
  byo:
    deployment:
      image: ghcr.io/0xleo258/cli-a2a-adapter:latest
      env:
        - name: ADAPTER_BACKEND
          value: "claude"
        - name: ANTHROPIC_API_KEY
          valueFrom:
            secretKeyRef:
              name: claude-secrets
              key: api-key
```

## Configuration

| Environment Variable | Required | Default | Description |
|---------------------|----------|---------|-------------|
| `ADAPTER_BACKEND` | Yes | — | Backend to use: `claude`, `codex`, `generic` |
| `ADAPTER_PORT` | No | `8080` | HTTP server port |
| `ADAPTER_AGENT_NAME` | No | `<backend>-agent` | Agent card name |
| `ADAPTER_AGENT_DESCRIPTION` | No | auto | Agent card description |
| `ANTHROPIC_API_KEY` | For claude | — | Claude API key |
| `CLAUDE_MODEL` | No | — | Override Claude model |
| `OPENAI_API_KEY` | For codex | — | OpenAI API key |
| `CODEX_MODEL` | No | — | Override Codex model |
| `GENERIC_CMD` | For generic | — | Command binary path |
| `GENERIC_ARGS` | No | — | Comma-separated args (`{message}` is replaced) |

## Adding a new backend

Implement the `Backend` interface in `pkg/backend/backend.go`:

```go
type Backend interface {
    Name() string
    Execute(ctx context.Context, sessionID, message string, opts ExecuteOpts) (<-chan Event, error)
    Cancel(ctx context.Context, sessionID string) error
    Healthy() bool
}
```

Add your implementation under `pkg/backend/<name>/` and register it in `cmd/adapter/main.go`.

## Building

```bash
make build          # Build binary
make docker         # Build Docker image
make test           # Run tests
make lint           # Run linter
```

## License

Apache 2.0
