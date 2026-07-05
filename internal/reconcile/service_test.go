package reconcile

import (
	"context"
	"testing"

	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/store"
)

type fakeProvider struct {
	evidence email.ReconcileEvidence
	query    email.ReconcileQuery
}

func (f *fakeProvider) ReconcileOutbound(ctx context.Context, query email.ReconcileQuery) (email.ReconcileEvidence, error) {
	f.query = query
	return f.evidence, nil
}

func TestReconcileRequestMarksFoundSent(t *testing.T) {
	ctx := context.Background()
	db := reconcileTestDB(t)
	insertAmbiguousSend(t, db, "send")
	provider := &fakeProvider{evidence: email.ReconcileEvidence{
		Found: true, Status: "sent", ProviderMessageID: "gmail-msg", ProviderThreadID: "thread1",
	}}

	result, err := New(db, provider).ReconcileRequest(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Found || result.Status != "sent" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if provider.query.OutboundMessageID != "<emailgpt-send1@local.emailgpt>" || provider.query.EmailGPTSendHeader != "send1" {
		t.Fatalf("unexpected reconcile query: %+v", provider.query)
	}
	req, err := db.GetRequest(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if req.Status != "sent" {
		t.Fatalf("expected request sent, got %s", req.Status)
	}
	send, err := db.GetLatestSendByRequestID(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if send.Status != "sent" || send.ProviderMessageID.String != "gmail-msg" || send.ReconciliationStatus.String != "found_sent" {
		t.Fatalf("unexpected send after reconcile: %+v", send)
	}
}

func TestReconcileRequestLeavesNotFoundAmbiguous(t *testing.T) {
	ctx := context.Background()
	db := reconcileTestDB(t)
	insertAmbiguousSend(t, db, "draft")

	result, err := New(db, &fakeProvider{}).ReconcileRequest(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Found || result.Status != "send_ambiguous" {
		t.Fatalf("unexpected result: %+v", result)
	}
	req, err := db.GetRequest(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if req.Status != "send_ambiguous" {
		t.Fatalf("expected request to remain ambiguous, got %s", req.Status)
	}
	send, err := db.GetLatestSendByRequestID(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if send.Status != "ambiguous" || send.ReconciliationStatus.String != "not_found" {
		t.Fatalf("unexpected send after not-found reconcile: %+v", send)
	}
}

func insertAmbiguousSend(t *testing.T, db *store.DB, mode string) {
	t.Helper()
	ctx := context.Background()
	req := store.NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "a@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "send_pending"}
	if err := db.InsertRequestWithOutbox(ctx, req, "email.response.ready"); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertResponseAndQueueSend(ctx, store.NewLLMResponse{ID: "resp1", RequestID: "req1", Provider: "mock", APISurface: "mock", BaseURL: "", Model: "mock", PromptVersion: "v1", ResponseText: "answer"}); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateSend(ctx, store.NewEmailSend{
		ID: "send1", RequestID: "req1", ResponseID: "resp1", Provider: "gmail", Mode: mode,
		ToAddr: "a@example.com", Subject: "Re: hi", BodyText: "answer", IdempotencyKey: "key1",
		OutboundMessageID: "<emailgpt-send1@local.emailgpt>", EmailGPTRequestHeader: "req1", EmailGPTSendHeader: "send1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkSendFailed(ctx, "send1", "req1", "ambiguous", "needs reconciliation"); err != nil {
		t.Fatal(err)
	}
}

func reconcileTestDB(t *testing.T) *store.DB {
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
