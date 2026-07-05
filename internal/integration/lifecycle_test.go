package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/providers/llm"
	"github.com/matthogan/emailgpt/internal/scanner"
	"github.com/matthogan/emailgpt/internal/store"
	"github.com/matthogan/emailgpt/internal/worker"
)

type fakeMailbox struct {
	mu     sync.Mutex
	ids    []string
	msgs   map[string]email.Message
	labels []labelApplication
	drafts []email.OutboundMessage
	sends  []email.OutboundMessage
	onSend func()
}

type labelApplication struct {
	id    string
	label string
}

func (f *fakeMailbox) ListMessageIDs(ctx context.Context, query string, limit int) ([]string, error) {
	if limit > 0 && len(f.ids) > limit {
		return append([]string(nil), f.ids[:limit]...), nil
	}
	return append([]string(nil), f.ids...), nil
}

func (f *fakeMailbox) GetMessage(ctx context.Context, id string) (email.Message, error) {
	msg, ok := f.msgs[id]
	if !ok {
		return email.Message{}, errors.New("message not found")
	}
	return msg, nil
}

func (f *fakeMailbox) ApplyLabel(ctx context.Context, id, label string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.labels = append(f.labels, labelApplication{id: id, label: label})
	return nil
}

func (f *fakeMailbox) Send(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	if f.onSend != nil {
		f.onSend()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sends = append(f.sends, msg)
	return email.SendResult{ProviderMessageID: "sent-" + msg.SendID, ProviderThreadID: msg.ThreadID}, "", nil
}

func (f *fakeMailbox) Draft(ctx context.Context, msg email.OutboundMessage) (email.SendResult, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drafts = append(f.drafts, msg)
	return email.SendResult{ProviderDraftID: "draft-" + msg.SendID, ProviderMessageID: "draft-msg-" + msg.SendID, ProviderThreadID: msg.ThreadID}, "", nil
}

func (f *fakeMailbox) draftCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.drafts)
}

func (f *fakeMailbox) sendCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sends)
}

type fakeLLM struct {
	mu    sync.Mutex
	text  string
	err   error
	calls int
}

func (f *fakeLLM) Generate(ctx context.Context, req llm.GenerateRequest) (*llm.GenerateResponse, error) {
	f.mu.Lock()
	f.calls++
	err := f.err
	text := f.text
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &llm.GenerateResponse{Provider: "fake", Model: req.Model, OutputText: text}, nil
}

func (f *fakeLLM) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func TestHappyPathDraftLifecycle(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	db := testDB(t, "")
	mailbox := &fakeMailbox{
		ids: []string{"m1"},
		msgs: map[string]email.Message{
			"m1": testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
		},
	}
	model := &fakeLLM{text: "Draft response"}
	stop := startWorkers(t, cfg, db, mailbox, model)
	defer stop()

	sc := scanner.New(cfg, discardLogger(), db, mailbox, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}

	req := waitForRequestStatus(t, db, "drafted")
	if model.callCount() != 1 {
		t.Fatalf("expected one LLM call, got %d", model.callCount())
	}
	if mailbox.draftCount() != 1 || mailbox.sendCount() != 0 {
		t.Fatalf("expected one draft and no sends, drafts=%d sends=%d", mailbox.draftCount(), mailbox.sendCount())
	}
	send, err := db.GetSendByRequestMode(ctx, req.ID, "draft")
	if err != nil {
		t.Fatal(err)
	}
	if send.Status != "drafted" || !send.OutboundMessageID.Valid || !send.EmailGPTSendHeader.Valid {
		t.Fatalf("unexpected send row: %+v", send)
	}
}

func TestDuplicateProviderMessageOnlyProcessesOnce(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	db := testDB(t, "")
	mailbox := &fakeMailbox{
		ids: []string{"m1"},
		msgs: map[string]email.Message{
			"m1": testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
		},
	}
	model := &fakeLLM{text: "Draft response"}
	stop := startWorkers(t, cfg, db, mailbox, model)
	defer stop()
	sc := scanner.New(cfg, discardLogger(), db, mailbox, nil)

	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	waitForRequestStatus(t, db, "drafted")
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}

	if got := countRows(t, db, "email_requests"); got != 1 {
		t.Fatalf("expected one request, got %d", got)
	}
	if got := countRows(t, db, "llm_responses"); got != 1 {
		t.Fatalf("expected one response, got %d", got)
	}
	if got := countRows(t, db, "email_sends"); got != 1 {
		t.Fatalf("expected one send row, got %d", got)
	}
	if model.callCount() != 1 || mailbox.draftCount() != 1 {
		t.Fatalf("expected one LLM call and draft, calls=%d drafts=%d", model.callCount(), mailbox.draftCount())
	}
}

func TestRFC822DuplicateProviderMessagesOnlyAcceptOnce(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	db := testDB(t, "")
	mailbox := &fakeMailbox{
		ids: []string{"m1", "m2"},
		msgs: map[string]email.Message{
			"m1": testMessage("m1", "sender@example.com", "[emailgpt] hello", "<same@example.com>", nil),
			"m2": testMessage("m2", "sender@example.com", "[emailgpt] hello again", "<same@example.com>", nil),
		},
	}

	sc := scanner.New(cfg, discardLogger(), db, mailbox, nil)
	if err := sc.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}

	if got := countRows(t, db, "email_requests"); got != 1 {
		t.Fatalf("expected one accepted request, got %d", got)
	}
}

func TestSenderPolicyIntegration(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name          string
		cfg           app.Config
		msg           email.Message
		wantStatus    string
		wantLastError string
	}{
		{
			name:          "blocked",
			cfg:           withSafety(testConfig(), func(c *app.Config) { c.Safety.BlockedSenders = []string{"bad@example.com"} }),
			msg:           testMessage("m1", "bad@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
			wantStatus:    "ignored",
			wantLastError: "blocked sender",
		},
		{
			name:          "non allowlisted",
			cfg:           withSafety(testConfig(), func(c *app.Config) { c.Safety.AllowedSenders = []string{"allowed@example.com"} }),
			msg:           testMessage("m1", "unknown@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
			wantStatus:    "ignored",
			wantLastError: "sender not allowlisted",
		},
		{
			name:       "allowlisted case insensitive",
			cfg:        withSafety(testConfig(), func(c *app.Config) { c.Safety.AllowedSenders = []string{"Allowed@Example.com"} }),
			msg:        testMessage("m1", "allowed@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
			wantStatus: "llm_pending",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t, "")
			mailbox := &fakeMailbox{ids: []string{"m1"}, msgs: map[string]email.Message{"m1": tc.msg}}
			if err := scanner.New(tc.cfg, discardLogger(), db, mailbox, nil).ScanOnce(ctx); err != nil {
				t.Fatal(err)
			}
			req := waitForRequestStatus(t, db, tc.wantStatus)
			if tc.wantLastError != "" && (!req.LastError.Valid || req.LastError.String != tc.wantLastError) {
				t.Fatalf("expected last error %q, got %+v", tc.wantLastError, req.LastError)
			}
		})
	}
}

func TestAutoAndListMailIgnored(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		msg  email.Message
	}{
		{"auto submitted", testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", map[string]string{"Auto-Submitted": "auto-replied"})},
		{"list mail", testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", map[string]string{"List-ID": "list.example.com"})},
		{"bulk mail", testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", map[string]string{"Precedence": "bulk"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t, "")
			mailbox := &fakeMailbox{ids: []string{"m1"}, msgs: map[string]email.Message{"m1": tc.msg}}
			if err := scanner.New(testConfig(), discardLogger(), db, mailbox, nil).ScanOnce(ctx); err != nil {
				t.Fatal(err)
			}
			waitForRequestStatus(t, db, "ignored")
			if got := countRows(t, db, "outbox_events"); got != 0 {
				t.Fatalf("ignored mail should not queue work, got %d outbox rows", got)
			}
		})
	}
}

func TestLLMFailureQueuesGenericErrorDraft(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	db := testDB(t, "")
	mailbox := &fakeMailbox{
		ids: []string{"m1"},
		msgs: map[string]email.Message{
			"m1": testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
		},
	}
	model := &fakeLLM{err: errors.New("temporary LLM failure")}
	stop := startWorkers(t, cfg, db, mailbox, model)
	defer stop()

	if err := scanner.New(cfg, discardLogger(), db, mailbox, nil).ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	req := waitForRequestStatus(t, db, "drafted")
	resp, err := db.GetLatestResponse(ctx, req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Provider != "emailgpt" || resp.FinishReason.String != "error_fallback" {
		t.Fatalf("expected generic error response, got %+v", resp)
	}
	if mailbox.draftCount() != 1 {
		t.Fatalf("expected generic error draft, got %d", mailbox.draftCount())
	}
}

func TestAcceptedSendCrashCanBeMarkedAmbiguousAndNotBlindlyRetried(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	cfg.Safety.ReviewMode = "send"
	dbPath := filepath.Join(t.TempDir(), "emailgpt.db")
	db := testDB(t, dbPath)
	mailbox := &fakeMailbox{
		ids: []string{"m1"},
		msgs: map[string]email.Message{
			"m1": testMessage("m1", "sender@example.com", "[emailgpt] hello", "<m1@example.com>", nil),
		},
	}
	model := &fakeLLM{text: "Send response"}
	mailbox.onSend = func() {
		_ = db.Close()
	}
	stop := startWorkers(t, cfg, db, mailbox, model)

	if err := scanner.New(cfg, discardLogger(), db, mailbox, nil).ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, func() bool { return mailbox.sendCount() == 1 })
	stop()

	reopened, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if err := reopened.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.MarkStaleSendingAmbiguous(ctx, time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	req := waitForRequestStatus(t, reopened, "send_ambiguous")
	if err := reopened.RetryRequest(ctx, req.ID); err == nil {
		t.Fatal("expected ambiguous send retry to be rejected")
	}
}

func startWorkers(t *testing.T, cfg app.Config, db *store.DB, mailbox *fakeMailbox, model *fakeLLM) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	bus := worker.NewEventBus(20)
	var wg sync.WaitGroup
	start := func(fn func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = fn(ctx)
		}()
	}
	start(worker.NewDispatcher(discardLogger(), db, bus, "test", 5*time.Millisecond, time.Minute).Run)
	start(worker.NewLLMWorker(cfg, discardLogger(), db, model, bus, time.Millisecond, 10*time.Millisecond).Run)
	start(worker.NewMailerWorker(cfg, discardLogger(), db, mailbox, bus, time.Millisecond, 10*time.Millisecond).Run)
	return func() {
		cancel()
		wg.Wait()
	}
}

func testConfig() app.Config {
	cfg := app.DefaultConfig()
	cfg.Scanner.Provider = "gmail"
	cfg.Scanner.Mailbox = "me@example.com"
	cfg.Scanner.UserID = "me"
	cfg.Scanner.SubjectPrefix = "[emailgpt]"
	cfg.Scanner.MaxMessagesPerScan = 25
	cfg.Scanner.ReceivedLabel = "emailgpt/received"
	cfg.Scanner.IgnoredLabel = "emailgpt/ignored"
	cfg.Scanner.ProcessedLabel = ""
	cfg.Safety.ReviewMode = "draft"
	cfg.Safety.ReplyAddressPolicy = "from_only"
	cfg.LLM.Model = "fake"
	cfg.LLM.APISurface = "responses"
	cfg.LLM.PromptVersion = "test-v1"
	return cfg
}

func withSafety(cfg app.Config, fn func(*app.Config)) app.Config {
	fn(&cfg)
	return cfg
}

func testMessage(id, from, subject, rfc822 string, headers map[string]string) email.Message {
	if headers == nil {
		headers = map[string]string{}
	}
	return email.Message{
		Provider: "gmail", Mailbox: "me@example.com", ProviderMessageID: id, ProviderThreadID: "thread-" + id,
		RFC822MessageID: rfc822, FromAddr: from, ToAddr: "me@example.com", Subject: subject,
		TextBody: "Please help with this request.", Headers: headers, ReceivedAt: time.Now().UTC(),
	}
}

func testDB(t *testing.T, path string) *store.DB {
	t.Helper()
	if path == "" {
		path = ":memory:"
	} else if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}

func waitForRequestStatus(t *testing.T, db *store.DB, status string) store.EmailRequest {
	t.Helper()
	var req store.EmailRequest
	waitForCondition(t, func() bool {
		reqs, err := db.ListRequestsByStatus(context.Background(), status, 10)
		if err != nil || len(reqs) == 0 {
			return false
		}
		req = reqs[0]
		return true
	})
	return req
}

func waitForCondition(t *testing.T, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func countRows(t *testing.T, db *store.DB, table string) int {
	t.Helper()
	query := ""
	switch table {
	case "email_requests":
		query = "SELECT COUNT(*) FROM email_requests"
	case "llm_responses":
		query = "SELECT COUNT(*) FROM llm_responses"
	case "email_sends":
		query = "SELECT COUNT(*) FROM email_sends"
	case "outbox_events":
		query = "SELECT COUNT(*) FROM outbox_events"
	default:
		t.Fatalf("unsupported table %q", table)
	}
	var count int
	if err := db.SQL().QueryRowContext(context.Background(), query).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}
