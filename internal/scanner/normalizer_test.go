package scanner

import (
	"testing"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
)

func TestNormalizerHTMLFallback(t *testing.T) {
	n := NewNormalizer(app.DefaultConfig())
	msg, err := n.Normalize(email.Message{HTMLBody: "<html><body><p>Hello <b>world</b></p></body></html>"})
	if err != nil {
		t.Fatal(err)
	}
	if msg.TextBody != "Hello *world*" {
		t.Fatalf("unexpected body %q", msg.TextBody)
	}
}

func TestNormalizerStripsQuotedReply(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Safety.StripQuotedReplies = true
	n := NewNormalizer(cfg)
	msg, err := n.Normalize(email.Message{TextBody: "New request\n\nOn Tue, someone wrote:\n> old"})
	if err != nil {
		t.Fatal(err)
	}
	if msg.TextBody != "New request" {
		t.Fatalf("unexpected body %q", msg.TextBody)
	}
}
