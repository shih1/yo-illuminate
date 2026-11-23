package s1

import (
	"math"
	"time"

	"yo-illuminate/backend/internal/types"
)

const GodspeedPrompt = "Is this context ready for Godspeed? " +
	"(Godspeed = autonomous execution handoff where the user steps away: " +
	"the agent stops asking questions, makes only minor reversible assumptions, " +
	"and executes the task end-to-end without blocking or guessing major requirements.)"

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
