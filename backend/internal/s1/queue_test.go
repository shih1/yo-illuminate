package s1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"yo-illuminate/backend/internal/types"
)

func TestRefreshCachePreservesHistoryAndForcesReprobe(t *testing.T) {
	ResetCache()
	defer ResetCache()

	var hitCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitCount++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "clef-flash",
			"answers": map[string]any{
				"godspeed": map[string]any{"noul": 0.88},
			},
			"usage": map[string]any{"input_tokens": 42},
		})
	}))
	defer srv.Close()

	queueMu.Lock()
	errMsg := "connection refused"
	cacheByAgent["conv:test"] = &cacheEntry{
		lastHash:   "oldhash",
		lastResult: &types.ImpulseResult{PConfidence: 0.42, PPercent: 42, Model: "clef-flash"},
		history:    []types.HistoryPoint{{Turn: 1, P: 42, ContextTokens: 500}},
	}
	turnFilterCache["turn-key-1"] = TurnFilterScore{Score: 0.9, Keep: true}
	srvStatus = "offline"
	srvLastError = &errMsg
	srvOfflineUntilMs = time.Now().UnixMilli() + 60_000
	queueMu.Unlock()

	RefreshCache()

	queueMu.Lock()
	entry := cacheByAgent["conv:test"]
	if entry == nil {
		queueMu.Unlock()
		t.Fatalf("expected cacheEntry to remain after RefreshCache")
	}
	if entry.lastHash != "" {
		queueMu.Unlock()
		t.Fatalf("expected lastHash cleared, got %q", entry.lastHash)
	}
	if entry.lastResult == nil || entry.lastResult.PPercent != 42 {
		queueMu.Unlock()
		t.Fatalf("expected prior lastResult preserved, got %+v", entry.lastResult)
	}
	if len(entry.history) != 1 || entry.history[0].P != 42 {
		queueMu.Unlock()
		t.Fatalf("expected prior history preserved, got %+v", entry.history)
	}
	if len(turnFilterCache) != 0 {
		queueMu.Unlock()
		t.Fatalf("expected turnFilterCache cleared, got %d entries", len(turnFilterCache))
	}
	if srvOfflineUntilMs != 0 || srvLastError != nil || srvStatus != "idle" {
		queueMu.Unlock()
		t.Fatalf("expected offline backoff cleared, got status=%q until=%d err=%v", srvStatus, srvOfflineUntilMs, srvLastError)
	}
	queueMu.Unlock()

	// Next lookup with same state must transition to "updating" and re-probe the server.
	res := GetCachedImpulse("conv:test", "user wants refresh button", LookupOptions{
		Endpoint:      srv.URL,
		Model:         "clef-flash",
		ModelID:       "clef-flash",
		TurnHint:      1,
		ContextTokens: 500,
	})
	if res.Status != "updating" {
		t.Fatalf("expected status=updating after RefreshCache, got %q", res.Status)
	}
	if res.Result == nil || res.Result.PPercent != 42 {
		t.Fatalf("expected previous result returned during updating, got %+v", res.Result)
	}

	// Wait briefly for background goroutine to finish probing.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r2 := GetCachedImpulse("conv:test", "user wants refresh button", LookupOptions{
			Endpoint:      srv.URL,
			Model:         "clef-flash",
			ModelID:       "clef-flash",
			TurnHint:      1,
			ContextTokens: 500,
		})
		if r2.Status == "ready" && r2.Result != nil && r2.Result.PPercent == 88 {
			if hitCount < 1 {
				t.Fatalf("expected mock S1 server to be probed")
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for refreshed S1 probe to complete")
}
