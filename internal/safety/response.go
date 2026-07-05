package safety

import (
	"regexp"
	"strings"
)

var horizontalWhitespace = regexp.MustCompile(`[ \t]+`)

func StripMatchToken(text, token string) string {
	token = strings.TrimSpace(token)
	if token == "" || text == "" {
		return text
	}
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(token))
	text = re.ReplaceAllString(text, "")
	text = horizontalWhitespace.ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

func ResponseSubject(original, token string) string {
	subject := StripMatchToken(original, token)
	subject = strings.TrimSpace(subject)
	if strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = strings.TrimSpace(subject[3:])
	}
	subject = strings.Trim(subject, ":-| \t")
	subject = strings.Join(strings.Fields(subject), " ")
	if subject == "" {
		subject = "Response"
	}
	return "Re: " + subject
}
