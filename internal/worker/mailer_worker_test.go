package worker

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/store"
)

type fakeMailer struct {
	drafted bool
	sent    bool
	msg     email.OutboundMessage
}

func (f *fakeMailer) Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	f.sent = true
	f.msg = msg
	return email.SendResult{ProviderMessageID: "sent1", ProviderThreadID: msg.ThreadID}, "", nil
}

func (f *fakeMailer) Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	f.drafted = true
	f.msg = msg
	return email.SendResult{ProviderDraftID: "draft1", ProviderThreadID: msg.ThreadID}, "", nil
}

func (f *fakeMailer) ApplyLabel(ctx context.Context, id, label string) error { return nil }

func TestMailerDraftModeDoesNotSend(t *testing.T) {
	ctx := context.Background()
	db := storeTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Safety.ReviewMode = "draft"
	cfg.Scanner.ProcessedLabel = ""
	req := store.NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "sender@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "send_pending"}
	if err := db.InsertRequestWithOutbox(ctx, req, "email.response.ready"); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertResponseAndQueueSend(ctx, store.NewLLMResponse{ID: "resp1", RequestID: "req1", Provider: "mock", APISurface: "mock", BaseURL: "", Model: "mock", PromptVersion: "v1", ResponseText: "answer"}); err != nil {
		t.Fatal(err)
	}
	fake := &fakeMailer{}
	w := NewMailerWorker(cfg, slog.Default(), db, fake, NewEventBus(1), 0, 0)
	if err := w.process(ctx, store.OutboxEvent{ID: 1, AggregateID: "req1", Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	if !fake.drafted || fake.sent {
		t.Fatalf("drafted=%v sent=%v", fake.drafted, fake.sent)
	}
	updated, err := db.GetRequest(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "drafted" {
		t.Fatalf("expected drafted status, got %s", updated.Status)
	}
}

func TestMailerStripsSubjectMatchTokenFromOutboundEmail(t *testing.T) {
	ctx := context.Background()
	db := storeTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Scanner.SubjectPrefix = "[emailgpt]"
	cfg.Safety.ReviewMode = "draft"
	cfg.Scanner.ProcessedLabel = ""
	req := store.NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "sender@example.com", Subject: "[emailgpt]: hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "send_pending"}
	if err := db.InsertRequestWithOutbox(ctx, req, "email.response.ready"); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertResponseAndQueueSend(ctx, store.NewLLMResponse{ID: "resp1", RequestID: "req1", Provider: "mock", APISurface: "mock", BaseURL: "", Model: "mock", PromptVersion: "v1", ResponseText: "answer [emailgpt] body"}); err != nil {
		t.Fatal(err)
	}
	fake := &fakeMailer{}
	w := NewMailerWorker(cfg, slog.Default(), db, fake, NewEventBus(1), 0, 0)
	if err := w.process(ctx, store.OutboxEvent{ID: 1, AggregateID: "req1", Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(fake.msg.Subject), "[emailgpt]") {
		t.Fatalf("match token leaked into subject: %q", fake.msg.Subject)
	}
	if strings.Contains(strings.ToLower(fake.msg.BodyText), "[emailgpt]") {
		t.Fatalf("match token leaked into body: %q", fake.msg.BodyText)
	}
	send, err := db.GetSendByRequestMode(ctx, "req1", "draft")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(send.Subject), "[emailgpt]") || strings.Contains(strings.ToLower(send.BodyText), "[emailgpt]") {
		t.Fatalf("match token leaked into persisted send: subject=%q body=%q", send.Subject, send.BodyText)
	}
}

func TestMailerDoesNotSendTerminalRequestAgain(t *testing.T) {
	ctx := context.Background()
	db := storeTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Safety.ReviewMode = "draft"
	req := store.NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "sender@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "drafted"}
	if err := db.InsertRequestWithOutbox(ctx, req, "email.response.ready"); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertResponseAndQueueSend(ctx, store.NewLLMResponse{ID: "resp1", RequestID: "req1", Provider: "mock", APISurface: "mock", BaseURL: "", Model: "mock", PromptVersion: "v1", ResponseText: "answer"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetRequestStatus(ctx, "req1", "drafted", ""); err != nil {
		t.Fatal(err)
	}
	fake := &fakeMailer{}
	w := NewMailerWorker(cfg, slog.Default(), db, fake, NewEventBus(1), 0, 0)
	if err := w.process(ctx, store.OutboxEvent{ID: 1, AggregateID: "req1", Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	if fake.drafted || fake.sent {
		t.Fatalf("terminal request should not be sent again: drafted=%v sent=%v", fake.drafted, fake.sent)
	}
}

func storeTestDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}
