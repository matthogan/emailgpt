package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/matthogan/emailgpt/internal/store"
)

type Dispatcher struct {
	log          *slog.Logger
	store        *store.DB
	bus          *EventBus
	owner        string
	pollInterval time.Duration
	lease        time.Duration
}

func NewDispatcher(log *slog.Logger, st *store.DB, bus *EventBus, owner string, poll, lease time.Duration) *Dispatcher {
	return &Dispatcher{log: log, store: st, bus: bus, owner: owner, pollInterval: poll, lease: lease}
}

func (d *Dispatcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()
	for {
		if err := d.dispatchOnce(ctx); err != nil {
			d.log.Warn("outbox dispatch failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-d.bus.Nudge:
		case <-ticker.C:
		}
	}
}

func (d *Dispatcher) dispatchOnce(ctx context.Context) error {
	if _, err := d.store.RequeueExpiredLeases(ctx); err != nil {
		return err
	}
	events, err := d.store.ClaimOutbox(ctx, d.owner, 10, d.lease)
	if err != nil {
		return err
	}
	for _, ev := range events {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		switch ev.EventType {
		case "email.request.ingested":
			d.bus.RequestIngested <- ev
		case "email.response.ready":
			d.bus.ResponseReady <- ev
		default:
			_ = d.store.CompleteOutbox(ctx, ev.ID)
			d.log.Warn("unknown event type marked done", "event_type", ev.EventType, "event_id", ev.ID)
		}
	}
	return nil
}
