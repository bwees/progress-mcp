package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/bwees/progress-mcp/internal/progress"
	"github.com/go-fuego/fuego"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/fx"
)

type Config struct {
	Version   string
	AgentAddr string
	ViewAddr  string
	ViewURL   string
}

// AgentHandler has the MCP endpoint and the hook. Only this machine can use it.
func AgentHandler(cfg Config, service *progress.Service) *fuego.Server {
	s := newServer(cfg.AgentAddr)
	server := newMCPServer(cfg, service)
	fuego.Handle(s, "/mcp", mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true},
	))
	fuego.Post(s, "/jobs/{id}", func(c fuego.ContextWithBody[progress.Update]) (progress.Snapshot, error) {
		update, err := c.Body()
		if err != nil {
			return progress.Snapshot{}, err
		}
		job, err := service.Update(c.PathParam("id"), update)
		switch {
		case errors.Is(err, progress.ErrNotFound):
			return job, fuego.NotFoundError{Err: err, Detail: err.Error()}
		case errors.Is(err, progress.ErrInvalidState):
			return job, fuego.BadRequestError{Err: err, Detail: err.Error()}
		}
		return job, err
	})
	return s
}

// ViewHandler has only the read-only streams that the cards open from a browser.
func ViewHandler(cfg Config, service *progress.Service) *fuego.Server {
	s := newServer(cfg.ViewAddr)
	s.WriteTimeout = 0
	fuego.GetStd(s, "/jobs/{id}", func(w http.ResponseWriter, r *http.Request) { stream(service, w, r) })
	return s
}

func newServer(addr string) *fuego.Server {
	return fuego.NewServer(
		fuego.WithAddr(addr),
		fuego.WithoutStartupMessages(),
		fuego.WithoutLogger(),
		fuego.WithEngineOptions(fuego.WithOpenAPIConfig(fuego.OpenAPIConfig{
			DisableLocalSave: true, DisableMessages: true, DisableSwaggerUI: true,
		})),
	)
}

func Serve(lc fx.Lifecycle, shutdown fx.Shutdowner, cfg Config, service *progress.Service) {
	servers := []*fuego.Server{AgentHandler(cfg, service), ViewHandler(cfg, service)}
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			service.Resume()
			for _, s := range servers {
				go func() {
					if err := s.Run(); !errors.Is(err, http.ErrServerClosed) {
						slog.Error("server stopped", "address", s.Addr, "error", err)
						_ = shutdown.Shutdown(fx.ExitCode(1))
					}
				}()
			}
			return nil
		},
		OnStop: func(context.Context) error {
			service.Close()
			var failures error
			for _, s := range servers {
				failures = errors.Join(failures, s.Close())
			}
			return failures
		},
	})
}

func stream(service *progress.Service, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	id := r.PathValue("id")
	if _, err := service.Get(id); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")

	ticker := time.NewTicker(progress.SampleInterval)
	defer ticker.Stop()
	var sent progress.Snapshot
	for {
		job, err := service.Get(id)
		if err != nil {
			return
		}
		if job != sent {
			data, err := json.Marshal(job)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				return
			}
			sent = job
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
