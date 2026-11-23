package s1

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/types"
)

const (
	offlineBackoffMs = 5000
	maxHistoryPoints = 40
)

type cacheEntry struct {
	lastHash   string
	lastResult *types.ImpulseResult
	history    []types.HistoryPoint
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
	queueMu        sync.Mutex
	cacheByAgent   = make(map[string]*cacheEntry)
	pendingByAgent = make(map[string]probeJob)
	pendingOrder   []string
	activeJob      *probeJob

	srvStatus         = "idle"
	srvEndpoint       = EffectiveDefaultS1URL()
	srvModel          *string
	srvLastLatencyMs  *int64
	srvLastError      *string
	srvOfflineUntilMs int64
)

func ClearOfflineBackoff() {
	queueMu.Lock()
	defer queueMu.Unlock()
	srvOfflineUntilMs = 0
	srvLastError = nil
	if srvStatus == "offline" {
		srvStatus = "idle"
	}
}

func ResetCache() {
	queueMu.Lock()
	cacheByAgent = make(map[string]*cacheEntry)
	pendingByAgent = make(map[string]probeJob)
	pendingOrder = nil
	srvOfflineUntilMs = 0
	srvLastError = nil
	if srvStatus == "offline" {
		srvStatus = "idle"
	}
	queueMu.Unlock()
}

func GetQueueServerStatus() types.S1ServerBadgeStatus {
	queueMu.Lock()
	defer queueMu.Unlock()
	qDepth := len(pendingByAgent)
	st := srvStatus
	if activeJob != nil {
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
		if activeJob != nil || len(pendingByAgent) == 0 {
			queueMu.Unlock()
			return
		}
		if srvOfflineUntilMs > time.Now().UnixMilli() {
			queueMu.Unlock()
			return
		}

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
		moreWork := len(pendingByAgent) > 0 && time.Now().UnixMilli() >= srvOfflineUntilMs
		queueMu.Unlock()

		if !moreWork {
			return
		}
	}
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
		shouldPump = activeJob == nil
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
