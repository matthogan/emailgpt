package app

import (
	"strings"
	"testing"
)

func TestEffectiveGmailScopesDefaultDraftOnly(t *testing.T) {
	cfg := DefaultConfig()

	got := cfg.EffectiveGmailScopes()
	want := []string{GmailScopeModify, GmailScopeCompose}

	assertScopes(t, got, want)
}

func TestEffectiveGmailScopesAutoSend(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Gmail.ScopeProfile = GmailScopeProfileAutoSend

	got := cfg.EffectiveGmailScopes()
	want := []string{GmailScopeModify, GmailScopeSend}

	assertScopes(t, got, want)
}

func TestEffectiveGmailScopesExplicitOverride(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Gmail.ScopeProfile = GmailScopeProfileDraftOnly
	cfg.Gmail.Scopes = []string{"", GmailScopeSend, GmailScopeSend, " " + GmailScopeModify + " "}

	got := cfg.EffectiveGmailScopes()
	want := []string{GmailScopeSend, GmailScopeModify}

	assertScopes(t, got, want)
}

func TestValidateRejectsUnknownGmailScopeProfile(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Gmail.ScopeProfile = "wide_open"

	err := cfg.Validate(false)
	if err == nil || !strings.Contains(err.Error(), "gmail.scope_profile") {
		t.Fatalf("expected gmail.scope_profile validation error, got %v", err)
	}
}

func TestValidateRejectsSendModeWithoutSendScope(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Safety.ReviewMode = "send"

	err := cfg.Validate(false)
	if err == nil || !strings.Contains(err.Error(), "requires gmail.scope_profile auto_send") {
		t.Fatalf("expected send scope validation error, got %v", err)
	}
}

func TestValidateAllowsSendModeWithAutoSendProfile(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Safety.ReviewMode = "send"
	cfg.Gmail.ScopeProfile = GmailScopeProfileAutoSend

	if err := cfg.Validate(false); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
}

func TestValidateAllowsSendModeWithExplicitSendScope(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Safety.ReviewMode = "send"
	cfg.Gmail.ScopeProfile = GmailScopeProfileDraftOnly
	cfg.Gmail.Scopes = []string{GmailScopeModify, GmailScopeSend}

	if err := cfg.Validate(false); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
}

func assertScopes(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("scope count mismatch: got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("scope mismatch: got %v want %v", got, want)
		}
	}
}
