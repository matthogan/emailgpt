package worker

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/matthogan/emailgpt/internal/store"
)

func TestDispatcherDeadLettersUnknownEventType(t *testing.T) {
	ctx := context.Background()
	db := storeTestDB(t)
	if err := db.InsertOutboxEvent(ctx, "unknown.test", "email_request", "req1", ""); err != nil {
		t.Fatal(err)
	}

	dispatcher := NewDispatcher(slog.New(slog.NewTextHandler(io.Discard, nil)), db, NewEventBus(1), "test", time.Second, time.Minute)
	if err := dispatcher.dispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}

	dead, err := db.ListOutboxByStatus(ctx, "dead_letter", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(dead) != 1 {
		t.Fatalf("expected one dead-letter event, got %+v", dead)
	}
	if dead[0].EventType != "unknown.test" || dead[0].AggregateType != "email_request" || dead[0].AggregateID != "req1" {
		t.Fatalf("unexpected dead-letter event: %+v", dead[0])
	}
	if !dead[0].LastError.Valid || dead[0].LastError.String != "unknown outbox event type" {
		t.Fatalf("unexpected dead-letter reason: %+v", dead[0].LastError)
	}

	done, err := db.ListOutboxByStatus(ctx, "done", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 0 {
		t.Fatalf("unknown event must not be marked done: %+v", done)
	}

	var detail string
	err = db.SQL().QueryRowContext(ctx, `SELECT detail_json FROM audit_log WHERE entity_type = 'outbox_event' AND action = 'dead_letter_unknown_event'`).Scan(&detail)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"event_type":"unknown.test"`, `"aggregate_id":"req1"`, `"reason":"unknown outbox event type"`} {
		if !strings.Contains(detail, want) {
			t.Fatalf("audit detail %q missing %q", detail, want)
		}
	}
}

func TestDispatcherPublishesKnownEventTypes(t *testing.T) {
	ctx := context.Background()
	db := storeTestDB(t)
	for _, eventType := range []string{"email.request.ingested", "email.response.ready"} {
		if err := db.InsertOutboxEvent(ctx, eventType, "email_request", eventType, ""); err != nil {
			t.Fatal(err)
		}
	}
	bus := NewEventBus(2)
	dispatcher := NewDispatcher(slog.New(slog.NewTextHandler(io.Discard, nil)), db, bus, "test", time.Second, time.Minute)

	if err := dispatcher.dispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}

	assertEvent(t, bus.RequestIngested, "email.request.ingested")
	assertEvent(t, bus.ResponseReady, "email.response.ready")
}

func assertEvent(t *testing.T, ch <-chan store.OutboxEvent, wantType string) {
	t.Helper()
	select {
	case ev := <-ch:
		if ev.EventType != wantType {
			t.Fatalf("event type mismatch: got %q want %q", ev.EventType, wantType)
		}
	default:
		t.Fatalf("expected %s to be published", wantType)
	}
}
