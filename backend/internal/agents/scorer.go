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
	// Clean overflow safety cap (~4,000 tokens, half of Clef-Flash's -ub 8192 window).
	// Most sessions fit well below this after Split Human/Agent filtering with zero truncation.
	maxStateChars = 16000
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

// trimAtLineBoundary cleanly trims text to at most maxRunes without flattening newlines.
func trimAtLineBoundary(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	cut := string(runes[:maxRunes-1])
	if idx := strings.LastIndex(cut, "\n"); idx > len(cut)/2 {
		cut = cut[:idx]
	}
	return strings.TrimRight(cut, " \t\n") + "…"
}

type StateBuildOptions struct {
	UseStage1Filter bool
	EnqueueStage1   bool
	FilterEndpoint  string
	FilterModel     string
}

// BuildSystemOneStateWithDebug constructs the S1 `state` (context) kwarg using deterministic
// Split Human/Agent filtering (no Stage 1 S1 network filter).
func BuildSystemOneStateWithDebug(agentLabel, repo string, parsed *ParsedTranscript) types.S1ContextDebug {
	return BuildSystemOneStateWithOptions(agentLabel, repo, parsed, StateBuildOptions{})
}

// BuildSystemOneStateWithOptions constructs the S1 `state` (context) kwarg using the 2-stage
// Split Human vs. Agent filter pipeline:
//   - Human stream (H1-H2 + optional Stage 1 H3 load-bearing gate): strip XML wrappers and pasted
//     logs/slop, then keep only load-bearing user turns when Stage 1 filtering is enabled.
//   - Agent stream (A1, A3-A5 + Stage 1 A6 load-bearing gate when enabled, else A2 latest-only):
//     drop tool narration, strip file:// URLs and code/ASCII blocks, and keep all load-bearing
//     agent plans/findings so side answers never evict the active Pre-Flight Spec.
//   - Overflow guard (only if > maxStateChars): drop oldest human turns cleanly at turn boundaries.
func BuildSystemOneStateWithOptions(agentLabel, repo string, parsed *ParsedTranscript, opts StateBuildOptions) types.S1ContextDebug {
	dbg := types.S1ContextDebug{
		OK:             true,
		Repo:           repo,
		Model:          "clef-flash",
		QuestionKey:    "godspeed",
		QuestionPrompt: s1.GodspeedPrompt,
		BudgetChars:    maxStateChars,
		Events:         []types.S1FilterEvent{},
	}
	if parsed == nil || len(parsed.UserPrompts) == 0 {
		return dbg
	}

	probeOpts := s1.ProbeOptions{
		Endpoint: opts.FilterEndpoint,
		Model:    opts.FilterModel,
	}

	// 1. Human stream (H1-H2 + optional Stage 1 H3 load-bearing gate).
	var totalH1, totalH2 int
	var humanLines []string
	for i, rawPrompt := range parsed.UserPrompts {
		rawLen := len([]rune(rawPrompt))
		dbg.HumanRawChars += rawLen
		clean, sH1, sH2 := FilterHumanPrompt(rawPrompt)
		totalH1 += sH1
		totalH2 += sH2
		if clean == "" {
			continue
		}
		if opts.UseStage1Filter {
			score, known := s1.LookupTurnLoadBearing("user", clean, probeOpts, opts.EnqueueStage1)
			if !known {
				dbg.PendingFilterCount++
			} else if !score.Keep {
				dbg.Events = append(dbg.Events, types.S1FilterEvent{
					Rule:       "H3",
					Kind:       "dropped",
					Summary:    fmt.Sprintf("Stage 1 dropped non-load-bearing user turn U%d (%.0f%%)", i+1, score.Score*100),
					SavedRunes: len([]rune(clean)),
				})
				continue
			}
		}
		humanLines = append(humanLines, fmt.Sprintf("U%d: %s", i+1, clean))
	}
	if len(humanLines) == 0 && dbg.PendingFilterCount == 0 {
		return dbg
	}
	dbg.HumanTurns = len(humanLines)
	if totalH1 > 0 {
		dbg.Events = append(dbg.Events, types.S1FilterEvent{
			Rule:       "H1",
			Kind:       "filtered",
			Summary:    "Stripped XML/harness wrappers from human prompts",
			SavedRunes: totalH1,
		})
	}
	if totalH2 > 0 {
		dbg.Events = append(dbg.Events, types.S1FilterEvent{
			Rule:       "H2",
			Kind:       "filtered",
			Summary:    "Collapsed pasted AI slop / terminal logs in human prompts",
			SavedRunes: totalH2,
		})
	}

	// 2. Agent stream (A1, A3-A5 + Stage 1 A6 load-bearing gate when enabled).
	if parsed.NarrationChars > 0 {
		dbg.AgentRawChars += parsed.NarrationChars
		dbg.Events = append(dbg.Events, types.S1FilterEvent{
			Rule:       "A1",
			Kind:       "filtered",
			Summary:    "Dropped intermediate tool-calling narration",
			SavedRunes: parsed.NarrationChars,
		})
	}

	var agentOut string
	if opts.UseStage1Filter {
		// Collect all non-empty assistant replies in chronological order; Stage 1 decides which survive.
		var rawReplies []string
		for _, ex := range parsed.RecentExchanges {
			if a := strings.TrimSpace(ex.Assistant); a != "" {
				rawReplies = append(rawReplies, a)
			}
		}
		if lat := strings.TrimSpace(parsed.LatestAssistantNote); lat != "" {
			if len(rawReplies) == 0 || rawReplies[len(rawReplies)-1] != lat {
				rawReplies = append(rawReplies, lat)
			}
		}

		var totalA3, totalA4 int
		var keptReplies []string
		for i, rawReply := range rawReplies {
			dbg.AgentRawChars += len([]rune(rawReply))
			filtered, sA3, sA4 := FilterAgentNote(rawReply)
			totalA3 += sA3
			totalA4 += sA4
			if filtered == "" {
				continue
			}
			score, known := s1.LookupTurnLoadBearing("agent", filtered, probeOpts, opts.EnqueueStage1)
			if !known {
				dbg.PendingFilterCount++
			} else if !score.Keep {
				dbg.Events = append(dbg.Events, types.S1FilterEvent{
					Rule:       "A6",
					Kind:       "dropped",
					Summary:    fmt.Sprintf("Stage 1 dropped non-load-bearing agent reply A%d (%.0f%%)", i+1, score.Score*100),
					SavedRunes: len([]rune(filtered)),
				})
				continue
			}
			keptReplies = append(keptReplies, fmt.Sprintf("A%d: %s", i+1, filtered))
		}
		if totalA3 > 0 {
			dbg.Events = append(dbg.Events, types.S1FilterEvent{
				Rule:       "A3",
				Kind:       "filtered",
				Summary:    "Stripped file:// link URL bloat from agent responses",
				SavedRunes: totalA3,
			})
		}
		if totalA4 > 0 {
			dbg.Events = append(dbg.Events, types.S1FilterEvent{
				Rule:       "A4",
				Kind:       "filtered",
				Summary:    "Stripped fenced code blocks / ASCII wireframes from agent responses",
				SavedRunes: totalA4,
			})
		}
		if len(keptReplies) > 0 {
			agentOut = "Agent Context (Filtered):\n" + strings.Join(keptReplies, "\n\n")
		}
	} else {
		// Deterministic mode (no Stage 1 S1 server): keep latest substantive reply (A2).
		activePlanRaw := strings.TrimSpace(parsed.LatestAssistantNote)
		if activePlanRaw == "" {
			for i := len(parsed.RecentExchanges) - 1; i >= 0; i-- {
				if a := strings.TrimSpace(parsed.RecentExchanges[i].Assistant); a != "" {
					activePlanRaw = a
					break
				}
			}
		}

		var priorAgentDropped int
		seenActive := false
		for i := len(parsed.RecentExchanges) - 1; i >= 0; i-- {
			a := strings.TrimSpace(parsed.RecentExchanges[i].Assistant)
			if a == "" {
				continue
			}
			if !seenActive && a == activePlanRaw {
				seenActive = true
				continue
			}
			priorAgentDropped += len([]rune(a))
		}
		if priorAgentDropped > 0 {
			dbg.AgentRawChars += priorAgentDropped
			dbg.Events = append(dbg.Events, types.S1FilterEvent{
				Rule:       "A2",
				Kind:       "filtered",
				Summary:    "Dropped superseded prior assistant replies (kept latest only)",
				SavedRunes: priorAgentDropped,
			})
		}

		if activePlanRaw != "" {
			dbg.AgentRawChars += len([]rune(activePlanRaw))
			filteredPlan, sA3, sA4 := FilterAgentNote(activePlanRaw)
			if sA3 > 0 {
				dbg.Events = append(dbg.Events, types.S1FilterEvent{
					Rule:       "A3",
					Kind:       "filtered",
					Summary:    "Stripped file:// link URL bloat from agent response",
					SavedRunes: sA3,
				})
			}
			if sA4 > 0 {
				dbg.Events = append(dbg.Events, types.S1FilterEvent{
					Rule:       "A4",
					Kind:       "filtered",
					Summary:    "Stripped fenced code blocks / ASCII wireframes from agent response",
					SavedRunes: sA4,
				})
			}
			if filteredPlan != "" {
				agentOut = "Agent Context (Filtered):\n" + filteredPlan
			}
		}
	}

	// A5: omit duplicate Evaluation Focus & Telemetry counter spam; keep compact Files footprint only.
	header := fmt.Sprintf("Repo: %s (%s)", repo, agentLabel)
	var filesBlock string
	if len(parsed.UniqueFilesWritten) > 0 || len(parsed.UniqueFilesRead) > 0 {
		written := parsed.UniqueFilesWritten
		if len(written) > 12 {
			written = written[len(written)-12:]
		}
		read := parsed.UniqueFilesRead
		if len(read) > 12 {
			read = read[len(read)-12:]
		}
		var fpParts []string
		if len(read) > 0 {
			fpParts = append(fpParts, "read=["+strings.Join(read, ", ")+"]")
		}
		if len(written) > 0 {
			fpParts = append(fpParts, "edited=["+strings.Join(written, ", ")+"]")
		}
		filesBlock = "Files: " + strings.Join(fpParts, " | ")
	}

	// 3. Overflow safety guard (zero compression; only trim oldest human turns if total > maxStateChars).
	assemble := func(hLines []string, aBlock string) string {
		var parts []string
		parts = append(parts, header)
		if len(hLines) > 0 {
			label := fmt.Sprintf("Human Context (U1–U%d):", len(humanLines))
			if len(hLines) < len(humanLines) {
				startTurn := len(humanLines) - len(hLines) + 1
				label = fmt.Sprintf("Human Context (U%d–U%d of %d):", startTurn, len(humanLines), len(humanLines))
			}
			parts = append(parts, label+"\n"+strings.Join(hLines, "\n\n"))
		}
		if aBlock != "" {
			parts = append(parts, aBlock)
		}
		if filesBlock != "" {
			parts = append(parts, filesBlock)
		}
		return strings.Join(parts, "\n\n")
	}

	keptHuman := append([]string(nil), humanLines...)
	combined := assemble(keptHuman, agentOut)

	for len([]rune(combined)) > maxStateChars && len(keptHuman) > 1 {
		keptHuman = keptHuman[1:]
		dbg.DroppedTurns++
		dbg.Truncated = true
		combined = assemble(keptHuman, agentOut)
	}
	if dbg.DroppedTurns > 0 {
		dbg.Events = append(dbg.Events, types.S1FilterEvent{
			Rule:       "OVERFLOW",
			Kind:       "dropped",
			Summary:    fmt.Sprintf("Budget cap (%d runes) trimmed %d oldest human turn(s)", maxStateChars, dbg.DroppedTurns),
			SavedRunes: 0,
		})
	}

	// Last-resort line-boundary trim if a single turn + plan alone exceeds maxStateChars.
	if len([]rune(combined)) > maxStateChars && agentOut != "" {
		excess := len([]rune(combined)) - maxStateChars
		agentRunes := len([]rune(agentOut))
		if agentRunes-excess >= 400 {
			agentOut = trimAtLineBoundary(agentOut, agentRunes-excess)
			dbg.Truncated = true
			combined = assemble(keptHuman, agentOut)
		}
	}
	if len([]rune(combined)) > maxStateChars {
		combined = trimAtLineBoundary(combined, maxStateChars)
		dbg.Truncated = true
	}

	dbg.StateText = combined
	dbg.HumanKeptChars = len([]rune(strings.Join(keptHuman, "\n\n")))
	dbg.AgentKeptChars = len([]rune(agentOut))
	dbg.TotalChars = len([]rune(combined))
	dbg.EstTokens = (dbg.TotalChars + 3) / 4
	return dbg
}

func buildSystemOneState(agentLabel, repo string, parsed *ParsedTranscript) string {
	return BuildSystemOneStateWithDebug(agentLabel, repo, parsed).StateText
}

// BuildS1DebugForTranscript builds the live S1 kwargs diagnostic payload for a transcript file
// without enqueueing a new S1 probe.
func BuildS1DebugForTranscript(filePath string, proc *types.ProcessInfo, s1Endpoint string) types.S1ContextDebug {
	parsed := ParseTranscriptCached(filePath)
	if parsed == nil {
		return types.S1ContextDebug{
			OK:             false,
			Model:          "clef-flash",
			QuestionKey:    "godspeed",
			QuestionPrompt: s1.GodspeedPrompt,
			BudgetChars:    maxStateChars,
			S1Status:       "no_context",
			Error:          "transcript not found",
		}
	}

	repo := extractRepoFromPaths(parsed.SeenPaths)
	if proc != nil && proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
		repo = *proc.RepoFromCWD
	}
	kind := "AGY"
	if proc != nil && proc.Kind != "" {
		kind = proc.Kind
	}
	agentLabel := humanizeModel(parsed.LatestModel, kind)
	filterEndpoint := s1Endpoint
	if envFilter := strings.TrimSpace(os.Getenv("ILLUMINATE_S1_FILTER_URL")); envFilter != "" {
		filterEndpoint = envFilter
	}
	dbg := BuildSystemOneStateWithOptions(agentLabel, repo, parsed, StateBuildOptions{
		UseStage1Filter: parsed.HasPray,
		EnqueueStage1:   false,
		FilterEndpoint:  filterEndpoint,
		FilterModel:     "clef-flash",
	})
	dbg.ConversationID = ExtractConversationID(filePath)
	if proc != nil {
		pid := proc.PID
		dbg.PID = &pid
	}

	// Attach cached S1 score metadata if already evaluated.
	if dbg.StateText == "" {
		dbg.S1Status = "no_context"
		return dbg
	}
	s1Key := s1CacheKey(dbg.ConversationID, filePath, "")
	var lookup s1.LookupResult
	if dbg.PendingFilterCount > 0 {
		lookup = s1.PeekLastImpulse(s1Key)
	} else {
		lookup = s1.GetCachedImpulse(s1Key, dbg.StateText, s1.LookupOptions{
			Endpoint:      s1Endpoint,
			Model:         "clef-flash",
			ModelID:       "clef-flash",
			TurnHint:      parsed.AssistantTurns,
			ContextTokens: parsed.LastTurnContextTokens,
		})
	}
	dbg.S1Status = lookup.Status
	if lookup.Result != nil {
		p := lookup.Result.PPercent
		dbg.PPercent = &p
		dbg.InputTokens = lookup.Result.InputTokens
		dbg.LatencyMs = lookup.Result.LatencyMs
		if lookup.Result.Model != "" {
			dbg.Model = lookup.Result.Model
		}
	}
	return dbg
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
		var convID string
		if proc != nil {
			convID = proc.ActiveConversationID
		}
		return types.AgentCard{
			OK:               true,
			ID:               id,
			PID:              pidPtr,
			IsLive:           proc != nil,
			Kind:             kind,
			ConversationID:   convID,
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

	filterEndpoint := s1Endpoint
	if envFilter := strings.TrimSpace(os.Getenv("ILLUMINATE_S1_FILTER_URL")); envFilter != "" {
		filterEndpoint = envFilter
	}
	inActivePray := parsed.HasPray && !parsed.HasGodspeed && !parsed.HasFin
	stateDbg := BuildSystemOneStateWithOptions(agentLabel, repo, parsed, StateBuildOptions{
		UseStage1Filter: inActivePray && !opts.SkipS1,
		EnqueueStage1:   inActivePray && !opts.SkipS1,
		FilterEndpoint:  filterEndpoint,
		FilterModel:     s1Model,
	})
	stateText := stateDbg.StateText
	hasContext := stateText != ""

	lookup := s1.LookupResult{Status: "no_context", History: []types.HistoryPoint{}}
	if !parsed.HasPray {
		lookup.Status = "idle"
	} else if !inActivePray {
		// Once deterministically in /godspeed or /fin, preserve the last S1 score/history
		// without enqueueing new S1 scoring work.
		lookup = s1.PeekLastImpulse(s1Key)
		if lookup.Result != nil && lookup.Status == "updating" {
			lookup.Status = "ready"
		}
	} else if !opts.SkipS1 && stateDbg.PendingFilterCount > 0 {
		lookup = s1.PeekLastImpulse(s1Key)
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

	// Separate orthogonal out-of-date detector: true when in active PRAY and the
	// displayed S1 score is behind the latest transcript (queued, filtering, scoring, or offline).
	isOutOfDate := false
	if inActivePray && !opts.SkipS1 && hasContext {
		if stateDbg.PendingFilterCount > 0 || lookup.Status == "updating" || lookup.Status == "scoring" {
			isOutOfDate = true
		} else if lookup.Status == "offline" {
			if res == nil || res.EvaluatedAt == "" {
				isOutOfDate = true
			} else if evalTs, err := time.Parse(time.RFC3339, res.EvaluatedAt); err == nil && parsed.FileMtimeMs > evalTs.UnixMilli()+1500 {
				isOutOfDate = true
			}
		}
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
		InGodspeed:       parsed.HasGodspeed,
		CTAReady:         ctaReady,
		IsOutOfDate:      isOutOfDate,
		IsCompleted:      parsed.HasFin,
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

// matchProcsToTranscripts binds live CLI processes to their active transcript paths.
// Pass 0 (exact): for AGY processes inspected by lsof, bind strictly to the open
// presence/<id>.lock or conversations/<id>.db conversation (or empty if freshly /cleared
// with no active conversation or no transcript written yet — never steal an old transcript).
// Pass 1 & 2 (fallback): only for processes without lsof conversation inspection.
func matchProcsToTranscripts(
	liveProcs []types.ProcessInfo,
	transcripts []TranscriptMeta,
	resolveByConv func(string) string,
) []string {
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

	matchedPaths := make([]string, len(liveProcs))
	resolved := make([]bool, len(liveProcs))

	// Pass 0: exact active conversation ID from lsof.
	for i := range liveProcs {
		proc := liveProcs[i]
		if proc.ActiveConversationID != "" {
			resolved[i] = true
			for idx := range previews {
				if previews[idx].meta.SessionID == proc.ActiveConversationID {
					previews[idx].claimed = true
					matchedPaths[i] = previews[idx].meta.FilePath
					break
				}
			}
			if matchedPaths[i] == "" && resolveByConv != nil {
				matchedPaths[i] = resolveByConv(proc.ActiveConversationID)
			}
			continue
		}
		// If lsof inspected a live AGY process and it has no open presence/conversations fd,
		// it is sitting at a blank or freshly /cleared prompt — do not attach a stale transcript.
		if proc.Kind == "AGY" && proc.LsofInspected {
			resolved[i] = true
		}
	}

	// Pass 1: exact RepoFromCWD == transcript.Repo matches first (for unresolved procs only).
	for i := range liveProcs {
		if resolved[i] {
			continue
		}
		proc := liveProcs[i]
		if proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
			for idx := range previews {
				if !previews[idx].claimed && previews[idx].meta.Kind == proc.Kind && previews[idx].preview.Repo == *proc.RepoFromCWD {
					previews[idx].claimed = true
					matchedPaths[i] = previews[idx].meta.FilePath
					resolved[i] = true
					break
				}
			}
		}
	}

	// Pass 2: assign remaining unclaimed transcripts to remaining unresolved processes by kind.
	for i := range liveProcs {
		if resolved[i] {
			continue
		}
		proc := liveProcs[i]
		for idx := range previews {
			if !previews[idx].claimed && previews[idx].meta.Kind == proc.Kind {
				previews[idx].claimed = true
				matchedPaths[i] = previews[idx].meta.FilePath
				resolved[i] = true
				break
			}
		}
	}

	return matchedPaths
}

// DiscoverySnapshot holds the result of a slow OS/filesystem discovery pass
// (ps aux, lsof, transcript directory walk, PID-to-transcript matching, and S1 process check).
type DiscoverySnapshot struct {
	LiveProcs    []types.ProcessInfo
	MatchedPaths []string
	S1Proc       *types.ProcessInfo
	CapturedAt   time.Time
}

// DiscoverSnapshot executes the slow OS/filesystem discovery pass.
func DiscoverSnapshot(s1Endpoint string) DiscoverySnapshot {
	liveProcs := FindAgents()
	transcripts := DiscoverAllTranscripts()
	matchedPaths := matchProcsToTranscripts(liveProcs, transcripts, ResolveTranscriptByConversation)
	s1Proc := s1.FindS1Process(s1Endpoint, nil)
	return DiscoverySnapshot{
		LiveProcs:    liveProcs,
		MatchedPaths: matchedPaths,
		S1Proc:       s1Proc,
		CapturedAt:   time.Now(),
	}
}

// ScoreFromSnapshot executes the fast deterministic path: re-stats/re-parses only the
// already-matched transcript files (using mtime+size cache) and reads cached S1 status.
func ScoreFromSnapshot(snap DiscoverySnapshot, opts ScoreOptions) DiscoveryResult {
	agents := make([]types.AgentCard, 0, len(snap.LiveProcs))
	for i := range snap.LiveProcs {
		proc := snap.LiveProcs[i]
		fp := ""
		if i < len(snap.MatchedPaths) {
			fp = snap.MatchedPaths[i]
		}
		if fp == "" && proc.ActiveConversationID != "" {
			fp = ResolveTranscriptByConversation(proc.ActiveConversationID)
		}
		pOpts := opts
		pOpts.Proc = &proc
		pOpts.Kind = proc.Kind
		agents = append(agents, ScoreTranscriptFile(fp, pOpts))
	}

	return DiscoveryResult{
		Agents:    agents,
		LiveCount: len(snap.LiveProcs),
		S1Proc:    snap.S1Proc,
		S1Server:  s1.GetQueueServerStatus(),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func DiscoverAgents(opts ScoreOptions) DiscoveryResult {
	return ScoreFromSnapshot(DiscoverSnapshot(opts.S1Endpoint), opts)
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
