package safety

import "testing"

func TestResponseSubjectStripsMatchToken(t *testing.T) {
	got := ResponseSubject("[emailgpt]: Please help", "[emailgpt]")
	if got != "Please help" {
		t.Fatalf("expected sanitized subject, got %q", got)
	}
}

func TestStripMatchTokenCaseInsensitive(t *testing.T) {
	got := StripMatchToken("Here is [EmailGPT] in the body", "[emailgpt]")
	if got != "Here is in the body" {
		t.Fatalf("expected token stripped, got %q", got)
	}
}
