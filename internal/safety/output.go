package safety

import (
	"errors"
	"regexp"
	"strings"

	"github.com/matthogan/emailgpt/internal/app"
)

var headerLike = regexp.MustCompile(`(?im)^\s*(to|cc|bcc|from|subject):\s+`)

func CleanOutput(cfg app.Config, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("empty LLM response")
	}
	if headerLike.MatchString(text) {
		return "", errors.New("LLM response appears to contain email headers")
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "bcc:") || strings.Contains(lower, "forward this to") || strings.Contains(lower, "send this to ") {
		return "", errors.New("LLM response appears to request third-party sending")
	}
	text = StripMatchToken(text, cfg.Scanner.SubjectPrefix)
	if text == "" {
		return "", errors.New("LLM response empty after removing subject match token")
	}
	if cfg.Safety.AppendFooter && strings.TrimSpace(cfg.Prompt.ResponseFooter) != "" {
		text = strings.TrimRight(text, "\n") + "\n\n" + strings.TrimSpace(cfg.Prompt.ResponseFooter)
	}
	text = StripMatchToken(text, cfg.Scanner.SubjectPrefix)
	if text == "" {
		return "", errors.New("LLM response empty after removing subject match token")
	}
	return text, nil
}
