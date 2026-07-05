package gmail

import (
	"strings"
	"testing"
)

func TestRandomOAuthStateUsesURLSafeEntropy(t *testing.T) {
	state, err := randomOAuthState(strings.NewReader(strings.Repeat("a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if state == "" || strings.ContainsAny(state, "+/=") {
		t.Fatalf("state should be non-empty raw URL-safe base64, got %q", state)
	}
}

func TestAuthorizationCodeFromRedirectURLValidatesState(t *testing.T) {
	code, err := authorizationCodeFromInput("http://localhost/?state=expected&code=auth-code&scope=x", "expected")
	if err != nil {
		t.Fatal(err)
	}
	if code != "auth-code" {
		t.Fatalf("unexpected code %q", code)
	}
}

func TestAuthorizationCodeFromRedirectURLRejectsStateMismatch(t *testing.T) {
	_, err := authorizationCodeFromInput("http://localhost/?state=wrong&code=auth-code", "expected")
	if err == nil || !strings.Contains(err.Error(), "state mismatch") {
		t.Fatalf("expected state mismatch, got %v", err)
	}
}

func TestAuthorizationCodeFromInputAcceptsBareCode(t *testing.T) {
	code, err := authorizationCodeFromInput(" auth-code \n", "expected")
	if err != nil {
		t.Fatal(err)
	}
	if code != "auth-code" {
		t.Fatalf("unexpected code %q", code)
	}
}
