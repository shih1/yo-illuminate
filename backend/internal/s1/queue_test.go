package s1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"yo-illuminate/backend/internal/types"
)

func TestRefreshCachePreservesHistoryAndForcesReprobe(t *testing.T) {
	SetTurnFilterCachePath("")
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

func TestStage2PrioritizedAheadOfStage1FilterJobs(t *testing.T) {
	SetTurnFilterCachePath("")
	ResetCache()
	defer ResetCache()

	var mu sync.Mutex
	var order []string
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstOnce := sync.Once{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req s1RequestPayload
		_ = json.NewDecoder(r.Body).Decode(&req)
		_, isGodspeed := req.Questions["godspeed"]
		kind := "stage1"
		if isGodspeed {
			kind = "stage2"
		}
		mu.Lock()
		order = append(order, kind)
		isFirst := len(order) == 1
		mu.Unlock()

		if isFirst {
			firstOnce.Do(func() { close(firstStarted) })
			<-releaseFirst
		}

		w.Header().Set("Content-Type", "application/json")
		if isGodspeed {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model":   "clef-flash",
				"answers": map[string]any{"godspeed": map[string]any{"noul": 0.81}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "clef-flash",
			"answers": map[string]any{"load_bearing": map[string]any{"noul": 0.9}},
		})
	}))
	defer srv.Close()

	// Kick off first Stage 1 job so worker is busy while we queue more Stage 1 + Stage 2 jobs.
	LookupTurnLoadBearing("user", "turn one", ProbeOptions{Endpoint: srv.URL, Model: "clef-flash"}, true)
	<-firstStarted

	LookupTurnLoadBearing("user", "turn two", ProbeOptions{Endpoint: srv.URL, Model: "clef-flash"}, true)
	LookupTurnLoadBearing("user", "turn three", ProbeOptions{Endpoint: srv.URL, Model: "clef-flash"}, true)
	GetCachedImpulse("conv:fast", "clear plan ready to code", LookupOptions{
		Endpoint: srv.URL,
		Model:    "clef-flash",
		ModelID:  "clef-flash",
		TurnHint: 1,
	})

	close(releaseFirst)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(order)
		mu.Unlock()
		if n >= 4 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	if len(got) < 2 || got[1] != "stage2" {
		t.Fatalf("expected stage2 to run immediately after in-flight job, got order=%v", got)
	}
}

func TestTurnFilterCachePersistsAndReloadsFromDisk(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "s1-turn-filter-cache.json")
	SetTurnFilterCachePath(cachePath)
	ResetCache()
	defer func() {
		SetTurnFilterCachePath("")
		ResetCache()
	}()

	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "clef-flash",
			"answers": map[string]any{"load_bearing": map[string]any{"noul": 0.87}},
		})
	}))
	defer srv.Close()

	opts := ProbeOptions{Endpoint: srv.URL, Model: "clef-flash"}
	_, known := LookupTurnLoadBearing("user", "build the auth endpoint", opts, true)
	if known {
		t.Fatalf("expected cold miss on first lookup")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sc, ok := LookupTurnLoadBearing("user", "build the auth endpoint", opts, false); ok {
			if !sc.Keep {
				t.Fatalf("expected Keep=true, got %+v", sc)
			}
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Simulate daemon restart: clear in-memory cache and re-query with enqueue=false.
	ResetCache()
	hitsBefore := hits
	sc, ok := LookupTurnLoadBearing("user", "build the auth endpoint", opts, false)
	if !ok || !sc.Keep {
		t.Fatalf("expected reloaded disk cache hit with Keep=true, got ok=%v sc=%+v", ok, sc)
	}
	if hits != hitsBefore {
		t.Fatalf("expected zero HTTP calls on warm disk cache hit, got %d extra", hits-hitsBefore)
	}
}

func TestBoundTurnForStage1TruncatesOversizedTurns(t *testing.T) {
	short := "short user message"
	if got := boundTurnForStage1(short, 2000); got != short {
		t.Fatalf("expected short message unchanged, got %q", got)
	}
	huge := "HEAD_MARKER " + strings.Repeat("a", 5000) + " TAIL_MARKER"
	got := boundTurnForStage1(huge, 2000)
	if len([]rune(got)) > 2000 {
		t.Fatalf("expected <= 2000 runes, got %d", len([]rune(got)))
	}
	if !strings.Contains(got, "HEAD_MARKER") || !strings.Contains(got, "TAIL_MARKER") {
		t.Fatalf("expected head and tail markers preserved, got %q", got[:40]+"..."+got[len(got)-40:])
	}
}
