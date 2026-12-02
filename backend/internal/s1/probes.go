package s1

import (
	"math"
	"time"

	"yo-illuminate/backend/internal/types"
)

const (
	// Plain-English Stage 2 readiness prompt (avoids custom jargon collisions in chat).
	GodspeedPrompt = "Is the plan clear and complete enough to start coding without asking more questions?"

	// Stage 1 per-turn load-bearing filter prompts (cached forever by turn SHA-1).
	UserLoadBearingPrompt = "Is this user message load-bearing for defining, constraining, or changing the coding task " +
		"(as opposed to meta-commentary, chitchat, greetings, or side questions)?"
	AgentLoadBearingPrompt = "Does this assistant message specify an implementation plan, files to edit, architecture decisions, " +
		"or code findings needed to complete the coding task?"

	LoadBearingThreshold = 0.50
)

type ImpulseMeta struct {
	Model       string
	InputTokens *int
	LatencyMs   *int64
	EvaluatedAt string
}

// BuildGodspeedResult turns the raw noul probability into an ImpulseResult.
func BuildGodspeedResult(rawVal float64, meta ImpulseMeta) *types.ImpulseResult {
	if math.IsNaN(rawVal) || math.IsInf(rawVal, 0) {
		return nil
	}
	p := rawVal
	if p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	model := meta.Model
	if model == "" {
		model = "clef-flash"
	}
	evalAt := meta.EvaluatedAt
	if evalAt == "" {
		evalAt = time.Now().UTC().Format(time.RFC3339)
	}
	return &types.ImpulseResult{
		PConfidence:  math.Round(p*10000) / 10000,
		PPercent:     int(math.Round(p * 100)),
		Instructions: GodspeedPrompt,
		Model:        model,
		InputTokens:  meta.InputTokens,
		LatencyMs:    meta.LatencyMs,
		EvaluatedAt:  evalAt,
	}
}
