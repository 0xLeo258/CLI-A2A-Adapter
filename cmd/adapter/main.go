package main

import (
	"fmt"
	"os"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/a2a"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend/claude"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend/codex"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend/generic"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}

	b, err := createBackend(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "backend init error: %v\n", err)
		os.Exit(1)
	}

	srv, err := a2a.NewServer(cfg, b)
	if err != nil {
		fmt.Fprintf(os.Stderr, "server init error: %v\n", err)
		os.Exit(1)
	}

	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}

func createBackend(cfg *config.Config) (backend.Backend, error) {
	switch cfg.Backend {
	case "claude":
		return claude.New(cfg.ClaudeModel), nil
	case "codex":
		return codex.New(cfg.CodexModel), nil
	case "generic":
		return generic.New(cfg.GenericCmd, cfg.GenericArgs), nil
	default:
		return nil, fmt.Errorf("unknown backend: %s", cfg.Backend)
	}
}
