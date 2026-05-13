package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds the adapter configuration, populated from environment variables.
type Config struct {
	// Backend selects which CLI backend to use: "claude", "codex", or "generic".
	Backend string
	// Port is the HTTP port the A2A server listens on.
	Port string
	// AgentName is the name exposed in the A2A agent card.
	AgentName string
	// AgentDescription is the description exposed in the A2A agent card.
	AgentDescription string

	// Claude-specific
	ClaudeModel string // CLAUDE_MODEL override (e.g. "claude-sonnet-4-20250514")

	// Codex-specific
	CodexModel string // CODEX_MODEL override

	// Generic backend
	GenericCmd  string   // Binary path
	GenericArgs []string // Argument template (use {message} as placeholder)
}

// Load reads configuration from environment variables.
func Load() (*Config, error) {
	backend := os.Getenv("ADAPTER_BACKEND")
	if backend == "" {
		return nil, fmt.Errorf("ADAPTER_BACKEND is required (claude, codex, generic)")
	}

	port := os.Getenv("ADAPTER_PORT")
	if port == "" {
		port = "8080"
	}

	agentName := os.Getenv("ADAPTER_AGENT_NAME")
	if agentName == "" {
		agentName = backend + "-agent"
	}

	agentDesc := os.Getenv("ADAPTER_AGENT_DESCRIPTION")
	if agentDesc == "" {
		agentDesc = fmt.Sprintf("CLI-A2A adapter wrapping %s", backend)
	}

	cfg := &Config{
		Backend:          backend,
		Port:             port,
		AgentName:        agentName,
		AgentDescription: agentDesc,
		ClaudeModel:      os.Getenv("CLAUDE_MODEL"),
		CodexModel:       os.Getenv("CODEX_MODEL"),
		GenericCmd:       os.Getenv("GENERIC_CMD"),
	}

	if args := os.Getenv("GENERIC_ARGS"); args != "" {
		cfg.GenericArgs = strings.Split(args, ",")
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	switch c.Backend {
	case "claude", "codex", "generic":
	default:
		return fmt.Errorf("unsupported ADAPTER_BACKEND: %q (must be claude, codex, or generic)", c.Backend)
	}
	if c.Backend == "generic" && c.GenericCmd == "" {
		return fmt.Errorf("GENERIC_CMD is required when ADAPTER_BACKEND=generic")
	}
	return nil
}
