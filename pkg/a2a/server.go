package a2a

import (
	"fmt"
	"net/http"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"

	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/backend"
	"github.com/0xLeo258/CLI-A2A-Adapter/pkg/config"
)

// Server is the A2A HTTP server that wraps a CLI backend.
type Server struct {
	cfg     *config.Config
	backend backend.Backend
	mux     *http.ServeMux
}

// NewServer creates a new A2A server for the given backend and config.
func NewServer(cfg *config.Config, b backend.Backend) (*Server, error) {
	executor := NewCLIExecutor(b)

	card := a2a.AgentCard{
		Name:        cfg.AgentName,
		Description: cfg.AgentDescription,
		Version:     "0.1.0",
		URL:         fmt.Sprintf("http://localhost:%s", cfg.Port),
		Capabilities: a2a.AgentCapabilities{
			Streaming:              true,
			StateTransitionHistory: true,
		},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills: []a2a.AgentSkill{
			{
				ID:          b.Name() + "-execute",
				Name:        b.Name() + " execute",
				Description: fmt.Sprintf("Execute tasks using %s CLI", b.Name()),
			},
		},
	}

	reqHandler := a2asrv.NewHandler(executor)
	handler := a2asrv.NewJSONRPCHandler(reqHandler)

	mux := http.NewServeMux()
	mux.Handle("/", handler)
	mux.Handle("/.well-known/agent.json", a2asrv.NewStaticAgentCardHandler(&card))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if b.Healthy() {
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{"status":"healthy"}`)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, `{"status":"unhealthy","backend":"%s"}`, b.Name())
		}
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "ok")
	})

	return &Server{
		cfg:     cfg,
		backend: b,
		mux:     mux,
	}, nil
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe() error {
	addr := ":" + s.cfg.Port
	fmt.Printf("CLI-A2A-Adapter starting on %s (backend: %s)\n", addr, s.backend.Name())
	return http.ListenAndServe(addr, s.mux)
}
