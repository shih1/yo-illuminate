package s1

import (
	"crypto/sha1"
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/types"
)

const (
	offlineBackoffMs  = 5000
	maxHistoryPoints  = 40
	maxLatencySamples = 50
	maxRecentProbes   = 12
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
	probeBank     string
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
	ProbeBank     string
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

	totalRequests    int
	successCount     int
	errorCount       int
	totalInputTokens int
	latenciesMs      []int64
	recentProbes     []types.RecentProbeLog
)

func computePercentile(vals []int64, pct float64) *int64 {
	if len(vals) == 0 {
		return nil
	}
	sorted := make([]int64, len(vals))
	copy(sorted, vals)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := int(math.Ceil((pct/100.0)*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	v := sorted[idx]
	return &v
}

func recordProbeSuccessLocked(agentID string, res *types.ImpulseResult) {
	totalRequests++
	successCount++
	if res.InputTokens != nil {
		totalInputTokens += *res.InputTokens
	}
	if res.LatencyMs != nil {
		latenciesMs = append(latenciesMs, *res.LatencyMs)
		if len(latenciesMs) > maxLatencySamples {
			latenciesMs = latenciesMs[1:]
		}
	}
	pPct := res.PPercent
	entry := types.RecentProbeLog{
		TS:          res.EvaluatedAt,
		AgentID:     agentID,
		OK:          true,
		PPercent:    &pPct,
		Callout:     res.Callout,
		Tone:        res.Tone,
		InputTokens: res.InputTokens,
		LatencyMs:   res.LatencyMs,
	}
	recentProbes = append([]types.RecentProbeLog{entry}, recentProbes...)
	if len(recentProbes) > maxRecentProbes {
		recentProbes = recentProbes[:maxRecentProbes]
	}
}

func recordProbeFailureLocked(agentID string, errMsg string) {
	totalRequests++
	errorCount++
	entry := types.RecentProbeLog{
		TS:      time.Now().UTC().Format(time.RFC3339),
		AgentID: agentID,
		OK:      false,
		Callout: "error",
		Tone:    "bad",
		Error:   &errMsg,
	}
	recentProbes = append([]types.RecentProbeLog{entry}, recentProbes...)
	if len(recentProbes) > maxRecentProbes {
		recentProbes = recentProbes[:maxRecentProbes]
	}
}

func GetTelemetrySnapshot() types.ProbeTelemetrySnapshot {
	queueMu.Lock()
	defer queueMu.Unlock()
	return getTelemetrySnapshotLocked()
}

func getTelemetrySnapshotLocked() types.ProbeTelemetrySnapshot {
	var avgLat *int64
	if len(latenciesMs) > 0 {
		var sum int64
		for _, v := range latenciesMs {
			sum += v
		}
		avg := int64(math.Round(float64(sum) / float64(len(latenciesMs))))
		avgLat = &avg
	}
	p95 := computePercentile(latenciesMs, 95)
	qDepth := len(pendingByAgent)
	var activeID *string
	if activeJob != nil {
		qDepth++
		id := activeJob.agentID
		activeID = &id
	}
	recentCopy := make([]types.RecentProbeLog, len(recentProbes))
	copy(recentCopy, recentProbes)

	return types.ProbeTelemetrySnapshot{
		TotalRequests:    totalRequests,
		SuccessCount:     successCount,
		ErrorCount:       errorCount,
		TotalInputTokens: totalInputTokens,
		LastLatencyMs:    srvLastLatencyMs,
		AvgLatencyMs:     avgLat,
		P95LatencyMs:     p95,
		QueueDepth:       qDepth,
		ActiveAgentID:    activeID,
		RecentProbes:     recentCopy,
	}
}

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
	snap := getTelemetrySnapshotLocked()
	st := srvStatus
	if activeJob != nil {
		st = "scoring"
	}
	model := ""
	if srvModel != nil {
		model = *srvModel
	}
	return types.S1ServerBadgeStatus{
		Status:           st,
		Endpoint:         srvEndpoint,
		Model:            model,
		LastLatencyMs:    srvLastLatencyMs,
		AvgLatencyMs:     snap.AvgLatencyMs,
		P95LatencyMs:     snap.P95LatencyMs,
		TotalRequests:    snap.TotalRequests,
		SuccessCount:     snap.SuccessCount,
		ErrorCount:       snap.ErrorCount,
		TotalInputTokens: snap.TotalInputTokens,
		LastError:        srvLastError,
		QueueDepth:       snap.QueueDepth,
	}
}

func PingSystemOne(opts ProbeOptions) (*types.ImpulseResult, error) {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveDefaultS1URL()
	}
	probeBank := opts.ProbeBank
	if probeBank == "" {
		probeBank = DefaultProbeBank
	}
	model := opts.Model
	if model == "" {
		model = "clef-flash"
	}

	queueMu.Lock()
	srvEndpoint = endpoint
	queueMu.Unlock()

	sampleState := "Goal: Run a quick S1 health probe.\nPlan: Send impulse probes and verify JSON response.\nVerification: HTTP 200 with calibrated noul probabilities."
	res, err := ProbeSystemOne(sampleState, ProbeOptions{
		Endpoint:  endpoint,
		Model:     model,
		ProbeBank: probeBank,
	})
	queueMu.Lock()
	defer queueMu.Unlock()
	if err != nil {
		msg := err.Error()
		srvStatus = "offline"
		srvLastError = &msg
		recordProbeFailureLocked("ping", msg)
		return nil, err
	}
	srvStatus = "online"
	srvModel = &res.Model
	srvLastLatencyMs = res.LatencyMs
	srvLastError = nil
	srvOfflineUntilMs = 0
	recordProbeSuccessLocked("ping", res)
	return res, nil
}

func pumpQueue() {
	for {
		queueMu.Lock()
		if activeJob != nil || len(pendingByAgent) == 0 {
			queueMu.Unlock()
			return
		}
		now := time.Now().UnixMilli()
		if srvOfflineUntilMs > now {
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
			Endpoint:  job.endpoint,
			Model:     job.model,
			ProbeBank: job.probeBank,
		})

		queueMu.Lock()
		if err != nil {
			msg := err.Error()
			srvStatus = "offline"
			srvLastError = &msg
			srvOfflineUntilMs = time.Now().UnixMilli() + offlineBackoffMs
			recordProbeFailureLocked(job.agentID, msg)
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
		recordProbeSuccessLocked(job.agentID, res)

		entry, ok := cacheByAgent[job.agentID]
		if !ok {
			entry = &cacheEntry{}
			cacheByAgent[job.agentID] = entry
		}
		entry.lastHash = job.stateHash
		entry.lastResult = res

		// Only record into the Confidence-vs-Context curve when Stage 2 scored (or bank is non-staged).
		if res.GatePassed == nil || *res.GatePassed {
			turnNum := job.turnHint
			if turnNum <= 0 {
				turnNum = len(entry.history) + 1
			}
			sigPct := int(math.Round(res.SignalMean * 100))
			entPct := int(math.Round(res.EntropyMean * 100))
			stateChars := len([]rune(job.stateText))

			pt := types.HistoryPoint{
				Turn:          turnNum,
				P:             res.PPercent,
				Signal:        sigPct,
				Entropy:       entPct,
				ContextTokens: job.contextTokens,
				StateChars:    stateChars,
			}
			if n := len(entry.history); n > 0 &&
				entry.history[n-1].Turn == turnNum &&
				entry.history[n-1].ContextTokens == job.contextTokens &&
				entry.history[n-1].StateChars == stateChars {
				entry.history[n-1] = pt
			} else {
				entry.history = append(entry.history, pt)
				if len(entry.history) > maxHistoryPoints {
					entry.history = entry.history[1:]
				}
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

// GetCachedImpulse returns cached S1 impulse scores or enqueues a background evaluation.
func GetCachedImpulse(agentID, stateText string, opts LookupOptions) LookupResult {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = EffectiveDefaultS1URL()
	}
	probeBank := opts.ProbeBank
	if probeBank == "" {
		probeBank = DefaultProbeBank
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

	h := sha1.Sum([]byte(endpoint + "\n" + modelKey + "\n" + probeBank + "\n" + cleanState))
	stateHash := hex.EncodeToString(h[:])

	queueMu.Lock()
	srvEndpoint = endpoint
	entry := cacheByAgent[agentID]
	var histCopy []types.HistoryPoint
	if entry != nil && len(entry.history) > 0 {
		histCopy = make([]types.HistoryPoint, len(entry.history))
		copy(histCopy, entry.history)
	} else {
		histCopy = []types.HistoryPoint{}
	}

	if entry != nil && entry.lastHash == stateHash && entry.lastResult != nil {
		res := entry.lastResult
		queueMu.Unlock()
		return LookupResult{Status: "ready", Result: res, History: histCopy}
	}

	now := time.Now().UnixMilli()
	inBackoff := now < srvOfflineUntilMs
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
			probeBank:     probeBank,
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
