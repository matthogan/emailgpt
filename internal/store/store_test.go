package store

import (
	"context"
	"testing"
	"time"
)

func testDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDuplicateProviderMessageIDRejected(t *testing.T) {
	db := testDB(t)
	req := NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "a@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "llm_pending"}
	if err := db.InsertRequestWithOutbox(context.Background(), req, "email.request.ingested"); err != nil {
		t.Fatal(err)
	}
	req.ID = "req2"
	if err := db.InsertRequestWithOutbox(context.Background(), req, "email.request.ingested"); err == nil {
		t.Fatal("expected duplicate provider message ID to be rejected")
	}
}

func TestRequestExistsByRFC822MessageID(t *testing.T) {
	db := testDB(t)
	req := NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", RFC822MessageID: "<same@example.com>", FromAddr: "a@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "llm_pending"}
	if err := db.InsertRequestWithOutbox(context.Background(), req, "email.request.ingested"); err != nil {
		t.Fatal(err)
	}
	exists, err := db.RequestExistsByRFC822MessageID(context.Background(), "gmail", "me@example.com", "<same@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("expected request to exist by RFC822 Message-ID")
	}
}

func TestListSenderRateStates(t *testing.T) {
	db := testDB(t)
	for _, req := range []NewEmailRequest{
		{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "A@Example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "llm_pending"},
		{ID: "req2", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m2", FromAddr: "a@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "llm_pending"},
		{ID: "req3", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m3", FromAddr: "b@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "ignored"},
	} {
		if req.Status == "ignored" {
			if err := db.InsertIgnoredRequest(context.Background(), req, "test ignored"); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := db.InsertRequestWithOutbox(context.Background(), req, "email.request.ingested"); err != nil {
			t.Fatal(err)
		}
	}
	states, err := db.ListSenderRateStates(context.Background(), time.Now().Add(-time.Hour), time.Now().AddDate(0, -1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].FromAddr != "a@example.com" || states[0].HourCount != 2 || states[0].MonthCount != 2 {
		t.Fatalf("unexpected states: %+v", states)
	}
	count, err := db.CountAcceptedRequestsBySenderSince(context.Background(), "A@EXAMPLE.COM", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("expected case-insensitive count of 2, got %d", count)
	}
}

func TestOutboxLeaseClaimAndRetry(t *testing.T) {
	db := testDB(t)
	if err := db.InsertOutboxEvent(context.Background(), "email.request.ingested", "email_request", "req1", ""); err != nil {
		t.Fatal(err)
	}
	events, err := db.ClaimOutbox(context.Background(), "worker1", 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Status != "leased" || events[0].Attempts != 1 {
		t.Fatalf("unexpected leased events: %+v", events)
	}
	again, err := db.ClaimOutbox(context.Background(), "worker2", 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatal("leased event should not be claimed again")
	}
	if err := db.FailOutbox(context.Background(), events[0].ID, "temporary", 5, time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	retry, err := db.ClaimOutbox(context.Background(), "worker2", 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(retry) != 1 || retry[0].Attempts != 2 {
		t.Fatalf("expected retry claim, got %+v", retry)
	}
}

func TestRetryRequestRejectsAmbiguousSend(t *testing.T) {
	db := testDB(t)
	req := NewEmailRequest{ID: "req1", Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1", FromAddr: "a@example.com", Subject: "[emailgpt] hi", SubjectPrefix: "[emailgpt]", NormalizedBody: "hi", Status: "send_ambiguous"}
	if err := db.InsertRequestWithOutbox(context.Background(), req, "email.response.ready"); err != nil {
		t.Fatal(err)
	}
	if err := db.RetryRequest(context.Background(), "req1"); err == nil {
		t.Fatal("expected ambiguous send retry to be rejected")
	}
}
