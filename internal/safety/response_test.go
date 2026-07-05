package safety

import "testing"

func TestResponseSubjectStripsMatchToken(t *testing.T) {
	got := ResponseSubject("[emailgpt]: Please help", "[emailgpt]")
	if got != "Re: Please help" {
		t.Fatalf("expected sanitized subject, got %q", got)
	}
}

func TestResponseSubjectCollapsesRepeatedWhitespace(t *testing.T) {
	got := ResponseSubject("[emailgpt]   Please \t summarize", "[emailgpt]")
	if got != "Re: Please summarize" {
		t.Fatalf("expected normalized whitespace, got %q", got)
	}
}

func TestResponseSubjectPreservesExistingReplyPrefix(t *testing.T) {
	got := ResponseSubject("Re: [emailgpt]   Please help", "[emailgpt]")
	if got != "Re: Please help" {
		t.Fatalf("expected single reply prefix, got %q", got)
	}
}

func TestResponseSubjectFallsBackWhenEmptyAfterStripping(t *testing.T) {
	got := ResponseSubject("Re: [emailgpt] : |", "[emailgpt]")
	if got != "Re: Response" {
		t.Fatalf("expected fallback subject, got %q", got)
	}
}

func TestStripMatchTokenCaseInsensitive(t *testing.T) {
	got := StripMatchToken("Here is [EmailGPT] in the body", "[emailgpt]")
	if got != "Here is in the body" {
		t.Fatalf("expected token stripped, got %q", got)
	}
}
