package gmail

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jhillyerd/enmime"

	"github.com/matthogan/emailgpt/internal/providers/email"
	"github.com/matthogan/emailgpt/internal/safety"
)

func ParseRawMessage(raw []byte, provider, mailbox, providerMessageID, threadID, snippet string, internalDate int64, rawPayload []byte) (email.Message, error) {
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		return email.Message{}, err
	}
	fromAddr, fromName, _ := safety.NormalizeAddr(env.GetHeader("From"))
	replyTo, _, _ := safety.NormalizeAddr(env.GetHeader("Reply-To"))
	toAddr, _, _ := safety.NormalizeAddr(env.GetHeader("To"))
	msg := email.Message{
		Provider: provider, Mailbox: mailbox, ProviderMessageID: providerMessageID, ProviderThreadID: threadID,
		RFC822MessageID: strings.TrimSpace(env.GetHeader("Message-ID")),
		FromAddr:        fromAddr, FromName: fromName, ReplyToAddr: replyTo, ToAddr: toAddr,
		Subject: strings.TrimSpace(env.GetHeader("Subject")), References: strings.TrimSpace(env.GetHeader("References")),
		InReplyTo: strings.TrimSpace(env.GetHeader("In-Reply-To")), Snippet: snippet,
		TextBody: env.Text, HTMLBody: env.HTML, RawPayloadJSON: rawPayload,
		Headers: map[string]string{},
	}
	for _, key := range []string{"Auto-Submitted", "Precedence", "List-ID", "List-Unsubscribe", "Mailing-List"} {
		msg.Headers[key] = env.GetHeader(key)
	}
	if internalDate > 0 {
		msg.ReceivedAt = time.UnixMilli(internalDate).UTC()
	}
	return msg, nil
}

func EncodeRawMessage(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

func DecodeRawMessage(raw string) ([]byte, error) {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		default:
			return r
		}
	}, strings.TrimSpace(raw))
	if decoded, err := base64.RawURLEncoding.DecodeString(cleaned); err == nil {
		return decoded, nil
	}
	return base64.URLEncoding.DecodeString(cleaned)
}

func BuildReply(msg email.OutboundMessage) ([]byte, error) {
	to := strings.TrimSpace(msg.ToAddr)
	if _, err := mail.ParseAddress(to); err != nil {
		return nil, err
	}
	subject := msg.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "To: %s\r\n", to)
	if msg.FromAddr != "" {
		fmt.Fprintf(&b, "From: %s\r\n", msg.FromAddr)
	}
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	if msg.OutboundMessageID != "" {
		fmt.Fprintf(&b, "Message-ID: %s\r\n", msg.OutboundMessageID)
	}
	fmt.Fprintf(&b, "Auto-Submitted: auto-replied\r\n")
	fmt.Fprintf(&b, "X-Auto-Response-Suppress: All\r\n")
	if msg.RequestID != "" {
		fmt.Fprintf(&b, "X-EmailGPT-Request-ID: %s\r\n", msg.RequestID)
	}
	if msg.SendID != "" {
		fmt.Fprintf(&b, "X-EmailGPT-Send-ID: %s\r\n", msg.SendID)
	}
	if msg.MessageID != "" {
		fmt.Fprintf(&b, "X-EmailGPT-Request-Message-ID: %s\r\n", msg.MessageID)
	}
	if msg.InReplyTo != "" {
		fmt.Fprintf(&b, "In-Reply-To: %s\r\n", msg.InReplyTo)
	}
	refs := strings.TrimSpace(strings.Join([]string{msg.References, msg.MessageID}, " "))
	if refs != "" {
		fmt.Fprintf(&b, "References: %s\r\n", refs)
	}
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: text/plain; charset=UTF-8\r\n")
	fmt.Fprintf(&b, "Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(strings.ReplaceAll(msg.BodyText, "\n", "\r\n"))
	return b.Bytes(), nil
}
