package comms

import (
	"testing"
)

func TestSendAndReadSwarmBus(t *testing.T) {
	dir := t.TempDir()

	m1, err := Send(dir, "pr-stack", "api", "ui", "contract", "schema locked", []string{"backend/internal/types/types.go"})
	if err != nil {
		t.Fatalf("Send m1 failed: %v", err)
	}
	if m1.SwarmID != "pr-stack" || m1.From != "api" || m1.To != "ui" || m1.Kind != "contract" {
		t.Fatalf("unexpected m1: %+v", m1)
	}

	_, err = Send(dir, "pr-stack", "api", "all", "done", "ready for rebase", nil)
	if err != nil {
		t.Fatalf("Send m2 failed: %v", err)
	}

	uiMsgs, err := Read(dir, "pr-stack", "ui", 10)
	if err != nil {
		t.Fatalf("Read ui failed: %v", err)
	}
	if len(uiMsgs) != 2 {
		t.Fatalf("expected 2 messages for ui (direct + all), got %d", len(uiMsgs))
	}

	otherMsgs, err := Read(dir, "pr-stack", "data", 10)
	if err != nil {
		t.Fatalf("Read data failed: %v", err)
	}
	if len(otherMsgs) != 1 || otherMsgs[0].To != "all" {
		t.Fatalf("expected only broadcast message for data, got %+v", otherMsgs)
	}

	recent := ListRecentAcrossSwarms(dir, 5)
	if len(recent) != 2 {
		t.Fatalf("expected 2 recent messages across swarms, got %d", len(recent))
	}
}
