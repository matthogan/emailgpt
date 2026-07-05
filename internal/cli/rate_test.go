package cli

import (
	"testing"

	"github.com/matthogan/emailgpt/internal/store"
)

func TestLimitString(t *testing.T) {
	if got := limitString(0); got != "unlimited" {
		t.Fatalf("expected unlimited, got %q", got)
	}
	if got := limitString(10); got != "10" {
		t.Fatalf("expected 10, got %q", got)
	}
}

func TestMergeRegisteredSendersIncludesZeroCountSenders(t *testing.T) {
	states := mergeRegisteredSenders([]store.SenderRateState{
		{FromAddr: "active@example.com", HourCount: 1, MonthCount: 2},
	}, []string{"registered@example.com", "active@example.com"})
	if len(states) != 2 {
		t.Fatalf("expected 2 states, got %+v", states)
	}
	if states[1].FromAddr != "registered@example.com" || states[1].HourCount != 0 || states[1].MonthCount != 0 {
		t.Fatalf("unexpected registered state: %+v", states[1])
	}
}
