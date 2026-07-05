package safety

import (
	"net/mail"
	"strings"
)

func NormalizeAddr(raw string) (addr string, name string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	parsed, err := mail.ParseAddress(raw)
	if err != nil {
		return "", "", false
	}
	return strings.ToLower(parsed.Address), parsed.Name, parsed.Address != ""
}

func SameAddr(a, b string) bool {
	aa, _, okA := NormalizeAddr(a)
	bb, _, okB := NormalizeAddr(b)
	return okA && okB && aa == bb
}

func MatchAddrList(addr string, list []string) bool {
	norm, _, ok := NormalizeAddr(addr)
	if !ok {
		return false
	}
	for _, item := range list {
		pattern := strings.ToLower(strings.TrimSpace(item))
		if pattern == "" {
			continue
		}
		if strings.HasPrefix(pattern, "*@") && strings.HasSuffix(norm, pattern[1:]) {
			return true
		}
		if norm == pattern {
			return true
		}
	}
	return false
}
