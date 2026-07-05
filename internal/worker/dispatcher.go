package worker

import (
	"context"
	"encoding/json"
	"fmt"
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
			d.deadLetterUnknownEvent(ctx, ev)
		}
	}
	return nil
}

func (d *Dispatcher) deadLetterUnknownEvent(ctx context.Context, ev store.OutboxEvent) {
	const reason = "unknown outbox event type"
	if err := d.store.DeadLetterOutbox(ctx, ev.ID, reason); err != nil {
		d.log.Error("unknown outbox event dead-letter failed", "event_type", ev.EventType, "event_id", ev.ID, "error", err)
		return
	}
	detail, err := json.Marshal(map[string]any{
		"event_id":       ev.ID,
		"event_type":     ev.EventType,
		"aggregate_type": ev.AggregateType,
		"aggregate_id":   ev.AggregateID,
		"reason":         reason,
	})
	if err != nil {
		d.log.Warn("unknown outbox event audit detail failed", "event_type", ev.EventType, "event_id", ev.ID, "error", err)
		detail = []byte(`{"reason":"unknown outbox event type"}`)
	}
	if err := d.store.Audit(ctx, "outbox_event", fmt.Sprintf("%d", ev.ID), "dead_letter_unknown_event", "system", string(detail)); err != nil {
		d.log.Warn("unknown outbox event audit failed", "event_type", ev.EventType, "event_id", ev.ID, "error", err)
	}
	d.log.Warn("unknown outbox event dead-lettered", "event_type", ev.EventType, "event_id", ev.ID, "aggregate_type", ev.AggregateType, "aggregate_id", ev.AggregateID, "reason", reason)
}
