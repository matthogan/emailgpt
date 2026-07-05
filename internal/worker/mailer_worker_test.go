package worker

import (
	"context"
	"errors"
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
	before  func()
}

func (f *fakeMailer) Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	if f.before != nil {
		f.before()
	}
	f.sent = true
	f.msg = msg
	return email.SendResult{ProviderMessageID: "sent1", ProviderThreadID: msg.ThreadID}, "", nil
}

func (f *fakeMailer) Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	if f.before != nil {
		f.before()
	}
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

func TestMailerPersistsOutboundIdentifiersBeforeProviderCall(t *testing.T) {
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
	fake := &fakeMailer{before: func() {
		send, err := db.GetSendByRequestMode(ctx, "req1", "draft")
		if err != nil {
			t.Fatal(err)
		}
		if !send.OutboundMessageID.Valid || send.OutboundMessageID.String == "" {
			t.Fatalf("outbound message ID not persisted before provider call: %+v", send)
		}
		if send.EmailGPTRequestHeader.String != "req1" || send.EmailGPTSendHeader.String != send.ID {
			t.Fatalf("unexpected reconciliation headers: request=%q send=%q id=%q", send.EmailGPTRequestHeader.String, send.EmailGPTSendHeader.String, send.ID)
		}
	}}
	w := NewMailerWorker(cfg, slog.Default(), db, fake, NewEventBus(1), 0, 0)
	if err := w.process(ctx, store.OutboxEvent{ID: 1, AggregateID: "req1", Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	if fake.msg.OutboundMessageID == "" || fake.msg.RequestID != "req1" || fake.msg.SendID == "" {
		t.Fatalf("outbound identifiers not passed to provider: %+v", fake.msg)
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

func TestMailerDoesNotRetryExistingAmbiguousSend(t *testing.T) {
	ctx := context.Background()
	db := storeTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Safety.ReviewMode = "send"
	req := store.NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "sender@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "send_pending"}
	if err := db.InsertRequestWithOutbox(ctx, req, "email.response.ready"); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertResponseAndQueueSend(ctx, store.NewLLMResponse{ID: "resp1", RequestID: "req1", Provider: "mock", APISurface: "mock", BaseURL: "", Model: "mock", PromptVersion: "v1", ResponseText: "answer"}); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateSend(ctx, store.NewEmailSend{
		ID: "send1", RequestID: "req1", ResponseID: "resp1", Provider: "gmail", Mode: "send",
		ToAddr: "sender@example.com", Subject: "Re: hi", BodyText: "answer", IdempotencyKey: "key1",
		OutboundMessageID: "<emailgpt-send1@local.emailgpt>", EmailGPTRequestHeader: "req1", EmailGPTSendHeader: "send1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkSendFailed(ctx, "send1", "req1", "ambiguous", "needs reconciliation"); err != nil {
		t.Fatal(err)
	}
	fake := &fakeMailer{}
	w := NewMailerWorker(cfg, slog.Default(), db, fake, NewEventBus(1), 0, 0)
	err := w.process(ctx, store.OutboxEvent{ID: 1, AggregateID: "req1", Attempts: 1})
	if !errors.Is(err, ErrSendAmbiguousRequiresReview) {
		t.Fatalf("expected ambiguous review error, got %v", err)
	}
	if fake.sent || fake.drafted {
		t.Fatalf("ambiguous send should not be retried: sent=%v drafted=%v", fake.sent, fake.drafted)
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
