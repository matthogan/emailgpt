package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/matthogan/emailgpt/internal/store"
)

type HealthServer struct {
	cfg Config
	db  *store.DB
	srv *http.Server
}

func NewHealthServer(cfg Config, db *store.DB) *HealthServer {
	mux := http.NewServeMux()
	hs := &HealthServer{cfg: cfg, db: db, srv: &http.Server{
		Addr:              cfg.Observability.HealthAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}}
	mux.HandleFunc("/healthz", hs.healthz)
	mux.HandleFunc("/readyz", hs.readyz)
	if cfg.Observability.EnableMetrics {
		path := cfg.Observability.MetricsPath
		if path == "" {
			path = "/metrics"
		}
		mux.Handle(path, promhttp.Handler())
	}
	return hs
}

func (h *HealthServer) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", h.cfg.Observability.HealthAddr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = h.srv.Shutdown(shutdownCtx)
	}()
	err = h.srv.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func (h *HealthServer) healthz(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("ok\n"))
}

func (h *HealthServer) readyz(w http.ResponseWriter, r *http.Request) {
	if err := h.db.SQL().PingContext(r.Context()); err != nil {
		http.Error(w, fmt.Sprintf("db: %v", err), http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ready\n"))
}
