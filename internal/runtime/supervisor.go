package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/matthogan/emailgpt/internal/app"
	gmailprovider "github.com/matthogan/emailgpt/internal/providers/gmail"
	"github.com/matthogan/emailgpt/internal/providers/llm"
	"github.com/matthogan/emailgpt/internal/scanner"
	"github.com/matthogan/emailgpt/internal/store"
	"github.com/matthogan/emailgpt/internal/worker"
)

type Supervisor struct {
	cfg     app.Config
	log     *slog.Logger
	version string
	commit  string
	date    string
}

func NewSupervisor(cfg app.Config, log *slog.Logger, version, commit, date string) *Supervisor {
	return &Supervisor{cfg: cfg, log: log, version: version, commit: commit, date: date}
}

func (s *Supervisor) Run(ctx context.Context) (runErr error) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	s.log.Info("emailgpt starting", "version", s.version, "commit", s.commit, "date", s.date, "instance_id", s.cfg.App.InstanceID)
	defer func() {
		if runErr == nil {
			s.log.Info("emailgpt stopped", "reason", "normal shutdown")
		} else {
			s.log.Error("emailgpt stopped", "reason", "error", "error", runErr)
		}
	}()
	if err := app.EnsureDirs(s.cfg); err != nil {
		return err
	}
	db, err := store.Open(ctx, s.cfg.App.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	staleBefore := time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339Nano)
	if n, err := db.MarkStaleSendingAmbiguous(ctx, staleBefore); err == nil && n > 0 {
		s.log.Warn("marked stale sends ambiguous", "count", n)
	}
	gmailClient, err := gmailprovider.NewClient(ctx, s.cfg)
	if err != nil {
		return err
	}
	llmClient, err := llm.New(s.cfg)
	if err != nil {
		return err
	}
	err = s.runWithClients(ctx, db, gmailClient, llmClient, false)
	if errors.Is(err, context.Canceled) {
		s.log.Info("shutdown requested")
		return nil
	}
	return err
}

func (s *Supervisor) ScanOnce(ctx context.Context, drain time.Duration) error {
	if err := app.EnsureDirs(s.cfg); err != nil {
		return err
	}
	db, err := store.Open(ctx, s.cfg.App.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	gmailClient, err := gmailprovider.NewClient(ctx, s.cfg)
	if err != nil {
		return err
	}
	llmClient, err := llm.New(s.cfg)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- s.runWithClients(runCtx, db, gmailClient, llmClient, true) }()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	case <-time.After(500 * time.Millisecond):
	}
	sc := scanner.New(s.cfg, s.log.With("component", "scanner"), db, gmailClient, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		cancel()
		return err
	}
	if drain > 0 {
		if err := s.waitForOutboxIdle(ctx, db, drain); err != nil {
			cancel()
			<-errCh
			return err
		}
	}
	cancel()
	err = <-errCh
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func (s *Supervisor) waitForOutboxIdle(ctx context.Context, db *store.DB, timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		active, err := db.ActiveOutboxCount(ctx)
		if err != nil {
			return err
		}
		if active == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("scan --once timed out waiting for %d active outbox event(s); increase --drain-timeout or run emailgpt run", active)
		case <-ticker.C:
		}
	}
}

func (s *Supervisor) runWithClients(ctx context.Context, db *store.DB, gmailClient *gmailprovider.Client, llmClient llm.Client, noScanner bool) error {
	poll, _ := time.ParseDuration(s.cfg.Workers.OutboxPollInterval)
	lease, _ := time.ParseDuration(s.cfg.Workers.LeaseDuration)
	initial, _ := time.ParseDuration(s.cfg.Workers.InitialRetryDelay)
	maxDelay, _ := time.ParseDuration(s.cfg.Workers.MaxRetryDelay)
	bus := worker.NewEventBus(100)
	g, ctx := errgroup.WithContext(ctx)
	dispatcher := worker.NewDispatcher(s.log.With("component", "dispatcher"), db, bus, s.cfg.App.InstanceID, poll, lease)
	g.Go(func() error { return ignoreCanceled(dispatcher.Run(ctx)) })
	for i := 0; i < s.cfg.Workers.LLMWorkerCount; i++ {
		w := worker.NewLLMWorker(s.cfg, s.log.With("component", "llm_worker", "worker", i), db, llmClient, bus, initial, maxDelay)
		g.Go(func() error { return ignoreCanceled(w.Run(ctx)) })
	}
	for i := 0; i < s.cfg.Workers.MailerWorkerCount; i++ {
		w := worker.NewMailerWorker(s.cfg, s.log.With("component", "mailer_worker", "worker", i), db, gmailClient, bus, initial, maxDelay)
		g.Go(func() error { return ignoreCanceled(w.Run(ctx)) })
	}
	if s.cfg.Observability.HealthAddr != "" {
		health := app.NewHealthServer(s.cfg, db)
		g.Go(func() error { return ignoreCanceled(health.Run(ctx)) })
	}
	if !noScanner {
		sc := scanner.New(s.cfg, s.log.With("component", "scanner"), db, gmailClient, bus.Notify)
		interval, _ := time.ParseDuration(s.cfg.Scanner.PollInterval)
		g.Go(func() error {
			s.log.Info("scanner loop started", "poll_interval", interval.String())
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				if err := sc.ScanOnce(ctx); err != nil {
					if errors.Is(err, context.Canceled) {
						return nil
					}
					s.log.Warn("scan failed", "error", err)
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-ticker.C:
				}
			}
		})
	}
	return g.Wait()
}

func ignoreCanceled(err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
