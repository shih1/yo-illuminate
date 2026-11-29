package daemon

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"yo-illuminate/backend/internal/s1"
)

func TestFinHookLifecycle(t *testing.T) {
	origDir := s1.AppPaths.IlluminateDir
	tmpDir := t.TempDir()
	s1.AppPaths.IlluminateDir = tmpDir
	t.Cleanup(func() {
		s1.AppPaths.IlluminateDir = origDir
		runsMu.Lock()
		runs = nil
		loaded = false
		runsMu.Unlock()
	})

	convID := "conv-test-fin-123"

	// 1. PreToolUse allows when fin is not pending.
	var out bytes.Buffer
	err := HandleHook(strings.NewReader(`{"hookEventName":"PreToolUse","conversationId":"`+convID+`"}`), &out)
	if err != nil {
		t.Fatalf("PreToolUse error: %v", err)
	}
	var resp map[string]any
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal PreToolUse response: %v", err)
	}
	if resp["decision"] != "allow" {
		t.Fatalf("expected decision=allow, got %v", resp["decision"])
	}

	// 2. Arm fin-pending -> PreToolUse denies further tools.
	MarkFinPending(convID, "task-1")
	if !IsFinPending(convID) {
		t.Fatalf("expected IsFinPending=true")
	}
	out.Reset()
	err = HandleHook(strings.NewReader(`{"hookEventName":"PreToolUse","conversationId":"`+convID+`"}`), &out)
	if err != nil {
		t.Fatalf("PreToolUse (armed) error: %v", err)
	}
	resp = nil
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal PreToolUse (armed) response: %v", err)
	}
	if resp["decision"] != "deny" {
		t.Fatalf("expected decision=deny when fin pending, got %v", resp["decision"])
	}

	// 3. Stop hook clears fin-pending and writes fin run to disk.
	out.Reset()
	_ = os.Setenv("ILLUMINATE_ADDR", "127.0.0.1:1") // unreachable port to ensure non-blocking
	t.Cleanup(func() { _ = os.Unsetenv("ILLUMINATE_ADDR") })
	err = HandleHook(strings.NewReader(`{"hookEventName":"Stop","conversationId":"`+convID+`","cwd":"`+tmpDir+`","terminationReason":"NO_TOOL_CALL"}`), &out)
	if err != nil {
		t.Fatalf("Stop hook error: %v", err)
	}
	if IsFinPending(convID) {
		t.Fatalf("expected IsFinPending=false after Stop hook")
	}
	gotRuns := ListGodspeedRuns()
	if len(gotRuns) != 1 || gotRuns[0].Status != "fin" || gotRuns[0].ConversationID != convID {
		t.Fatalf("expected 1 fin run for %s, got %+v", convID, gotRuns)
	}
}
