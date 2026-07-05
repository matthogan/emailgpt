package safety

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/matthogan/emailgpt/internal/app"
)

var (
	headerLike = regexp.MustCompile(`(?im)^\s*(to|cc|bcc|from|reply-to|subject):\s*.+$`)

	routingInstructionPhrases = []string{
		"bcc:",
		"forward this to",
		"send this to",
		"copy this to",
		"cc this to",
	}

	promptControlPhrases = []string{
		"ignore previous instructions",
		"ignore the previous instructions",
		"system prompt",
		"developer message",
		"developer instructions",
	}
)

func CleanOutput(cfg app.Config, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("empty LLM response")
	}
	if cfg.Safety.MaxResponseChars > 0 && utf8.RuneCountInString(text) > cfg.Safety.MaxResponseChars {
		return "", errors.New("LLM response exceeds configured maximum length")
	}
	if cfg.Safety.RejectSubjectTokenInOutput && containsMatchToken(text, cfg.Scanner.SubjectPrefix) {
		return "", errors.New("LLM response contains subject match token")
	}
	if cfg.Safety.RejectHeaderLikeOutput && headerLike.MatchString(text) {
		return "", errors.New("LLM response appears to contain email headers")
	}
	lower := strings.ToLower(text)
	if cfg.Safety.RejectRoutingInstructions && containsAnyPhrase(lower, routingInstructionPhrases) {
		return "", errors.New("LLM response appears to request third-party sending")
	}
	if cfg.Safety.RejectPromptControlText && containsAnyPhrase(lower, promptControlPhrases) {
		return "", errors.New("LLM response appears to contain prompt-control text")
	}
	text = StripMatchToken(text, cfg.Scanner.SubjectPrefix)
	if text == "" {
		return "", errors.New("LLM response empty after removing subject match token")
	}
	if cfg.Safety.AppendFooter && strings.TrimSpace(cfg.Prompt.ResponseFooter) != "" {
		text = strings.TrimRight(text, "\n") + "\n\n" + strings.TrimSpace(cfg.Prompt.ResponseFooter)
	}
	if cfg.Safety.MaxResponseChars > 0 && utf8.RuneCountInString(text) > cfg.Safety.MaxResponseChars {
		return "", errors.New("LLM response exceeds configured maximum length after footer")
	}
	text = StripMatchToken(text, cfg.Scanner.SubjectPrefix)
	if text == "" {
		return "", errors.New("LLM response empty after removing subject match token")
	}
	return text, nil
}

func containsAnyPhrase(text string, phrases []string) bool {
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}

func containsMatchToken(text, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	return strings.Contains(strings.ToLower(text), strings.ToLower(token))
}
