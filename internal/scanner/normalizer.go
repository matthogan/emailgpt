package scanner

import (
	"errors"
	"strings"

	"github.com/jaytaylor/html2text"
	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
)

type Normalizer struct {
	cfg app.Config
}

func NewNormalizer(cfg app.Config) Normalizer {
	return Normalizer{cfg: cfg}
}

func (n Normalizer) Normalize(msg email.Message) (email.Message, error) {
	body := strings.TrimSpace(normalizeNewlines(msg.TextBody))
	if body == "" && strings.TrimSpace(msg.HTMLBody) != "" {
		text, err := html2text.FromString(msg.HTMLBody, html2text.Options{PrettyTables: false})
		if err != nil {
			return msg, err
		}
		body = strings.TrimSpace(normalizeNewlines(text))
	}
	if body == "" {
		return msg, errors.New("no usable body text")
	}
	if n.cfg.Safety.MaxEmailSizeBytes > 0 && len([]byte(body)) > n.cfg.Safety.MaxEmailSizeBytes {
		return msg, errors.New("email body exceeds configured safety limit")
	}
	if n.cfg.Safety.StripQuotedReplies {
		body = stripQuotedReply(body)
	}
	msg.TextBody = strings.TrimSpace(body)
	return msg, nil
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func stripQuotedReply(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lower := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(lower, "on ") && strings.Contains(lower, " wrote:") {
			return strings.TrimSpace(strings.Join(lines[:i], "\n"))
		}
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			return strings.TrimSpace(strings.Join(lines[:i], "\n"))
		}
	}
	return s
}
