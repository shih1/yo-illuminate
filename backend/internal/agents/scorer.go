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

const maxStateChars = 6400

var (
	repoExtractRe = regexp.MustCompile(`^/Users/[^/]+/([^/.][^/]*)(?:/|$)`)
	gitOpsRe      = regexp.MustCompile(`\b(git |gh |ssh )`)
	testOpsRe     = regexp.MustCompile(`\b(pytest|jest|vitest|cargo test|npm test|go test|debug)`)
)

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

func inferRole(toolNames, recentCmds []string) string {
	recent := toolNames
	if len(recent) > 10 {
		recent = recent[len(recent)-10:]
	}
	cmds := recentCmds
	if len(cmds) > 6 {
		cmds = cmds[len(cmds)-6:]
	}
	joined := strings.ToLower(strings.Join(cmds, " "))

	writes, reads, runs := 0, 0, 0
	for _, n := range recent {
		switch n {
		case "write_file", "edit_file", "Edit", "Write":
			writes++
		case "read_file", "search_web", "Read":
			reads++
		case "run_command", "Bash":
			runs++
		}
	}

	if gitOpsRe.MatchString(joined) && writes == 0 {
		return "git ops"
	}
	if testOpsRe.MatchString(joined) {
		return "debugger"
	}
	if writes >= 2 && runs >= 1 {
		return "code monkey"
	}
	if writes >= 2 {
		return "builder"
	}
	if reads >= 2 && writes == 0 {
		return "researcher"
	}
	if runs >= 2 {
		return "sys ops"
	}
	return "code monkey"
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

	parts := []string{
		fmt.Sprintf("Agent: %s in repo %s", agentLabel, repo),
		"Evaluation Focus: Assess whether the user's requirements, plan, context, and acceptance criteria are complete enough for autonomous execution without further questions.",
	}

	// 1. User Requirements & Decisions (initial + intermediate history + latest instruction)
	if len(parsed.UserPrompts) == 1 {
		parts = append(parts, "User Requirements & Decisions:\n"+CompressPrompt(rootPrompt, 1800))
	} else {
		parts = append(parts, "Initial User Request (U1):\n"+CompressPrompt(rootPrompt, 1100))
		if len(parsed.UserPrompts) > 2 {
			mid := parsed.UserPrompts[1 : len(parsed.UserPrompts)-1]
			startIdx := 2
			if len(mid) > 6 {
				startIdx += len(mid) - 6
				mid = mid[len(mid)-6:]
			}
			var midLines []string
			for i, p := range mid {
				midLines = append(midLines, fmt.Sprintf("- U%d: %s", startIdx+i, CompressPrompt(p, 360)))
			}
			parts = append(parts, "Intermediate User Prompts:\n"+strings.Join(midLines, "\n"))
		}
		parts = append(parts, fmt.Sprintf("Latest User Instruction (U%d):\n%s", len(parsed.UserPrompts), CompressPrompt(latestPrompt, 1400)))
	}

	// 2. Agent Activity — Whole-Session File Footprint
	if len(parsed.UniqueFilesWritten) > 0 || len(parsed.UniqueFilesRead) > 0 {
		written := parsed.UniqueFilesWritten
		if len(written) > 18 {
			written = written[len(written)-18:]
		}
		read := parsed.UniqueFilesRead
		if len(read) > 18 {
			read = read[len(read)-18:]
		}
		var fpParts []string
		if len(written) > 0 {
			fpParts = append(fpParts, "edited=["+strings.Join(written, ", ")+"]")
		}
		if len(read) > 0 {
			fpParts = append(fpParts, "read=["+strings.Join(read, ", ")+"]")
		}
		parts = append(parts, "Agent Activity — Files Touched: "+strings.Join(fpParts, " | "))
	}

	// 3. Agent Activity — Compressed Trajectory Spine across the whole session (Turn 1 .. Turn N)
	if len(parsed.TurnDigest) > 0 {
		digest := parsed.TurnDigest
		var shown []string
		if len(digest) <= 14 {
			shown = digest
		} else {
			shown = append(shown, digest[:4]...)
			shown = append(shown, fmt.Sprintf("… (%d intermediate turns compressed) …", len(digest)-12))
			shown = append(shown, digest[len(digest)-8:]...)
		}
		parts = append(parts, "Agent Activity — Trajectory Digest:\n- "+strings.Join(shown, "\n- "))
	}

	// 4. Detailed Recent Actions
	if len(parsed.RecentTrace) > 0 {
		trace := parsed.RecentTrace
		if len(trace) > 8 {
			trace = trace[len(trace)-8:]
		}
		parts = append(parts, "Recent Actions:\n- "+strings.Join(trace, "\n- "))
	}

	// 5. Latest Agent Note (only included pre-edit so confident post-edit self-summaries cannot inflate S1)
	if parsed.LatestAssistantNote != "" && len(parsed.UniqueFilesWritten) == 0 {
		parts = append(parts, "Latest Agent Plan/Note:\n"+CompressPrompt(parsed.LatestAssistantNote, 600))
	}

	cacheStr := "n/a"
	if parsed.LastCacheHitRate != nil {
		cacheStr = fmt.Sprintf("%d%%", int(math.Round(*parsed.LastCacheHitRate*100)))
	}
	parts = append(parts, fmt.Sprintf(
		"Telemetry: turns=%d, steps=%d, tools=%d, errors=%d, consecutive_errors=%d, repeated_cmds=%d, cache_hit=%s, context_tokens=%d",
		parsed.AssistantTurns, parsed.StepsCount, len(parsed.ToolNames), parsed.ErrorCount,
		parsed.ConsecutiveErrors, parsed.RepeatedCmds, cacheStr, parsed.LastTurnContextTokens,
	))

	combined := strings.Join(parts, "\n\n")
	if runes := []rune(combined); len(runes) > maxStateChars {
		return string(runes[:maxStateChars])
	}
	return combined
}

func buildScoreBreakdown(res *types.ImpulseResult, endpoint, stateText string) *types.ScoreBreakdown {
	if res == nil {
		return nil
	}
	return &types.ScoreBreakdown{
		Engine:      "system-one-impulse",
		Model:       res.Model,
		Endpoint:    endpoint,
		InputTokens: res.InputTokens,
		LatencyMs:   res.LatencyMs,
		PConfidence: res.PConfidence,
		SignalMean:  res.SignalMean,
		EntropyMean: res.EntropyMean,
		Channels:    res.Channels,
		Fault:       res.Fault,
		EvaluatedAt: res.EvaluatedAt,
		StateText:   stateText,
	}
}

type ScoreOptions struct {
	LoopThreshold int
	S1Endpoint    string
	S1Model       string
	S1ModelID     string
	S1ProbeBank   string
	SkipS1        bool
	Proc          *types.ProcessInfo
	Kind          string
	PinnedFiles   []string
}

func ScoreTranscriptFile(filePath string, opts ScoreOptions) types.AgentCard {
	loopThreshold := opts.LoopThreshold
	if loopThreshold <= 0 {
		loopThreshold = 3
	}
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
			CurrentCmd:       `"starting session…"`,
			ImpliedObjective: "waiting for first prompt",
			Role:             "booting",
			S1Status:         "no_context",
			History:          []types.HistoryPoint{},
			S1BState:         "blind",
			Callout:          "no data",
			Tone:             "none",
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
	if repoFromFile == "" && parsed.ClaudeCWD != "" {
		repoFromFile = filepath.Base(parsed.ClaudeCWD)
	}
	repo := repoFromFile
	if proc != nil && proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
		repo = *proc.RepoFromCWD
	}
	if repo == "" {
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
	id := "file:" + hex.EncodeToString(h[:])[:8]
	sidebarLabel := fmt.Sprintf("%s · %s", agentLabel, repo)
	if proc != nil {
		psBadge = proc.PID
		pid := proc.PID
		pidPtr = &pid
		id = fmt.Sprintf("pid:%d", proc.PID)
		sidebarLabel = fmt.Sprintf("%s · PS %d", agentLabel, proc.PID)
	}

	stateText := buildSystemOneState(agentLabel, repo, parsed)
	hasContext := stateText != ""

	lookup := s1.LookupResult{Status: "no_context", History: []types.HistoryPoint{}}
	if hasContext && !opts.SkipS1 {
		turnHint := parsed.AssistantTurns
		if turnHint <= 0 {
			turnHint = 1
		}
		lookup = s1.GetCachedImpulse(id, stateText, s1.LookupOptions{
			Endpoint:      s1Endpoint,
			Model:         s1Model,
			ModelID:       s1ModelID,
			ProbeBank:     opts.S1ProbeBank,
			TurnHint:      turnHint,
			ContextTokens: parsed.LastTurnContextTokens,
		})
	}

	res := lookup.Result
	gateStopped := res != nil && res.GatePassed != nil && !*res.GatePassed
	s1Status := lookup.Status
	var pOneShot *float64
	var pPercent *int
	if res != nil && !gateStopped {
		pConf := res.PConfidence
		pPct := res.PPercent
		pOneShot = &pConf
		pPercent = &pPct
	} else if gateStopped {
		s1Status = "not_applicable"
	}

	callout := "no data"
	tone := "none"
	s1bState := "blind"

	if hasContext {
		s1bState = "not_done"
		if parsed.ConsecutiveErrors >= 2 || parsed.RepeatedCmds >= loopThreshold {
			s1bState = "done_wrong"
		} else if (parsed.LastStepType == "PLANNER_RESPONSE" || parsed.LastStepType == "assistant") &&
			parsed.ConsecutiveErrors == 0 &&
			len(parsed.CmdHistory) > 0 &&
			res != nil &&
			!gateStopped &&
			res.PConfidence >= 0.68 {
			s1bState = "done_correct"
		}

		if res != nil {
			callout = res.Callout
			tone = res.Tone
			if !gateStopped && (parsed.RepeatedCmds >= loopThreshold || parsed.ConsecutiveErrors >= 2) && tone != "bad" {
				callout = "loop alert!"
				tone = "bad"
			}
		} else if lookup.Status == "scoring" {
			callout = "probing…"
		} else if lookup.Status == "offline" {
			callout = "s1 offline"
		}
	}

	sumRaw := parsed.LatestSummary
	if sumRaw == "" {
		sumRaw = fmt.Sprintf("live tail (%d steps, %d tools)", parsed.StepsCount, len(parsed.ToolNames))
	}
	var cwdFull *string
	if proc != nil && proc.CWD != nil {
		cwdFull = proc.CWD
	} else if parsed.ClaudeCWD != "" {
		c := parsed.ClaudeCWD
		cwdFull = &c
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
		FilePath:         &fp,
		FileName:         filepath.Base(filePath),
		Repo:             repo,
		Header:           fmt.Sprintf("%s - %s - PS %d", agentLabel, repo, psBadge),
		SidebarLabel:     sidebarLabel,
		Summary:          Truncate(sumRaw, 44),
		PWD:              "in repo " + repo,
		CWDFull:          cwdFull,
		CurrentCmd:       curCmd,
		ImpliedObjective: ExtractImpliedObjective(objRaw, 44),
		Role:             inferRole(parsed.ToolNames, parsed.CmdHistory),
		POneShot:         pOneShot,
		PPercent:         pPercent,
		Impulse:          res,
		S1Status:         s1Status,
		S1Error:          lookup.Error,
		History:          lookup.History,
		StateText:        stateText,
		ScoreBreakdown:   buildScoreBreakdown(res, s1Endpoint, stateText),
		S1BState:         s1bState,
		Callout:          callout,
		Tone:             tone,
		LastActiveMs:     parsed.FileMtimeMs,
		ContextTokens:    parsed.LastTurnContextTokens,
		Metrics: types.AgentMetrics{
			Steps:         parsed.StepsCount,
			ToolCalls:     len(parsed.ToolNames),
			Errors:        parsed.ErrorCount,
			RepeatedCmds:  parsed.RepeatedCmds,
			CacheHitPct:   cacheHitPct,
			ContextTokens: parsed.LastTurnContextTokens,
			TotalTokens:   parsed.TotalInput + parsed.TotalCacheRead + parsed.TotalOutput,
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func ScoreLocalModelProcess(proc types.ProcessInfo, opts ScoreOptions) types.AgentCard {
	s1Endpoint := opts.S1Endpoint
	if s1Endpoint == "" {
		s1Endpoint = s1.EffectiveDefaultS1URL()
	}
	modelLabel := proc.ModelName
	if modelLabel == "" {
		modelLabel = proc.Kind
	}
	if modelLabel == "" {
		modelLabel = "local-model"
	}
	rssGB := fmt.Sprintf("%.1f", float64(proc.RSSMb)/1024.0)
	cpuStr := fmt.Sprintf("%.1f%% CPU", proc.CPUPct)
	memStr := fmt.Sprintf("%s GB RAM (%.0f%%)", rssGB, proc.MemPct)
	id := fmt.Sprintf("pid:%d", proc.PID)

	endpoint := "local runtime"
	if proc.Port != nil && *proc.Port > 0 {
		endpoint = fmt.Sprintf("127.0.0.1:%d", *proc.Port)
	}
	ctxInfo := ""
	ctxTokens := 0
	if proc.CtxSize != nil && *proc.CtxSize > 0 {
		ctxInfo = fmt.Sprintf(" · ctx %d", *proc.CtxSize)
		ctxTokens = *proc.CtxSize
	}

	cmdDisplay := fmt.Sprintf(`"%s"`, proc.Bin)
	if proc.ClientCommand != nil && *proc.ClientCommand != "" {
		cmdDisplay = `"` + Truncate(*proc.ClientCommand, 34) + `"`
	} else if ctxTokens > 0 {
		cmdDisplay = fmt.Sprintf(`"%s -c %d"`, proc.Bin, ctxTokens)
	}

	cpuVal := proc.CPUPct
	memVal := proc.MemPct
	rssVal := proc.RSSMb
	baseMetrics := types.AgentMetrics{
		ContextTokens: ctxTokens,
		CPUPct:        &cpuVal,
		MemPct:        &memVal,
		RSSMb:         &rssVal,
	}

	var cwdFull *string
	if proc.CWD != nil {
		cwdFull = proc.CWD
	} else if proc.ModelPath != nil {
		cwdFull = proc.ModelPath
	}

	lastActive := time.Now().UnixMilli()
	if proc.CPUPct < 5 {
		lastActive -= 5000
	}
	pid := proc.PID

	if proc.IsS1Server {
		s1b := "ready"
		if proc.CPUPct >= 5 {
			s1b = "probing"
		}
		return types.AgentCard{
			OK:               true,
			ID:               id,
			PID:              &pid,
			IsLive:           true,
			Category:         "local_model",
			Kind:             proc.Kind,
			FilePath:         proc.ModelPath,
			FileName:         "s1 engine · " + memStr,
			Repo:             modelLabel,
			Header:           fmt.Sprintf("%s - %s - PS %d", proc.Kind, modelLabel, proc.PID),
			SidebarLabel:     fmt.Sprintf("%s · PS %d", proc.Kind, proc.PID),
			Summary:          fmt.Sprintf("%s · %s · /v1/systemone", cpuStr, memStr),
			PWD:              endpoint + ctxInfo,
			CWDFull:          cwdFull,
			CurrentCmd:       cmdDisplay,
			ImpliedObjective: "scoring live agent impulse vectors",
			Role:             "s1 engine",
			S1Status:         "s1_engine",
			History:          []types.HistoryPoint{},
			S1BState:         s1b,
			Callout:          "s1 engine",
			Tone:             "none",
			LastActiveMs:     lastActive,
			ContextTokens:    ctxTokens,
			Metrics:          baseMetrics,
			UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
		}
	}

	lookup := s1.LookupResult{Status: "no_context", History: []types.HistoryPoint{}}
	if proc.CLIPrompt != nil && strings.TrimSpace(*proc.CLIPrompt) != "" {
		s1Model := opts.S1Model
		if s1Model == "" {
			s1Model = "clef-flash"
		}
		s1ModelID := opts.S1ModelID
		if s1ModelID == "" {
			s1ModelID = s1Model
		}
		lookup = s1.GetCachedImpulse(id, fmt.Sprintf("Local Model: %s\nPrompt:\n%s", modelLabel, strings.TrimSpace(*proc.CLIPrompt)), s1.LookupOptions{
			Endpoint:  s1Endpoint,
			Model:     s1Model,
			ModelID:   s1ModelID,
			ProbeBank: opts.S1ProbeBank,
			TurnHint:  1,
		})
	}

	res := lookup.Result
	var pOneShot *float64
	var pPercent *int
	gateStopped := res != nil && res.GatePassed != nil && !*res.GatePassed
	s1Status := lookup.Status
	callout := "no context"
	tone := "none"
	if res != nil && !gateStopped {
		pConf := res.PConfidence
		pPct := res.PPercent
		pOneShot = &pConf
		pPercent = &pPct
		callout = res.Callout
		tone = res.Tone
	} else if gateStopped {
		s1Status = "not_applicable"
		callout = res.Callout
		tone = res.Tone
	} else if lookup.Status == "scoring" {
		callout = "probing…"
	} else if lookup.Status == "offline" {
		callout = "s1 offline"
	}

	sumStr := fmt.Sprintf("%s · %s", cpuStr, memStr)
	if proc.Quantization != nil && *proc.Quantization != "" {
		sumStr += " · " + *proc.Quantization
	}
	objStr := "serving " + modelLabel + " locally"
	if proc.CLIPrompt != nil && strings.TrimSpace(*proc.CLIPrompt) != "" {
		objStr = *proc.CLIPrompt
	}
	s1b := "idle"
	if proc.CPUPct >= 5 {
		s1b = "generating"
	}

	return types.AgentCard{
		OK:               true,
		ID:               id,
		PID:              &pid,
		IsLive:           true,
		Category:         "local_model",
		Kind:             proc.Kind,
		FilePath:         proc.ModelPath,
		FileName:         strings.ToLower(proc.Kind) + " · " + memStr,
		Repo:             modelLabel,
		Header:           fmt.Sprintf("%s - %s - PS %d", proc.Kind, modelLabel, proc.PID),
		SidebarLabel:     fmt.Sprintf("%s · PS %d", proc.Kind, proc.PID),
		Summary:          sumStr,
		PWD:              endpoint + ctxInfo,
		CWDFull:          cwdFull,
		CurrentCmd:       cmdDisplay,
		ImpliedObjective: Truncate(objStr, 44),
		Role:             "local model",
		POneShot:         pOneShot,
		PPercent:         pPercent,
		Impulse:          res,
		S1Status:         s1Status,
		S1Error:          lookup.Error,
		History:          lookup.History,
		ScoreBreakdown:   buildScoreBreakdown(res, s1Endpoint, ""),
		S1BState:         s1b,
		Callout:          callout,
		Tone:             tone,
		LastActiveMs:     lastActive,
		ContextTokens:    ctxTokens,
		Metrics:          baseMetrics,
		UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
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
				LoopThreshold: opts.LoopThreshold,
				Kind:          t.Kind,
				SkipS1:        true,
			}),
		})
	}

	// 2-pass matching:
	// Pass 1: exact RepoFromCWD == transcript.Repo matches first so a session in ~
	// cannot steal a repo-matched process's transcript.
	matchedTranscriptIdx := make([]int, len(liveProcs))
	for i := range matchedTranscriptIdx {
		matchedTranscriptIdx[i] = -1
	}
	for i := range liveProcs {
		proc := liveProcs[i]
		if proc.Category == "local_model" {
			continue
		}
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
		if proc.Category == "local_model" || matchedTranscriptIdx[i] != -1 {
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

	agents := make([]types.AgentCard, 0, len(liveProcs)+len(opts.PinnedFiles))
	for i := range liveProcs {
		proc := liveProcs[i]
		if proc.Category == "local_model" {
			agents = append(agents, ScoreLocalModelProcess(proc, opts))
			continue
		}
		pOpts := opts
		pOpts.Proc = &proc
		pOpts.Kind = proc.Kind
		if idx := matchedTranscriptIdx[i]; idx != -1 {
			agents = append(agents, ScoreTranscriptFile(previews[idx].meta.FilePath, pOpts))
		} else {
			agents = append(agents, ScoreTranscriptFile("", pOpts))
		}
	}

	shownPaths := make(map[string]struct{})
	for _, a := range agents {
		if a.FilePath != nil {
			shownPaths[*a.FilePath] = struct{}{}
		}
	}
	for _, fp := range opts.PinnedFiles {
		if fp == "" {
			continue
		}
		if _, shown := shownPaths[fp]; shown {
			continue
		}
		if _, err := os.Stat(fp); err != nil {
			continue
		}
		shownPaths[fp] = struct{}{}
		pinOpts := opts
		pinOpts.Kind = "PIN"
		agents = append(agents, ScoreTranscriptFile(fp, pinOpts))
	}

	var s1Proc *types.ProcessInfo
	for i := range liveProcs {
		if liveProcs[i].IsS1Server {
			p := liveProcs[i]
			s1Proc = &p
			break
		}
	}

	return DiscoveryResult{
		Agents:    agents,
		LiveCount: len(liveProcs),
		S1Proc:    s1Proc,
		S1Server:  s1.GetQueueServerStatus(),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}
