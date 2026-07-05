package safety

import (
	"testing"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
)

func TestSubjectHasPrefixCaseModes(t *testing.T) {
	if !SubjectHasPrefix("[emailgpt] hello", "[EmailGPT]", false) {
		t.Fatal("expected case-insensitive prefix match")
	}
	if SubjectHasPrefix("[emailgpt] hello", "[EmailGPT]", true) {
		t.Fatal("expected exact-case mismatch")
	}
}

func TestEvaluateSenderRejectsAutoBulkListAndBlocked(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Scanner.Mailbox = "me@example.com"
	cfg.Safety.BlockedSenders = []string{"bad@example.com"}
	cases := []struct {
		name string
		msg  email.Message
	}{
		{"blocked", email.Message{FromAddr: "bad@example.com"}},
		{"auto", email.Message{FromAddr: "ok@example.com", Headers: map[string]string{"Auto-Submitted": "auto-replied"}}},
		{"bulk", email.Message{FromAddr: "ok@example.com", Headers: map[string]string{"Precedence": "bulk"}}},
		{"list", email.Message{FromAddr: "ok@example.com", Headers: map[string]string{"List-ID": "list.example.com"}}},
		{"self", email.Message{FromAddr: "me@example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if EvaluateSender(cfg, tc.msg).Allowed {
				t.Fatalf("expected rejection for %s", tc.name)
			}
		})
	}
}

func TestEvaluateSenderAllowlist(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Safety.AllowedSenders = []string{"*@example.com"}
	if !EvaluateSender(cfg, email.Message{FromAddr: "Person@Example.com"}).Allowed {
		t.Fatal("expected allowlisted domain")
	}
	if EvaluateSender(cfg, email.Message{FromAddr: "person@other.com"}).Allowed {
		t.Fatal("expected non-allowlisted sender rejection")
	}
}

func TestEvaluateSenderExactAllowlistIsCaseInsensitive(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Safety.AllowedSenders = []string{"Person@Example.com"}
	if !EvaluateSender(cfg, email.Message{FromAddr: "person@example.com"}).Allowed {
		t.Fatal("expected exact allowlist match to be case-insensitive")
	}
}
