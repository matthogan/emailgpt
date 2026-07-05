package gmail

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/safety"
)

func TestBuildReplyThreadingHeaders(t *testing.T) {
	raw, err := BuildReply(email.OutboundMessage{
		ToAddr: "sender@example.com", Subject: "[emailgpt] hello", BodyText: "answer",
		InReplyTo: "<orig@example.com>", References: "<older@example.com>", MessageID: "<orig@example.com>",
		OutboundMessageID: "<emailgpt-send@example.com>", RequestID: "req1", SendID: "send1",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"To: sender@example.com\r\n",
		"Subject: Re: [emailgpt] hello\r\n",
		"Message-ID: <emailgpt-send@example.com>\r\n",
		"Auto-Submitted: auto-replied\r\n",
		"X-Auto-Response-Suppress: All\r\n",
		"X-EmailGPT-Request-ID: req1\r\n",
		"X-EmailGPT-Send-ID: send1\r\n",
		"X-EmailGPT-Request-Message-ID: <orig@example.com>\r\n",
		"In-Reply-To: <orig@example.com>\r\n",
		"References: <older@example.com> <orig@example.com>\r\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
}

func TestDecodeRawMessageAcceptsPaddedAndWhitespace(t *testing.T) {
	want := []byte("From: sender@example.com\r\nSubject: test\r\n\r\nbody")
	encoded := base64.URLEncoding.EncodeToString(want)
	withWhitespace := encoded[:8] + "\n" + encoded[8:]
	got, err := DecodeRawMessage(withWhitespace)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("decoded mismatch: got %q want %q", got, want)
	}
}

func TestBuildReplyWithSanitizedSubjectDoesNotLeakMatchToken(t *testing.T) {
	subject := safety.ResponseSubject("[emailgpt]: hello", "[emailgpt]")
	raw, err := BuildReply(email.OutboundMessage{
		ToAddr: "sender@example.com", Subject: subject, BodyText: "answer",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(string(raw))
	if strings.Contains(text, "[emailgpt]") {
		t.Fatalf("match token leaked into raw MIME response:\n%s", string(raw))
	}
	if !strings.Contains(string(raw), "Subject: Re: hello\r\n") {
		t.Fatalf("unexpected subject header:\n%s", string(raw))
	}
}
