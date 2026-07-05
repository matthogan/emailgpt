package safety

import (
	"regexp"
	"strings"
)

func StripMatchToken(text, token string) string {
	token = strings.TrimSpace(token)
	if token == "" || text == "" {
		return text
	}
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(token))
	text = re.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "  ", " ")
	return strings.TrimSpace(text)
}

func ResponseSubject(original, token string) string {
	subject := StripMatchToken(original, token)
	subject = strings.TrimSpace(subject)
	subject = strings.Trim(subject, ":-| \t")
	if subject == "" {
		return "Response"
	}
	return subject
}
