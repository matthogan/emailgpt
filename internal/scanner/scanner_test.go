package scanner

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/store"
)

type fakeMailProvider struct {
	ids       []string
	msg       email.Message
	getErr    error
	getCalls  int
	labels    []appliedLabel
	listCalls int
	queries   []string
}

type appliedLabel struct {
	id    string
	label string
}

func (f *fakeMailProvider) ListMessageIDs(ctx context.Context, query string, limit int) ([]string, error) {
	f.listCalls++
	f.queries = append(f.queries, query)
	return f.ids, nil
}

func (f *fakeMailProvider) GetMessage(ctx context.Context, id string) (email.Message, error) {
	f.getCalls++
	if f.getErr != nil {
		return email.Message{}, f.getErr
	}
	return f.msg, nil
}

func (f *fakeMailProvider) ApplyLabel(ctx context.Context, id, label string) error {
	f.labels = append(f.labels, appliedLabel{id: id, label: label})
	return nil
}

type fakeHistoryProvider struct {
	*fakeMailProvider
	currentHistoryID string
	historySync      email.HistorySync
	historyErr       error
	historyCalls     int
	currentCalls     int
}

func (f *fakeHistoryProvider) CurrentHistoryID(ctx context.Context) (string, error) {
	f.currentCalls++
	return f.currentHistoryID, nil
}

func (f *fakeHistoryProvider) ListHistoryMessageIDs(ctx context.Context, historyID string, pageSize int) (email.HistorySync, error) {
	f.historyCalls++
	if f.historyErr != nil {
		return email.HistorySync{}, f.historyErr
	}
	return f.historySync, nil
}

func TestBuildQueryExcludesTerminalAndIngestLabels(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Scanner.QueryExtra = "in:inbox newer_than:30d"
	cfg.Scanner.OnlyUnread = true
	cfg.Scanner.SubjectPrefix = `[emailgpt]`
	sc := New(cfg, slog.Default(), nil, nil, nil)

	got := sc.BuildQuery()
	want := `in:inbox newer_than:30d subject:"[emailgpt]" is:unread -label:emailgpt-received -label:emailgpt-ignored -label:emailgpt-processed -label:emailgpt-error`
	if got != want {
		t.Fatalf("query mismatch\ngot:  %s\nwant: %s", got, want)
	}
}

func TestScannerBootstrapsHistoryStateWithBoundedSearch(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Scanner.Mailbox = "me@example.com"
	base := &fakeMailProvider{
		ids: []string{"m1"},
		msg: email.Message{
			Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1",
			FromAddr: "sender@example.com", Subject: "[emailgpt] hello", TextBody: "hello",
		},
	}
	provider := &fakeHistoryProvider{fakeMailProvider: base, currentHistoryID: "100"}

	sc := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), db, provider, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if provider.currentCalls != 1 || provider.historyCalls != 0 || provider.listCalls != 1 {
		t.Fatalf("expected bootstrap search, current=%d history=%d list=%d", provider.currentCalls, provider.historyCalls, provider.listCalls)
	}
	state, err := db.GetScannerState(ctx, "gmail", "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !state.LastHistoryID.Valid || state.LastHistoryID.String != "100" {
		t.Fatalf("expected history checkpoint 100, got %+v", state.LastHistoryID)
	}
}

func TestScannerUsesHistoryAfterBootstrap(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Scanner.Mailbox = "me@example.com"
	if err := db.UpsertScannerSuccess(ctx, "gmail", "me@example.com", "100"); err != nil {
		t.Fatal(err)
	}
	base := &fakeMailProvider{
		msg: email.Message{
			Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m2",
			FromAddr: "sender@example.com", Subject: "[emailgpt] hello", TextBody: "hello",
		},
	}
	provider := &fakeHistoryProvider{
		fakeMailProvider: base,
		historySync:      email.HistorySync{MessageIDs: []string{"m2"}, HistoryID: "120"},
	}

	sc := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), db, provider, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if provider.historyCalls != 1 || provider.listCalls != 0 {
		t.Fatalf("expected history scan only, history=%d list=%d", provider.historyCalls, provider.listCalls)
	}
	state, err := db.GetScannerState(ctx, "gmail", "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !state.LastHistoryID.Valid || state.LastHistoryID.String != "120" {
		t.Fatalf("expected history checkpoint 120, got %+v", state.LastHistoryID)
	}
}

func TestScannerFallsBackToBootstrapWhenHistoryExpired(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Scanner.Mailbox = "me@example.com"
	if err := db.UpsertScannerSuccess(ctx, "gmail", "me@example.com", "100"); err != nil {
		t.Fatal(err)
	}
	base := &fakeMailProvider{
		ids: []string{"m3"},
		msg: email.Message{
			Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m3",
			FromAddr: "sender@example.com", Subject: "[emailgpt] hello", TextBody: "hello",
		},
	}
	provider := &fakeHistoryProvider{fakeMailProvider: base, currentHistoryID: "200", historyErr: email.ErrHistoryExpired}

	sc := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), db, provider, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if provider.historyCalls != 1 || provider.currentCalls != 1 || provider.listCalls != 1 {
		t.Fatalf("expected history expiry fallback, history=%d current=%d list=%d", provider.historyCalls, provider.currentCalls, provider.listCalls)
	}
	state, err := db.GetScannerState(ctx, "gmail", "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !state.LastHistoryID.Valid || state.LastHistoryID.String != "200" {
		t.Fatalf("expected fallback checkpoint 200, got %+v", state.LastHistoryID)
	}
}

func TestScannerDoesNotAdvanceHistoryOnFetchFailure(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Scanner.Mailbox = "me@example.com"
	if err := db.UpsertScannerSuccess(ctx, "gmail", "me@example.com", "100"); err != nil {
		t.Fatal(err)
	}
	provider := &fakeHistoryProvider{
		fakeMailProvider: &fakeMailProvider{getErr: errors.New("fetch failed")},
		historySync:      email.HistorySync{MessageIDs: []string{"m4"}, HistoryID: "120"},
	}

	sc := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), db, provider, nil)
	if err := sc.ScanOnce(ctx); err == nil {
		t.Fatal("expected scan error")
	}
	state, err := db.GetScannerState(ctx, "gmail", "me@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !state.LastHistoryID.Valid || state.LastHistoryID.String != "100" {
		t.Fatalf("expected history checkpoint to remain 100, got %+v", state.LastHistoryID)
	}
	if !state.LastError.Valid {
		t.Fatalf("expected scanner error to be persisted, got %+v", state)
	}
}

func TestScannerPersistsIgnoredPolicyDecision(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.Scanner.Mailbox = "me@example.com"
	cfg.Scanner.SubjectPrefix = "[emailgpt]"
	provider := &fakeMailProvider{
		ids: []string{"m1"},
		msg: email.Message{
			Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: "m1",
			FromAddr: "me@example.com", Subject: "[emailgpt] self", TextBody: "hello",
		},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sc := New(cfg, log, db, provider, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if provider.getCalls != 1 {
		t.Fatalf("expected ignored message to be fetched once, got %d", provider.getCalls)
	}
	reqs, err := db.ListRequestsByStatus(ctx, "ignored", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 || reqs[0].LastError.String != "self sent" {
		t.Fatalf("expected one ignored self-sent request, got %+v", reqs)
	}
	if !slices.Contains(provider.labels, appliedLabel{id: "m1", label: "emailgpt/ignored"}) {
		t.Fatalf("expected ignored label to be applied, got %+v", provider.labels)
	}
}

func TestRateLimitAllowedTotalRequestsPerHour(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.RateLimits.TotalRequestsPerHour = 1
	cfg.RateLimits.PerSenderRequestsPerHour = 0
	cfg.RateLimits.PerSenderRequestsPerMonth = 0
	insertAcceptedRequest(t, db, "req1", "m1", "one@example.com")
	sc := New(cfg, slog.Default(), db, &fakeMailProvider{}, nil)

	allowed, reason, err := sc.rateLimitAllowed(ctx, "two@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if allowed || reason != "rate limit exceeded: total requests per hour (1)" {
		t.Fatalf("expected total hourly limit, allowed=%v reason=%q", allowed, reason)
	}
}

func TestRateLimitAllowedPerSenderRequestsPerHour(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.RateLimits.TotalRequestsPerHour = 0
	cfg.RateLimits.PerSenderRequestsPerHour = 1
	cfg.RateLimits.PerSenderRequestsPerMonth = 0
	insertAcceptedRequest(t, db, "req1", "m1", "sender@example.com")
	sc := New(cfg, slog.Default(), db, &fakeMailProvider{}, nil)

	allowed, reason, err := sc.rateLimitAllowed(ctx, "sender@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if allowed || reason != "rate limit exceeded: sender requests per hour (1)" {
		t.Fatalf("expected sender hourly limit, allowed=%v reason=%q", allowed, reason)
	}
}

func TestRateLimitAllowedPerSenderRequestsPerMonth(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.RateLimits.TotalRequestsPerHour = 0
	cfg.RateLimits.PerSenderRequestsPerHour = 0
	cfg.RateLimits.PerSenderRequestsPerMonth = 1
	insertAcceptedRequest(t, db, "req1", "m1", "sender@example.com")
	sc := New(cfg, slog.Default(), db, &fakeMailProvider{}, nil)

	allowed, reason, err := sc.rateLimitAllowed(ctx, "sender@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if allowed || reason != "rate limit exceeded: sender requests per month (1)" {
		t.Fatalf("expected sender monthly limit, allowed=%v reason=%q", allowed, reason)
	}
}

func TestScannerPersistsRateLimitedRequestAsIgnored(t *testing.T) {
	ctx := context.Background()
	db := scannerTestDB(t)
	cfg := app.DefaultConfig()
	cfg.RateLimits.TotalRequestsPerHour = 1
	cfg.RateLimits.PerSenderRequestsPerHour = 0
	cfg.RateLimits.PerSenderRequestsPerMonth = 0
	insertAcceptedRequest(t, db, "req1", "m1", "one@example.com")
	provider := &fakeMailProvider{
		ids: []string{"m2"},
		msg: email.Message{
			Provider: "gmail", Mailbox: "", ProviderMessageID: "m2",
			FromAddr: "two@example.com", Subject: "[emailgpt] second", TextBody: "hello",
		},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sc := New(cfg, log, db, provider, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	reqs, err := db.ListRequestsByStatus(ctx, "ignored", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 || reqs[0].LastError.String != "rate limit exceeded: total requests per hour (1)" {
		t.Fatalf("expected one rate-limited ignored request, got %+v", reqs)
	}
	if !slices.Contains(provider.labels, appliedLabel{id: "m2", label: "emailgpt/ignored"}) {
		t.Fatalf("expected ignored label to be applied, got %+v", provider.labels)
	}
}

func insertAcceptedRequest(t *testing.T, db *store.DB, id, providerMessageID, from string) {
	t.Helper()
	err := db.InsertRequestWithOutbox(context.Background(), store.NewEmailRequest{
		ID: id, Provider: "gmail", Mailbox: "", ProviderMessageID: providerMessageID,
		FromAddr: from, Subject: "[emailgpt] test", SubjectPrefix: "[emailgpt]",
		NormalizedBody: "hello", Status: "llm_pending",
	}, "email.request.ingested")
	if err != nil {
		t.Fatal(err)
	}
}

func scannerTestDB(t *testing.T) *store.DB {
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
