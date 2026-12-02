package daemon

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

func waitForS2Status(t *testing.T, dbg types.S1ContextDebug, filePath, want string) types.S2WhyResponse {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		res := GetOrTriggerS2Why(dbg, filePath, false, false)
		if res.Status == want {
			return res
		}
		time.Sleep(10 * time.Millisecond)
	}
	res := GetOrTriggerS2Why(dbg, filePath, false, false)
	t.Fatalf("timed out waiting for status %q, got %q (err=%q)", want, res.Status, res.Error)
	return res
}

func TestS2WhyPeriodicCooldownStaleAndManualRefresh(t *testing.T) {
	resetS2WhyForTest()
	origRun := s2RunIsolated
	origNow := s2Now
	defer func() {
		s2RunIsolated = origRun
		s2Now = origNow
		resetS2WhyForTest()
	}()

	curTime := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	s2Now = func() time.Time { return curTime }

	var calls atomic.Int32
	s2RunIsolated = func(_ context.Context, prompt string) (string, error) {
		n := calls.Add(1)
		if n == 1 {
			return "Gaps holding the score back:\n- Missing verification plan.", nil
		}
		return "Gaps holding the score back:\n- Almost ready, confirm file paths.", nil
	}

	p42 := 42
	dbg := types.S1ContextDebug{
		OK:             true,
		ConversationID: "conv-s2-test-1",
		Repo:           "yo-illuminate",
		StateText:      "U1: add a button to telemetry",
		PPercent:       &p42,
	}

	// Empty state returns no_context without launching.
	emptyRes := GetOrTriggerS2Why(types.S1ContextDebug{ConversationID: "conv-empty"}, "", true, true)
	if emptyRes.Status != "no_context" {
		t.Fatalf("expected no_context, got %q", emptyRes.Status)
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 calls for empty state, got %d", calls.Load())
	}

	// First periodic trigger launches isolated agent.
	r1 := GetOrTriggerS2Why(dbg, "/tmp/t.jsonl", true, false)
	if r1.Status != "running" || r1.Trigger != "periodic" {
		t.Fatalf("expected running/periodic, got status=%q trigger=%q", r1.Status, r1.Trigger)
	}
	done1 := waitForS2Status(t, dbg, "/tmp/t.jsonl", "ready")
	if done1.Answer == "" || done1.Stale {
		t.Fatalf("expected fresh answer, got answer=%q stale=%v", done1.Answer, done1.Stale)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 call, got %d", calls.Load())
	}

	// Second periodic check with same state does not re-run even after cooldown.
	curTime = curTime.Add(2 * s2PeriodicInterval)
	rSame := GetOrTriggerS2Why(dbg, "/tmp/t.jsonl", true, false)
	if rSame.Status != "ready" || calls.Load() != 1 {
		t.Fatalf("expected cached ready with 1 call, got status=%q calls=%d", rSame.Status, calls.Load())
	}

	// Context changes within cooldown -> marked stale, does NOT auto-trigger yet.
	curTime = time.Date(2026, 12, 1, 10, 0, 20, 0, time.UTC)
	dbg2 := dbg
	dbg2.StateText = "U1: add a button to telemetry\nU2: also add periodic refresh"
	rStale := GetOrTriggerS2Why(dbg2, "/tmp/t.jsonl", true, false)
	if !rStale.Stale || rStale.Status != "ready" || calls.Load() != 1 {
		t.Fatalf("expected stale ready with 1 call, got stale=%v status=%q calls=%d", rStale.Stale, rStale.Status, calls.Load())
	}

	// Manual refresh bypasses cooldown immediately.
	rMan := GetOrTriggerS2Why(dbg2, "/tmp/t.jsonl", false, true)
	if rMan.Status != "running" || rMan.Trigger != "manual" {
		t.Fatalf("expected running/manual, got status=%q trigger=%q", rMan.Status, rMan.Trigger)
	}
	done2 := waitForS2Status(t, dbg2, "/tmp/t.jsonl", "ready")
	if done2.Stale || calls.Load() != 2 {
		t.Fatalf("expected fresh ready with 2 calls, got stale=%v calls=%d", done2.Stale, calls.Load())
	}
}

func TestS2WhyReportsExplicitError(t *testing.T) {
	resetS2WhyForTest()
	origRun := s2RunIsolated
	defer func() {
		s2RunIsolated = origRun
		resetS2WhyForTest()
	}()

	s2RunIsolated = func(_ context.Context, _ string) (string, error) {
		return "", errors.New("agy exit status 1: auth expired")
	}

	dbg := types.S1ContextDebug{
		OK:             true,
		ConversationID: "conv-s2-err",
		StateText:      "U1: test error path",
	}
	_ = GetOrTriggerS2Why(dbg, "/tmp/err.jsonl", false, true)
	errRes := waitForS2Status(t, dbg, "/tmp/err.jsonl", "error")
	if errRes.Error == "" {
		t.Fatalf("expected explicit error message, got empty")
	}
}

func TestClassifyProcessIgnoresIsolatedS2Agy(t *testing.T) {
	iso := s1.ClassifyProcess(types.ProcessInfo{
		PID:     99999,
		Command: "agy --disable-slash-commands --effort low --print-timeout 60s --output-format text -p hello",
	})
	if iso != nil {
		t.Fatalf("expected isolated S2 agy process to be ignored, got %+v", iso)
	}

	live := s1.ClassifyProcess(types.ProcessInfo{
		PID:     99998,
		Command: "/Users/yoshih/.local/bin/agy",
	})
	if live == nil || live.Category != "cli_agent" {
		t.Fatalf("expected normal interactive agy process to be classified as cli_agent, got %+v", live)
	}
}
