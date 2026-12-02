package daemon

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/agents"
	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

const (
	s2WhyQuestion      = "Why is the pray bar not higher?"
	s2PeriodicInterval = 60 * time.Second
	s2RunTimeout       = 65 * time.Second
)

type s2WhyEntry struct {
	status        string // "idle" | "running" | "ready" | "error"
	answer        string
	errMsg        string
	stateHash     string
	pPercent      *int
	trigger       string
	agentLabel    string
	latencyMs     *int64
	startedAt     time.Time
	updatedAt     time.Time
}

var (
	s2Mu          sync.Mutex
	s2Entries     = make(map[string]*s2WhyEntry)
	s2ActiveRuns  = 0
	s2Now         = time.Now
	s2RunIsolated = defaultRunIsolatedS2Agent
)

func s2SessionKey(convID, filePath string) string {
	if cid := strings.TrimSpace(convID); cid != "" {
		return "conv:" + cid
	}
	h := sha1.Sum([]byte(strings.TrimSpace(filePath)))
	return "file:" + hex.EncodeToString(h[:])[:12]
}

func s2StateHash(stateText string) string {
	h := sha1.Sum([]byte(strings.TrimSpace(stateText)))
	return hex.EncodeToString(h[:])
}

func s2AgentDisplayLabel() string {
	if m := strings.TrimSpace(os.Getenv("ILLUMINATE_S2_MODEL")); m != "" {
		return "agy:" + m + " (isolated)"
	}
	return "agy (isolated)"
}

// BuildS2WhyPrompt constructs the prompt sent to the isolated System 2 agent.
func BuildS2WhyPrompt(stateText string, pPercent *int) string {
	scoreLine := "currently unscored (System 1 has not produced a score yet)"
	guidance := "Answer concisely: Why is the pray bar not higher?"
	if pPercent != nil {
		scoreLine = fmt.Sprintf("%d%% (Godspeed ready threshold: %d%%)", *pPercent, agents.CTAReadyPct)
		if *pPercent >= agents.CTAReadyPct {
			guidance = fmt.Sprintf("The pray bar is already at %d%% (at or above the %d%% ready threshold). Note any minor remaining gaps or risks worth confirming before /godspeed, or confirm it looks ready.", *pPercent, agents.CTAReadyPct)
		}
	}

	return fmt.Sprintf(
		"You are an isolated System 2 diagnostic reviewer for Illuminate. "+
			"Do not call any tools, read files, or run commands. Answer strictly from the System 1 context provided below.\n\n"+
			"Current Pray Bar (Godspeed readiness) score: %s\n"+
			"System 1 evaluates this context against the question:\n\"%s\"\n\n"+
			"%s\n\n"+
			"Keep the response short, plain text (no markdown code fences), and directly actionable:\n"+
			"Gaps holding the score back:\n"+
			"- 2 to 4 concise bullets citing specific missing details, ambiguities, unverified steps, or risks from the context.\n\n"+
			"Highest-leverage next prompt:\n"+
			"1 to 2 concrete sentences or questions the human can send right now to raise the pray bar toward %d%%+.\n\n"+
			"--- SYSTEM 1 CONTEXT (state) ---\n%s\n--- END CONTEXT ---",
		scoreLine,
		s1.GodspeedPrompt,
		guidance,
		agents.CTAReadyPct,
		strings.TrimSpace(stateText),
	)
}

func defaultRunIsolatedS2Agent(ctx context.Context, prompt string) (string, error) {
	args := []string{
		"--disable-slash-commands",
		"--effort", "low",
		"--print-timeout", "60s",
		"--output-format", "text",
	}
	if model := strings.TrimSpace(os.Getenv("ILLUMINATE_S2_MODEL")); model != "" {
		args = append(args, "--model", model)
	}
	args = append(args, "-p", prompt)

	cmd := exec.CommandContext(ctx, "agy", args...)
	cmd.Dir = os.TempDir()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	outStr := strings.TrimSpace(stdout.String())
	errStr := strings.TrimSpace(stderr.String())
	if err != nil {
		if errStr != "" {
			if len(errStr) > 260 {
				errStr = errStr[:260] + "…"
			}
			return "", fmt.Errorf("%v: %s", err, errStr)
		}
		return "", err
	}
	if outStr == "" {
		if errStr != "" {
			return "", fmt.Errorf("isolated agy returned empty output: %s", errStr)
		}
		return "", fmt.Errorf("isolated agy returned empty output")
	}
	return outStr, nil
}

// GetOrTriggerS2Why returns the current System 2 diagnosis for a session and optionally
// kicks off an isolated background agy run when autoTrigger (periodic) or forceTrigger (manual) is set.
func GetOrTriggerS2Why(dbg types.S1ContextDebug, filePath string, autoTrigger, forceTrigger bool) types.S2WhyResponse {
	base := types.S2WhyResponse{
		OK:              true,
		PID:             dbg.PID,
		ConversationID:  dbg.ConversationID,
		Repo:            dbg.Repo,
		Question:        s2WhyQuestion,
		CurrentPPercent: dbg.PPercent,
		Agent:           s2AgentDisplayLabel(),
	}

	stateText := strings.TrimSpace(dbg.StateText)
	if stateText == "" {
		base.Status = "no_context"
		base.Error = "no S1 context available yet"
		return base
	}

	key := s2SessionKey(dbg.ConversationID, filePath)
	curHash := s2StateHash(stateText)
	now := s2Now()

	var shouldLaunch bool
	var launchTrigger string
	var pCopy *int
	if dbg.PPercent != nil {
		v := *dbg.PPercent
		pCopy = &v
	}

	s2Mu.Lock()
	entry, ok := s2Entries[key]
	if !ok {
		entry = &s2WhyEntry{status: "idle", agentLabel: s2AgentDisplayLabel()}
		s2Entries[key] = entry
	}

	if entry.status != "running" {
		if forceTrigger {
			shouldLaunch = true
			launchTrigger = "manual"
		} else if autoTrigger && s2ActiveRuns == 0 {
			neverRan := entry.startedAt.IsZero()
			cooldownElapsed := now.Sub(entry.startedAt) >= s2PeriodicInterval
			contextChanged := entry.stateHash != curHash
			if neverRan || (cooldownElapsed && contextChanged) {
				shouldLaunch = true
				launchTrigger = "periodic"
			}
		}
	}

	if shouldLaunch {
		entry.status = "running"
		entry.errMsg = ""
		entry.trigger = launchTrigger
		entry.agentLabel = s2AgentDisplayLabel()
		entry.startedAt = now
		s2ActiveRuns++
	}

	resp := buildS2WhyResponseLocked(base, entry, curHash, now)
	s2Mu.Unlock()

	if shouldLaunch {
		prompt := BuildS2WhyPrompt(stateText, pCopy)
		go runS2Job(key, curHash, pCopy, prompt)
	}

	return resp
}

func runS2Job(key, stateHash string, pCopy *int, prompt string) {
	t0 := s2Now()
	ctx, cancel := context.WithTimeout(context.Background(), s2RunTimeout)
	defer cancel()

	answer, err := s2RunIsolated(ctx, prompt)
	latMs := s2Now().Sub(t0).Milliseconds()
	doneAt := s2Now()

	s2Mu.Lock()
	defer s2Mu.Unlock()
	if s2ActiveRuns > 0 {
		s2ActiveRuns--
	}
	entry, ok := s2Entries[key]
	if !ok {
		return
	}
	entry.latencyMs = &latMs
	entry.updatedAt = doneAt
	if err != nil {
		entry.status = "error"
		entry.errMsg = err.Error()
		return
	}
	entry.status = "ready"
	entry.answer = answer
	entry.errMsg = ""
	entry.stateHash = stateHash
	entry.pPercent = pCopy
}

func buildS2WhyResponseLocked(base types.S2WhyResponse, entry *s2WhyEntry, curHash string, now time.Time) types.S2WhyResponse {
	out := base
	out.Status = entry.status
	out.Answer = entry.answer
	out.Error = entry.errMsg
	out.PPercent = entry.pPercent
	out.Trigger = entry.trigger
	if entry.agentLabel != "" {
		out.Agent = entry.agentLabel
	}
	out.LatencyMs = entry.latencyMs
	if !entry.updatedAt.IsZero() {
		out.UpdatedAt = entry.updatedAt.UTC().Format(time.RFC3339)
	}
	if entry.stateHash != "" && entry.stateHash != curHash {
		out.Stale = true
	}
	if !entry.startedAt.IsZero() && entry.status != "running" {
		rem := s2PeriodicInterval - now.Sub(entry.startedAt)
		if rem > 0 {
			out.NextAutoSec = int(rem.Seconds()) + 1
		}
	}
	return out
}

func resetS2WhyForTest() {
	s2Mu.Lock()
	defer s2Mu.Unlock()
	s2Entries = make(map[string]*s2WhyEntry)
	s2ActiveRuns = 0
}
