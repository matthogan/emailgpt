package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/matthogan/emailgpt/internal/app"
)

func TestUpdateAllowedSenderRegistersAndUnregisters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("safety:\n  allowed_senders: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := updateAllowedSender(path, "person@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected register to change config")
	}
	changed, err = updateAllowedSender(path, "person@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("duplicate register should not change config")
	}
	cfg, err := app.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Safety.AllowedSenders) != 1 || cfg.Safety.AllowedSenders[0] != "person@example.com" {
		t.Fatalf("unexpected allowed senders: %+v", cfg.Safety.AllowedSenders)
	}
	changed, err = updateAllowedSender(path, "person@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected unregister to change config")
	}
	cfg, err = app.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Safety.AllowedSenders) != 0 {
		t.Fatalf("expected no allowed senders, got %+v", cfg.Safety.AllowedSenders)
	}
}

func TestUpdateAllowedSenderCreatesSafetySection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("app:\n  instance_id: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := updateAllowedSender(path, "person@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected config change")
	}
	cfg, err := app.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Safety.AllowedSenders) != 1 || cfg.Safety.AllowedSenders[0] != "person@example.com" {
		t.Fatalf("unexpected allowed senders: %+v", cfg.Safety.AllowedSenders)
	}
}
