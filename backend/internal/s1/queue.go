package s1

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/types"
)

const (
	offlineBackoffMs          = 5000
	maxHistoryPoints          = 40
	maxTurnFilterCacheEntries = 2000
)

type cacheEntry struct {
	lastHash   string
	lastResult *types.ImpulseResult
	history    []types.HistoryPoint
}

type TurnFilterScore struct {
	Score       float64
	Keep        bool
	EvaluatedAt string
}

type filterJob struct {
	key      string
	role     string
	text     string
	endpoint string
	model    string
}

type probeJob struct {
	agentID       string
	stateHash     string
	stateText     string
	endpoint      string
	model         string
	turnHint      int
	contextTokens int
}

type LookupResult struct {
	Status  string
	Result  *types.ImpulseResult
	History []types.HistoryPoint
	Error   *string
}

type LookupOptions struct {
	Endpoint      string
	Model         string
	ModelID       string
	TurnHint      int
	ContextTokens int
}

var (
	queueMu            sync.Mutex
	cacheByAgent       = make(map[string]*cacheEntry)
	pendingByAgent     = make(map[string]probeJob)
	pendingOrder       []string
	activeJob          *probeJob
	turnFilterCache    = make(map[string]TurnFilterScore)
	pendingFilterJobs  = make(map[string]filterJob)
	pendingFilterOrder []string
	activeFilterJob    *filterJob

	srvStatus         = "idle"
	srvEndpoint       = EffectiveDefaultS1URL()
	srvModel          *string
	srvLastLatencyMs  *int64
	srvLastError      *string
	srvOfflineUntilMs int64

	turnCachePathOverride string
	turnCachePathCustom   bool
	turnCacheLoaded       bool
)

func defaultTurnFilterCachePath() string {
	if turnCachePathCustom {
		return turnCachePathOverride
	}
	if env := strings.TrimSpace(os.Getenv("ILLUMINATE_S1_CACHE_PATH")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".illuminate", "s1-turn-filter-cache.json")
}

// SetTurnFilterCachePath overrides the disk persistence path (empty string disables disk I/O).
func SetTurnFilterCachePath(path string) {
	queueMu.Lock()
	turnCachePathOverride = path
	turnCachePathCustom = true
	turnCacheLoaded = false
	queueMu.Unlock()
}

func ensureTurnFilterCacheLoadedLocked() {
	if turnCacheLoaded {
		return
	}
	turnCacheLoaded = true
	path := defaultTurnFilterCachePath()
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return
	}
	var disk map[string]TurnFilterScore
	if err := json.Unmarshal(raw, &disk); err != nil {
		return
	}
	for k, v := range disk {
		if _, exists := turnFilterCache[k]; !exists {
			turnFilterCache[k] = v
		}
	}
}

func snapshotTurnFilterCacheLocked() (map[string]TurnFilterScore, string) {
	path := defaultTurnFilterCachePath()
	if path == "" {
		return nil, ""
	}
	// Trim oldest entries if over cap before persisting.
	if len(turnFilterCache) > maxTurnFilterCacheEntries {
		type kv struct {
			k  string
			ts string
		}
		items := make([]kv, 0, len(turnFilterCache))
		for k, v := range turnFilterCache {
			items = append(items, kv{k: k, ts: v.EvaluatedAt})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].ts < items[j].ts })
		drop := len(items) - maxTurnFilterCacheEntries
		for i := 0; i < drop; i++ {
			delete(turnFilterCache, items[i].k)
		}
	}
	snap := make(map[string]TurnFilterScore, len(turnFilterCache))
	for k, v := range turnFilterCache {
		snap[k] = v
	}
	return snap, path
}

func writeTurnFilterCacheFile(snap map[string]TurnFilterScore, path string) {
	if path == "" || snap == nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func ResetCache() {
	queueMu.Lock()
	cacheByAgent = make(map[string]*cacheEntry)
	pendingByAgent = make(map[string]probeJob)
	pendingOrder = nil
	turnFilterCache = make(map[string]TurnFilterScore)
	pendingFilterJobs = make(map[string]filterJob)
	pendingFilterOrder = nil
	turnCacheLoaded = false
	srvOfflineUntilMs = 0
	srvLastError = nil
	if srvStatus == "offline" {
		srvStatus = "idle"
	}
	queueMu.Unlock()
}

// RefreshCache invalidates cached S1 readiness hashes and Stage 1 turn-filter scores
// so the next discovery pass re-enqueues all pray agents without wiping their prior
// result or history curve. Also clears any offline backoff window.
func RefreshCache() {
	queueMu.Lock()
	for _, entry := range cacheByAgent {
		if entry != nil {
			entry.lastHash = ""
		}
	}
	pendingByAgent = make(map[string]probeJob)
	pendingOrder = nil
	turnFilterCache = make(map[string]TurnFilterScore)
	pendingFilterJobs = make(map[string]filterJob)
	pendingFilterOrder = nil
	turnCacheLoaded = true
	srvOfflineUntilMs = 0
	srvLastError = nil
	if srvStatus == "offline" {
		srvStatus = "idle"
	}
	snap, path := snapshotTurnFilterCacheLocked()
	queueMu.Unlock()
	if path != "" {
		writeTurnFilterCacheFile(snap, path)
	}
}

func GetQueueServerStatus() types.S1ServerBadgeStatus {
	queueMu.Lock()
	defer queueMu.Unlock()
	qDepth := len(pendingByAgent) + len(pendingFilterJobs)
	st := srvStatus
	if activeJob != nil || activeFilterJob != nil {
		st = "scoring"
		qDepth++
	}
	model := ""
	if srvModel != nil {
		model = *srvModel
	}
	return types.S1ServerBadgeStatus{
		Status:        st,
		Endpoint:      srvEndpoint,
		Model:         model,
		LastLatencyMs: srvLastLatencyMs,
		LastError:     srvLastError,
		QueueDepth:    qDepth,
	}
}

func pumpQueue() {
	for {
		queueMu.Lock()
		if activeJob != nil || activeFilterJob != nil {
			queueMu.Unlock()
			return
		}
		if srvOfflineUntilMs > time.Now().UnixMilli() {
			queueMu.Unlock()
			return
		}

		// Priority 1: serve Stage 2 readiness jobs immediately so no agent's Stage 1 backlog
		// ever starves another agent's % readout.
		if len(pendingByAgent) > 0 {
			var nextKey string
			for len(pendingOrder) > 0 {
				cand := pendingOrder[0]
				pendingOrder = pendingOrder[1:]
				if _, ok := pendingByAgent[cand]; ok {
					nextKey = cand
					break
				}
			}
			if nextKey == "" {
				for k := range pendingByAgent {
					nextKey = k
					break
				}
			}
			job := pendingByAgent[nextKey]
			delete(pendingByAgent, nextKey)
			activeJob = &job
			srvEndpoint = job.endpoint
			queueMu.Unlock()

			res, err := ProbeSystemOne(job.stateText, ProbeOptions{
				Endpoint: job.endpoint,
				Model:    job.model,
			})

			queueMu.Lock()
			if err != nil {
				msg := err.Error()
				srvStatus = "offline"
				srvLastError = &msg
				srvOfflineUntilMs = time.Now().UnixMilli() + offlineBackoffMs
				pendingByAgent = make(map[string]probeJob)
				pendingOrder = nil
				activeJob = nil
				queueMu.Unlock()
				return
			}

			srvStatus = "online"
			srvModel = &res.Model
			srvLastLatencyMs = res.LatencyMs
			srvLastError = nil
			srvOfflineUntilMs = 0

			entry, ok := cacheByAgent[job.agentID]
			if !ok {
				entry = &cacheEntry{}
				cacheByAgent[job.agentID] = entry
			}
			entry.lastHash = job.stateHash
			entry.lastResult = res

			turnNum := job.turnHint
			if turnNum <= 0 {
				turnNum = len(entry.history) + 1
			}
			pt := types.HistoryPoint{
				Turn:          turnNum,
				P:             res.PPercent,
				ContextTokens: job.contextTokens,
			}
			if n := len(entry.history); n > 0 &&
				entry.history[n-1].Turn == turnNum &&
				entry.history[n-1].ContextTokens == job.contextTokens {
				entry.history[n-1] = pt
			} else {
				entry.history = append(entry.history, pt)
				if len(entry.history) > maxHistoryPoints {
					entry.history = entry.history[1:]
				}
			}
			activeJob = nil
			moreWork := (len(pendingFilterJobs) > 0 || len(pendingByAgent) > 0) && time.Now().UnixMilli() >= srvOfflineUntilMs
			queueMu.Unlock()

			if !moreWork {
				return
			}
			continue
		}

		// Priority 2: drain Stage 1 per-turn load-bearing filter jobs in the background.
		if len(pendingFilterJobs) == 0 {
			queueMu.Unlock()
			return
		}

		var nextKey string
		for len(pendingFilterOrder) > 0 {
			cand := pendingFilterOrder[0]
			pendingFilterOrder = pendingFilterOrder[1:]
			if _, ok := pendingFilterJobs[cand]; ok {
				nextKey = cand
				break
			}
		}
		if nextKey == "" {
			for k := range pendingFilterJobs {
				nextKey = k
				break
			}
		}
		fjob := pendingFilterJobs[nextKey]
		delete(pendingFilterJobs, nextKey)
		activeFilterJob = &fjob
		queueMu.Unlock()

		p, err := ProbeLoadBearing(fjob.role, fjob.text, ProbeOptions{
			Endpoint: fjob.endpoint,
			Model:    fjob.model,
		})

		queueMu.Lock()
		if err != nil {
			msg := err.Error()
			srvStatus = "offline"
			srvLastError = &msg
			srvOfflineUntilMs = time.Now().UnixMilli() + offlineBackoffMs
			pendingFilterJobs = make(map[string]filterJob)
			pendingFilterOrder = nil
			pendingByAgent = make(map[string]probeJob)
			pendingOrder = nil
			activeFilterJob = nil
			queueMu.Unlock()
			return
		}
		srvStatus = "online"
		srvLastError = nil
		srvOfflineUntilMs = 0
		turnFilterCache[fjob.key] = TurnFilterScore{
			Score:       p,
			Keep:        p >= LoadBearingThreshold,
			EvaluatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		snap, cachePath := snapshotTurnFilterCacheLocked()
		activeFilterJob = nil
		moreWork := (len(pendingFilterJobs) > 0 || len(pendingByAgent) > 0) && time.Now().UnixMilli() >= srvOfflineUntilMs
		queueMu.Unlock()

		if cachePath != "" {
			writeTurnFilterCacheFile(snap, cachePath)
		}
		if !moreWork {
			return
		}
	}
}

// LookupTurnLoadBearing checks the permanent per-turn SHA-1 filter cache for a user or agent turn.
// If not cached and enqueue is true (and not in offline backoff), it enqueues a Stage 1 filter job
// on the background worker without blocking the caller.
func LookupTurnLoadBearing(role, text string, opts ProbeOptions, enqueue bool) (TurnFilterScore, bool) {
	clean := strings.TrimSpace(text)
	if clean == "" {
		return TurnFilterScore{Score: 0, Keep: false}, true
	}
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveFilterS1URL()
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = "clef-flash"
	}

	h := sha1.Sum([]byte(endpoint + "\n" + model + "\n" + role + "\n" + clean))
	key := hex.EncodeToString(h[:])

	queueMu.Lock()
	ensureTurnFilterCacheLoadedLocked()
	if cached, ok := turnFilterCache[key]; ok {
		queueMu.Unlock()
		return cached, true
	}
	inBackoff := time.Now().UnixMilli() < srvOfflineUntilMs
	shouldPump := false
	if enqueue && !inBackoff {
		isActive := activeFilterJob != nil && activeFilterJob.key == key
		if !isActive {
			if _, exists := pendingFilterJobs[key]; !exists {
				pendingFilterOrder = append(pendingFilterOrder, key)
				pendingFilterJobs[key] = filterJob{
					key:      key,
					role:     role,
					text:     clean,
					endpoint: endpoint,
					model:    model,
				}
			}
			shouldPump = activeJob == nil && activeFilterJob == nil
		}
	}
	queueMu.Unlock()

	if shouldPump {
		go pumpQueue()
	}
	return TurnFilterScore{}, false
}

// PeekLastImpulse returns the last cached readiness result for agentID without enqueueing Stage 2.
// Used while Stage 1 turn filters are still pending on brand-new turns.
func PeekLastImpulse(agentID string) LookupResult {
	queueMu.Lock()
	defer queueMu.Unlock()
	inBackoff := time.Now().UnixMilli() < srvOfflineUntilMs
	entry := cacheByAgent[agentID]
	histCopy := []types.HistoryPoint{}
	if entry != nil && len(entry.history) > 0 {
		histCopy = make([]types.HistoryPoint, len(entry.history))
		copy(histCopy, entry.history)
	}
	if entry != nil && entry.lastResult != nil {
		st := "updating"
		var errPtr *string
		if inBackoff {
			st = "offline"
			errPtr = srvLastError
		}
		return LookupResult{Status: st, Result: entry.lastResult, History: histCopy, Error: errPtr}
	}
	if inBackoff {
		return LookupResult{Status: "offline", History: histCopy, Error: srvLastError}
	}
	return LookupResult{Status: "scoring", History: histCopy}
}

// GetCachedImpulse returns cached S1 readiness scores or enqueues a background evaluation.
func GetCachedImpulse(agentID, stateText string, opts LookupOptions) LookupResult {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveDefaultS1URL()
	}
	model := opts.Model
	if model == "" {
		model = "clef-flash"
	}
	modelKey := opts.ModelID
	if modelKey == "" {
		modelKey = model
	}

	cleanState := strings.TrimSpace(stateText)
	if cleanState == "" {
		return LookupResult{Status: "no_context", History: []types.HistoryPoint{}}
	}

	h := sha1.Sum([]byte(endpoint + "\n" + modelKey + "\n" + cleanState))
	stateHash := hex.EncodeToString(h[:])

	queueMu.Lock()
	srvEndpoint = endpoint
	entry := cacheByAgent[agentID]
	histCopy := []types.HistoryPoint{}
	if entry != nil && len(entry.history) > 0 {
		histCopy = make([]types.HistoryPoint, len(entry.history))
		copy(histCopy, entry.history)
	}

	if entry != nil && entry.lastHash == stateHash && entry.lastResult != nil {
		res := entry.lastResult
		queueMu.Unlock()
		return LookupResult{Status: "ready", Result: res, History: histCopy}
	}

	inBackoff := time.Now().UnixMilli() < srvOfflineUntilMs
	isAlreadyActive := activeJob != nil && activeJob.agentID == agentID && activeJob.stateHash == stateHash

	shouldPump := false
	if !isAlreadyActive && !inBackoff {
		if _, exists := pendingByAgent[agentID]; !exists {
			pendingOrder = append(pendingOrder, agentID)
		}
		pendingByAgent[agentID] = probeJob{
			agentID:       agentID,
			stateHash:     stateHash,
			stateText:     cleanState,
			endpoint:      endpoint,
			model:         model,
			turnHint:      opts.TurnHint,
			contextTokens: opts.ContextTokens,
		}
		shouldPump = activeJob == nil && activeFilterJob == nil
	}

	var lastRes *types.ImpulseResult
	if entry != nil {
		lastRes = entry.lastResult
	}
	lastErr := srvLastError
	queueMu.Unlock()

	if shouldPump {
		go pumpQueue()
	}

	if lastRes != nil {
		st := "updating"
		var errPtr *string
		if inBackoff {
			st = "offline"
			errPtr = lastErr
		}
		return LookupResult{Status: st, Result: lastRes, History: histCopy, Error: errPtr}
	}
	if inBackoff {
		return LookupResult{Status: "offline", History: histCopy, Error: lastErr}
	}
	return LookupResult{Status: "scoring", History: histCopy}
}
