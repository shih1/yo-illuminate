package agents

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

const (
	// Sized for Clef-Flash realtime prefill (~1,500-1,700 tokens, well inside -ub 8192).
	maxStateChars = 6400
	CTAReadyPct   = 75
)

var (
	repoExtractRe   = regexp.MustCompile(`^/Users/[^/]+/([^/.][^/]*)(?:/|$)`)
	phraseSplitRe   = regexp.MustCompile(`[\n.!?;]+`)
	agyConvPathRe   = regexp.MustCompile(`/brain/([^/]+)/`)
)

// CountHumanPhrases estimates "how much has the human talked to the agent?"
// by counting distinct semantic phrases/clauses (>= 2 words) across user prompts.
func CountHumanPhrases(prompts []string) int {
	total := 0
	for _, p := range prompts {
		for _, seg := range phraseSplitRe.Split(p, -1) {
			fields := strings.Fields(strings.TrimLeft(strings.TrimSpace(seg), "-*•0123456789.) "))
			if len(fields) >= 2 {
				total++
			}
		}
	}
	return total
}

// CountAgentSignalChars measures high-signal filtered agent output (files touched,
// turn milestone spine, recent tool actions) while dropping verbose assistant prose.
func CountAgentSignalChars(parsed *ParsedTranscript) int {
	if parsed == nil {
		return 0
	}
	n := 0
	for _, s := range parsed.TurnDigest {
		n += len([]rune(s))
	}
	for _, s := range parsed.RecentTrace {
		n += len([]rune(s))
	}
	for _, s := range parsed.UniqueFilesWritten {
		n += len([]rune(s))
	}
	return n
}

// ExtractConversationID derives the conversation/session ID from an agy or claude transcript path.
func ExtractConversationID(filePath string) string {
	if filePath == "" {
		return ""
	}
	if m := agyConvPathRe.FindStringSubmatch(filePath); len(m) >= 2 {
		return m[1]
	}
	base := filepath.Base(filePath)
	if strings.HasSuffix(base, ".jsonl") && base != "transcript_full.jsonl" {
		return strings.TrimSuffix(base, ".jsonl")
	}
	return ""
}

// s1CacheKey scopes S1 readiness caching to the conversation/transcript rather than a live PID,
// preventing a PID that switches conversations or transcript matches from inheriting a stale score.
func s1CacheKey(convID, filePath, fallbackID string) string {
	if convID != "" {
		return "conv:" + convID
	}
	if filePath != "" {
		h := sha1.Sum([]byte(filePath))
		return "file:" + hex.EncodeToString(h[:])[:8]
	}
	return fallbackID
}

func humanizeModel(raw, fallback string) string {
	if raw == "" {
		return fallback
	}
	s := strings.ToLower(raw)
	switch {
	case strings.Contains(s, "claude"):
		return "Claude"
	case strings.Contains(s, "gemini") || strings.Contains(s, "neon") || strings.Contains(s, "argon"):
		return "Gemini"
	case strings.Contains(s, "gpt") || strings.Contains(s, "codex"):
		return "Codex"
	case strings.Contains(s, "qwen"):
		return "Qwen"
	default:
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '-' || r == '_' })
		if len(parts) > 0 {
			return parts[0]
		}
		return fallback
	}
}

func extractRepoFromPaths(paths []string) string {
	ignored := map[string]bool{"Desktop": true, "Downloads": true, "Documents": true, "Library": true}
	for i := len(paths) - 1; i >= 0; i-- {
		m := repoExtractRe.FindStringSubmatch(paths[i])
		if len(m) >= 2 && !ignored[m[1]] {
			return m[1]
		}
	}
	return ""
}

func buildSystemOneState(agentLabel, repo string, parsed *ParsedTranscript) string {
	if len(parsed.UserPrompts) == 0 {
		return ""
	}
	rootPrompt := parsed.UserPrompts[0]
	latestPrompt := parsed.UserPrompts[len(parsed.UserPrompts)-1]
	if rootPrompt == "" && latestPrompt == "" {
		return ""
	}

	// Build Telemetry up front so we can always reserve budget for it.
	cacheStr := "n/a"
	if parsed.LastCacheHitRate != nil {
		cacheStr = fmt.Sprintf("%d%%", int(math.Round(*parsed.LastCacheHitRate*100)))
	}
	telemetry := fmt.Sprintf(
		"Telemetry: turns=%d, steps=%d, tools=%d, errors=%d, consecutive_errors=%d, repeated_cmds=%d, cache_hit=%s, context_tokens=%d",
		parsed.AssistantTurns, parsed.StepsCount, len(parsed.ToolNames), parsed.ErrorCount,
		parsed.ConsecutiveErrors, parsed.RepeatedCmds, cacheStr, parsed.LastTurnContextTokens,
	)

	// Priority 1: Header + Latest Instruction + Latest Non-Edit Agent Response/Plan.
	// Placing Agent Response before older history guarantees /pray Pre-Flight Specs are never tail-chopped.
	parts := []string{
		fmt.Sprintf("Agent: %s in repo %s", agentLabel, repo),
		"Evaluation Focus: Assess whether this context is ready for Godspeed (autonomous end-to-end execution while the user steps away).",
	}

	if len(parsed.UserPrompts) == 1 {
		parts = append(parts, "User Requirements:\n"+CompressPrompt(rootPrompt, 1200))
	} else {
		parts = append(parts, fmt.Sprintf("Latest Instruction (U%d):\n%s", len(parsed.UserPrompts), CompressPrompt(latestPrompt, 900)))
	}

	// Resolve the active non-edit assistant response/plan (full /pray Pre-Flight Spec up to 2800 chars).
	activePlan := ""
	activePlanFromPrior := false
	if parsed.LatestAssistantNote != "" && !parsed.LastTurnWroteFiles {
		activePlan = parsed.LatestAssistantNote
	} else if n := len(parsed.RecentExchanges); n >= 2 &&
		parsed.RecentExchanges[n-1].Assistant == "" &&
		!parsed.RecentExchanges[n-1].WroteFiles &&
		parsed.RecentExchanges[n-2].Assistant != "" &&
		!parsed.RecentExchanges[n-2].WroteFiles {
		activePlan = parsed.RecentExchanges[n-2].Assistant
		activePlanFromPrior = true
	}
	if activePlan != "" {
		parts = append(parts, "Agent Response:\n"+CompressPrompt(activePlan, 2800))
	}

	// Priority 2: Optional context sections appended within remaining budget (leaving room for telemetry).
	budget := maxStateChars - len([]rune(telemetry)) - 4
	used := len([]rune(strings.Join(parts, "\n\n")))
	appendOpt := func(section string) {
		if section == "" {
			return
		}
		need := len([]rune(section)) + 2
		if used+need <= budget {
			parts = append(parts, section)
			used += need
			return
		}
		avail := budget - used - 2
		if avail >= 120 {
			runes := []rune(section)
			parts = append(parts, strings.TrimRight(string(runes[:avail-1]), " \n")+"…")
			used = budget
		}
	}

	// Recent prior turns (drop stale U1 once a multi-task session exceeds 4 user prompts).
	if len(parsed.UserPrompts) > 1 {
		if len(parsed.RecentExchanges) > 1 {
			prior := parsed.RecentExchanges[:len(parsed.RecentExchanges)-1]
			var exLines []string
			for i, ex := range prior {
				if ex.User != "" {
					exLines = append(exLines, "- User: "+CompressPrompt(ex.User, 300))
				}
				// Skip duplicating the assistant text if we already promoted it to Agent Response.
				isPromoted := activePlanFromPrior && i == len(prior)-1
				if ex.Assistant != "" && !ex.WroteFiles && !isPromoted {
					exLines = append(exLines, "  Assistant: "+CompressPrompt(ex.Assistant, 500))
				}
			}
			if len(exLines) > 0 {
				appendOpt("Recent Context:\n" + strings.Join(exLines, "\n"))
			}
		} else {
			// Fallback when ParsedTranscript has UserPrompts without RecentExchanges.
			if len(parsed.UserPrompts) <= 4 {
				appendOpt("Initial Request (U1):\n" + CompressPrompt(rootPrompt, 450))
			}
			if len(parsed.UserPrompts) > 2 {
				mid := parsed.UserPrompts[1 : len(parsed.UserPrompts)-1]
				startIdx := 2
				if len(mid) > 2 {
					startIdx += len(mid) - 2
					mid = mid[len(mid)-2:]
				}
				var midLines []string
				for i, p := range mid {
					midLines = append(midLines, fmt.Sprintf("- U%d: %s", startIdx+i, CompressPrompt(p, 220)))
				}
				appendOpt("Recent Context:\n" + strings.Join(midLines, "\n"))
			}
		}
	}

	// File footprint & last 4 actions.
	if len(parsed.UniqueFilesWritten) > 0 || len(parsed.UniqueFilesRead) > 0 {
		written := parsed.UniqueFilesWritten
		if len(written) > 10 {
			written = written[len(written)-10:]
		}
		read := parsed.UniqueFilesRead
		if len(read) > 10 {
			read = read[len(read)-10:]
		}
		var fpParts []string
		if len(written) > 0 {
			fpParts = append(fpParts, "edited=["+strings.Join(written, ", ")+"]")
		}
		if len(read) > 0 {
			fpParts = append(fpParts, "read=["+strings.Join(read, ", ")+"]")
		}
		appendOpt("Files: " + strings.Join(fpParts, " | "))
	}

	if len(parsed.RecentTrace) > 0 {
		trace := parsed.RecentTrace
		if len(trace) > 4 {
			trace = trace[len(trace)-4:]
		}
		appendOpt("Recent Actions:\n- " + strings.Join(trace, "\n- "))
	}

	parts = append(parts, telemetry)
	combined := strings.Join(parts, "\n\n")
	if runes := []rune(combined); len(runes) > maxStateChars {
		return string(runes[:maxStateChars])
	}
	return combined
}

type ScoreOptions struct {
	S1Endpoint string
	S1Model    string
	S1ModelID  string
	SkipS1     bool
	Proc       *types.ProcessInfo
	Kind       string
}

func ScoreTranscriptFile(filePath string, opts ScoreOptions) types.AgentCard {
	s1Endpoint := opts.S1Endpoint
	if s1Endpoint == "" {
		s1Endpoint = s1.EffectiveDefaultS1URL()
	}
	s1Model := opts.S1Model
	if s1Model == "" {
		s1Model = "clef-flash"
	}
	s1ModelID := opts.S1ModelID
	if s1ModelID == "" {
		s1ModelID = s1Model
	}
	proc := opts.Proc
	kind := opts.Kind
	if kind == "" {
		if proc != nil && proc.Kind != "" {
			kind = proc.Kind
		} else {
			kind = "AGY"
		}
	}

	var parsed *ParsedTranscript
	if filePath != "" {
		parsed = ParseTranscriptCached(filePath)
	}

	if parsed == nil {
		repo := "workspace"
		if proc != nil && proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
			repo = *proc.RepoFromCWD
		}
		psNum := 0
		var pidPtr *int
		var cwdFull *string
		id := "empty"
		summary := "no transcript found"
		pwd := "waiting for workspace"
		if proc != nil {
			psNum = proc.PID
			pid := proc.PID
			pidPtr = &pid
			id = fmt.Sprintf("pid:%d", proc.PID)
			cmd := proc.Command
			if cmd == "" {
				cmd = "initializing agent…"
			}
			summary = Truncate(cmd, 44)
			if proc.CWD != nil {
				pwd = "in repo " + repo
				cwdFull = proc.CWD
			}
		}
		var tty, elapsed string
		if proc != nil {
			tty = proc.TTY
			elapsed = proc.Elapsed
		}
		var fpPtr *string
		if filePath != "" {
			fpPtr = &filePath
		}
		return types.AgentCard{
			OK:               true,
			ID:               id,
			PID:              pidPtr,
			IsLive:           proc != nil,
			Kind:             kind,
			FilePath:         fpPtr,
			FileName:         "no transcript yet",
			Repo:             repo,
			Header:           fmt.Sprintf("%s - %s - PS %d", kind, repo, psNum),
			SidebarLabel:     fmt.Sprintf("%s · PS %d", kind, psNum),
			Summary:          summary,
			PWD:              pwd,
			CWDFull:          cwdFull,
			TTY:              tty,
			Elapsed:          elapsed,
			CurrentCmd:       `"starting session…"`,
			ImpliedObjective: "waiting for first prompt",
			S1Status:         "no_context",
			History:          []types.HistoryPoint{},
			LastActiveMs:     time.Now().UnixMilli(),
			Metrics:          types.AgentMetrics{},
			UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
		}
	}

	var rootPrompt, latestPrompt string
	if len(parsed.UserPrompts) > 0 {
		rootPrompt = parsed.UserPrompts[0]
		latestPrompt = parsed.UserPrompts[len(parsed.UserPrompts)-1]
	}

	repoFromFile := extractRepoFromPaths(parsed.SeenPaths)
	repo := repoFromFile
	if proc != nil && proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
		repo = *proc.RepoFromCWD
	}
	if repo == "" && proc != nil {
		if wd, err := os.Getwd(); err == nil {
			repo = filepath.Base(wd)
		} else {
			repo = "workspace"
		}
	}

	agentLabel := humanizeModel(parsed.LatestModel, kind)
	psBadge := parsed.LastStepIndex
	var pidPtr *int
	h := sha1.Sum([]byte(filePath))
	fileKey := "file:" + hex.EncodeToString(h[:])[:8]
	id := fileKey
	sidebarLabel := fmt.Sprintf("%s · %s", agentLabel, repo)
	if proc != nil {
		psBadge = proc.PID
		pid := proc.PID
		pidPtr = &pid
		id = fmt.Sprintf("pid:%d", proc.PID)
		sidebarLabel = fmt.Sprintf("%s · PS %d", agentLabel, proc.PID)
	}

	convID := ExtractConversationID(filePath)
	s1Key := s1CacheKey(convID, filePath, id)

	stateText := buildSystemOneState(agentLabel, repo, parsed)
	hasContext := stateText != ""

	lookup := s1.LookupResult{Status: "no_context", History: []types.HistoryPoint{}}
	if !parsed.HasPray {
		lookup.Status = "idle"
	} else if hasContext && !opts.SkipS1 {
		turnHint := parsed.AssistantTurns
		if turnHint <= 0 {
			turnHint = 1
		}
		lookup = s1.GetCachedImpulse(s1Key, stateText, s1.LookupOptions{
			Endpoint:      s1Endpoint,
			Model:         s1Model,
			ModelID:       s1ModelID,
			TurnHint:      turnHint,
			ContextTokens: parsed.LastTurnContextTokens,
		})
	}

	res := lookup.Result
	var pPercent *int
	ctaReady := false
	if res != nil {
		pPct := res.PPercent
		pPercent = &pPct
		ctaReady = pPct >= CTAReadyPct
	}

	humanPhrases := CountHumanPhrases(parsed.UserPrompts)
	agentSignalChars := CountAgentSignalChars(parsed)
	filesTouched := len(parsed.UniqueFilesWritten) + len(parsed.UniqueFilesRead)

	sumRaw := parsed.LatestSummary
	if sumRaw == "" {
		sumRaw = fmt.Sprintf("live tail (%d steps, %d tools)", parsed.StepsCount, len(parsed.ToolNames))
	}
	var cwdFull *string
	var tty, elapsed string
	if proc != nil {
		if proc.CWD != nil {
			cwdFull = proc.CWD
		}
		tty = proc.TTY
		elapsed = proc.Elapsed
	}
	curCmd := parsed.LatestCmd
	if curCmd == "" {
		curCmd = `"waiting for tool…"`
	}
	objRaw := latestPrompt
	if objRaw == "" {
		objRaw = rootPrompt
	}
	if objRaw == "" {
		objRaw = "listening to prompt stream"
	}

	var cacheHitPct *int
	if parsed.LastCacheHitRate != nil {
		v := int(math.Round(*parsed.LastCacheHitRate * 100))
		cacheHitPct = &v
	}

	fp := filePath
	return types.AgentCard{
		OK:               true,
		ID:               id,
		PID:              pidPtr,
		IsLive:           proc != nil,
		Kind:             kind,
		ModelProvider:    agentLabel,
		ConversationID:   convID,
		FilePath:         &fp,
		FileName:         filepath.Base(filePath),
		Repo:             repo,
		Header:           fmt.Sprintf("%s - %s - PS %d", agentLabel, repo, psBadge),
		SidebarLabel:     sidebarLabel,
		Summary:          Truncate(sumRaw, 44),
		PWD:              "in repo " + repo,
		CWDFull:          cwdFull,
		TTY:              tty,
		Elapsed:          elapsed,
		CurrentCmd:       curCmd,
		ImpliedObjective: ExtractImpliedObjective(objRaw, 44),
		PPercent:         pPercent,
		InPray:           parsed.HasPray,
		CTAReady:         ctaReady,
		LastUserPromptMs: parsed.LastUserPromptMs,
		Impulse:          res,
		S1Status:         lookup.Status,
		S1Error:          lookup.Error,
		History:          lookup.History,
		LastActiveMs:     parsed.FileMtimeMs,
		ContextTokens:    parsed.LastTurnContextTokens,
		Metrics: types.AgentMetrics{
			Steps:            parsed.StepsCount,
			CacheHitPct:      cacheHitPct,
			ContextTokens:    parsed.LastTurnContextTokens,
			HumanPhraseCount: humanPhrases,
			AgentSignalChars: agentSignalChars,
			FilesTouched:     filesTouched,
			ErrorCount:       parsed.ErrorCount,
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

type DiscoveryResult struct {
	Agents    []types.AgentCard         `json:"agents"`
	LiveCount int                       `json:"liveCount"`
	S1Proc    *types.ProcessInfo        `json:"s1Proc"`
	S1Server  types.S1ServerBadgeStatus `json:"s1Server"`
	UpdatedAt string                    `json:"updatedAt"`
}

func DiscoverAgents(opts ScoreOptions) DiscoveryResult {
	liveProcs := FindAgents()
	transcripts := DiscoverAllTranscripts()

	type previewItem struct {
		meta    TranscriptMeta
		preview types.AgentCard
		claimed bool
	}
	limit := len(transcripts)
	if limit > 10 {
		limit = 10
	}
	previews := make([]previewItem, 0, limit)
	for i := 0; i < limit; i++ {
		t := transcripts[i]
		previews = append(previews, previewItem{
			meta: t,
			preview: ScoreTranscriptFile(t.FilePath, ScoreOptions{
				Kind:   t.Kind,
				SkipS1: true,
			}),
		})
	}

	// 2-pass matching:
	// Pass 1: exact RepoFromCWD == transcript.Repo matches first.
	matchedTranscriptIdx := make([]int, len(liveProcs))
	for i := range matchedTranscriptIdx {
		matchedTranscriptIdx[i] = -1
	}
	for i := range liveProcs {
		proc := liveProcs[i]
		if proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
			for idx := range previews {
				if !previews[idx].claimed && previews[idx].meta.Kind == proc.Kind && previews[idx].preview.Repo == *proc.RepoFromCWD {
					previews[idx].claimed = true
					matchedTranscriptIdx[i] = idx
					break
				}
			}
		}
	}
	// Pass 2: assign remaining unclaimed transcripts to remaining CLI processes by kind.
	for i := range liveProcs {
		proc := liveProcs[i]
		if matchedTranscriptIdx[i] != -1 {
			continue
		}
		for idx := range previews {
			if !previews[idx].claimed && previews[idx].meta.Kind == proc.Kind {
				previews[idx].claimed = true
				matchedTranscriptIdx[i] = idx
				break
			}
		}
	}

	agents := make([]types.AgentCard, 0, len(liveProcs))
	for i := range liveProcs {
		proc := liveProcs[i]
		pOpts := opts
		pOpts.Proc = &proc
		pOpts.Kind = proc.Kind
		if idx := matchedTranscriptIdx[i]; idx != -1 {
			agents = append(agents, ScoreTranscriptFile(previews[idx].meta.FilePath, pOpts))
		} else {
			agents = append(agents, ScoreTranscriptFile("", pOpts))
		}
	}

	s1Proc := s1.FindS1Process(opts.S1Endpoint, nil)

	return DiscoveryResult{
		Agents:    agents,
		LiveCount: len(liveProcs),
		S1Proc:    s1Proc,
		S1Server:  s1.GetQueueServerStatus(),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

// FindTranscriptForPID resolves the live ProcessInfo and matched agy transcript path for a PID.
func FindTranscriptForPID(pid int) (string, *types.ProcessInfo) {
	disc := DiscoverAgents(ScoreOptions{SkipS1: true})
	procs := FindAgents()
	var matchedProc *types.ProcessInfo
	for i := range procs {
		if procs[i].PID == pid {
			p := procs[i]
			matchedProc = &p
			break
		}
	}
	for _, a := range disc.Agents {
		if a.PID != nil && *a.PID == pid {
			fp := ""
			if a.FilePath != nil {
				fp = *a.FilePath
			}
			return fp, matchedProc
		}
	}
	return "", matchedProc
}
