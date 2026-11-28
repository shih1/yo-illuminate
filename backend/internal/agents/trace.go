package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

// ResolveTranscriptByConversation locates the agy transcript JSONL for a conversation ID.
func ResolveTranscriptByConversation(convID string) string {
	id := strings.TrimSpace(convID)
	if id == "" || strings.Contains(id, "/") || strings.Contains(id, "..") {
		return ""
	}
	logsDir := filepath.Join(s1.AppPaths.BrainDir, id, ".system_generated", "logs")
	for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
		cand := filepath.Join(logsDir, name)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

// LoadTurnTrace parses an agy transcript into turn-by-turn spans for the local Braintrust-style viewer.
func LoadTurnTrace(filePath string) (*types.TraceResponse, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var turns []types.TraceTurn
	var cur *types.TraceTurn
	var pendingSpanIdx []int
	var seenPaths []string

	flush := func() {
		if cur != nil {
			if cur.ToolSpans == nil {
				cur.ToolSpans = []types.TraceToolSpan{}
			}
			turns = append(turns, *cur)
			cur = nil
			pendingSpanIdx = nil
		}
	}

	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var step map[string]any
		if json.Unmarshal([]byte(line), &step) != nil {
			continue
		}
		stepType := strField(step, "type")
		status := strField(step, "status")
		createdAt := strField(step, "created_at")

		if stepType == "USER_INPUT" {
			prompt := CleanUserPrompt(strField(step, "content"))
			if prompt == "" {
				continue
			}
			flush()
			cur = &types.TraceTurn{
				TurnIndex:  len(turns) + 1,
				Timestamp:  createdAt,
				UserPrompt: prompt,
				ToolSpans:  []types.TraceToolSpan{},
			}
			continue
		}

		if cur == nil {
			continue
		}

		if status == "ERROR" {
			cur.ErrorCount++
		}

		if stepType == "PLANNER_RESPONSE" {
			if m := strField(step, "model"); m != "" {
				cur.Model = m
			}
			if inp, ok := numField(step, "input_tokens"); ok {
				cur.InputTokens += inp
			}
			if cache, ok := numField(step, "cache_read_tokens"); ok {
				cur.CacheReadTokens += cache
			}
			if outTok, ok := numField(step, "output_tokens"); ok {
				cur.OutputTokens += outTok
			}
			if note := strings.TrimSpace(strField(step, "content")); note != "" {
				if cur.AssistantOutput != "" {
					cur.AssistantOutput += "\n\n" + note
				} else {
					cur.AssistantOutput = note
				}
			}
			if tcs, ok := step["tool_calls"].([]any); ok {
				for _, rawTC := range tcs {
					tc, ok := rawTC.(map[string]any)
					if !ok {
						continue
					}
					name := strField(tc, "name")
					if name == "" {
						continue
					}
					args, _ := tc["args"].(map[string]any)
					if args == nil {
						args, _ = tc["arguments"].(map[string]any)
					}
					if p := strField(args, "Path"); p != "" {
						seenPaths = append(seenPaths, p)
					}
					argsBytes, _ := json.Marshal(args)
					span := types.TraceToolSpan{
						Name:        name,
						Summary:     strings.Trim(formatToolCmd(name, args), `"`),
						ArgsPreview: Truncate(string(argsBytes), 220),
						Status:      "DONE",
						StartedAt:   createdAt,
					}
					cur.ToolSpans = append(cur.ToolSpans, span)
					pendingSpanIdx = append(pendingSpanIdx, len(cur.ToolSpans)-1)
				}
			}
			continue
		}

		if stepType == "GENERIC" && len(pendingSpanIdx) > 0 {
			idx := pendingSpanIdx[0]
			pendingSpanIdx = pendingSpanIdx[1:]
			cur.ToolSpans[idx].Status = status
			cur.ToolSpans[idx].CompletedAt = createdAt
			if outText := strings.TrimSpace(strField(step, "content")); outText != "" {
				cur.ToolSpans[idx].OutputPreview = TruncateHeadTail(outText, 360, 0.5)
			}
		}
	}
	flush()

	if turns == nil {
		turns = []types.TraceTurn{}
	}
	repo := extractRepoFromPaths(seenPaths)
	return &types.TraceResponse{
		OK:             true,
		ConversationID: ExtractConversationID(filePath),
		TranscriptPath: filePath,
		Repo:           repo,
		Turns:          turns,
	}, nil
}

// ScorePIDSync locates a live agy PID, builds its Clef-Flash state, and runs a synchronous probe.
func ScorePIDSync(pid int) (*types.PIDScoreResult, error) {
	filePath, proc := FindTranscriptForPID(pid)
	if proc == nil {
		return nil, fmt.Errorf("PID %d is not a running agy process", pid)
	}
	if filePath == "" {
		return nil, fmt.Errorf("no agy transcript matched for PID %d", pid)
	}
	parsed := ParseTranscriptCached(filePath)
	if parsed == nil {
		return nil, fmt.Errorf("failed to parse transcript %s", filePath)
	}
	repo := extractRepoFromPaths(parsed.SeenPaths)
	if proc.RepoFromCWD != nil && *proc.RepoFromCWD != "" {
		repo = *proc.RepoFromCWD
	}
	if repo == "" {
		repo = "workspace"
	}
	agentLabel := humanizeModel(parsed.LatestModel, "AGY")
	stateText := buildSystemOneState(agentLabel, repo, parsed)
	if stateText == "" {
		return nil, fmt.Errorf("PID %d has no user prompt context yet", pid)
	}

	res, err := s1.ProbeSystemOne(stateText, s1.ProbeOptions{
		Endpoint: s1.EffectiveDefaultS1URL(),
		Model:    "clef-flash",
	})
	if err != nil {
		return nil, err
	}
	return &types.PIDScoreResult{
		OK:               true,
		PID:              pid,
		Repo:             repo,
		ConversationID:   ExtractConversationID(filePath),
		PPercent:         res.PPercent,
		PConfidence:      res.PConfidence,
		CTAReady:         res.PPercent >= CTAReadyPct,
		Model:            res.Model,
		InputTokens:      res.InputTokens,
		LatencyMs:        res.LatencyMs,
		StateChars:       len([]rune(stateText)),
		HumanPhraseCount: CountHumanPhrases(parsed.UserPrompts),
	}, nil
}
