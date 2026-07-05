package safety

import (
	"strings"

	"github.com/matthogan/emailgpt/internal/app"
	"github.com/matthogan/emailgpt/internal/providers/email"
)

type Decision struct {
	Allowed bool
	Reason  string
}

func SubjectHasPrefix(subject, prefix string, exactCase bool) bool {
	subject = strings.TrimSpace(subject)
	prefix = strings.TrimSpace(prefix)
	if exactCase {
		return strings.HasPrefix(subject, prefix)
	}
	return strings.HasPrefix(strings.ToLower(subject), strings.ToLower(prefix))
}

func EvaluateSender(cfg app.Config, msg email.Message) Decision {
	if msg.FromAddr == "" {
		return Decision{Reason: "missing from address"}
	}
	if MatchAddrList(msg.FromAddr, cfg.Safety.BlockedSenders) {
		return Decision{Reason: "blocked sender"}
	}
	if len(cfg.Safety.AllowedSenders) > 0 && !MatchAddrList(msg.FromAddr, cfg.Safety.AllowedSenders) {
		return Decision{Reason: "sender not allowlisted"}
	}
	headers := lowerHeaders(msg.Headers)
	if cfg.Safety.IgnoreSelfSent && cfg.Scanner.Mailbox != "" && SameAddr(msg.FromAddr, cfg.Scanner.Mailbox) {
		return Decision{Reason: "self sent"}
	}
	if cfg.Safety.IgnoreAutoSubmitted {
		if v := strings.TrimSpace(headers["auto-submitted"]); v != "" && !strings.EqualFold(v, "no") {
			return Decision{Reason: "auto submitted"}
		}
	}
	if cfg.Safety.IgnoreBulkPrecedence {
		switch strings.ToLower(strings.TrimSpace(headers["precedence"])) {
		case "bulk", "list", "junk":
			return Decision{Reason: "bulk precedence"}
		}
	}
	if cfg.Safety.IgnoreListMail {
		if headers["list-id"] != "" || headers["list-unsubscribe"] != "" || headers["mailing-list"] != "" {
			return Decision{Reason: "list mail"}
		}
	}
	return Decision{Allowed: true}
}

func lowerHeaders(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[strings.ToLower(k)] = v
	}
	return out
}
