package s1

import (
	"math"
	"time"

	"yo-illuminate/backend/internal/types"
)

const DefaultProbeBank = "staged_cm"

var ProbeBanks = map[string]types.ProbeBank{
	"staged_cm": {
		ID:    "staged_cm",
		Label: "Staged Code-Monkey",
		Desc:  "Layer 1: non-trivial code-monkey gate → Layer 2: goal + checklist + unsupervised",
		Gate: &types.ProbeGate{
			Threshold: 0.50,
			Probe: types.ProbeDef{
				Key:          "code_monkey",
				Short:        "TASK",
				Label:        "Code monkey task",
				Polarity:     1,
				Instructions: "Is this a non-trivial coding or implementation task (multi-step or multi-file) rather than a small/trivial edit or Q&A?",
			},
		},
		Probes: []types.ProbeDef{
			{
				Key:          "clear_goal",
				Short:        "GOAL",
				Label:        "Goal",
				Polarity:     1,
				Instructions: "Is the goal specific and unambiguous?",
			},
			{
				Key:          "clear_checklist",
				Short:        "LIST",
				Label:        "Checklist",
				Polarity:     1,
				Instructions: "Is there a clear, actionable checklist or step-by-step plan to complete the task?",
			},
			{
				Key:          "unsupervised_confidence",
				Short:        "UNSUP",
				Label:        "Unsupervised",
				Polarity:     1,
				Instructions: "Is the agent confident in finishing the task unsupervised?",
			},
		},
	},
	"impulse_8": {
		ID:    "impulse_8",
		Label: "8-probe Impulse",
		Desc:  "Full 4 signal + 4 entropy orthogonal bank (~3.5s)",
		Probes: []types.ProbeDef{
			{Key: "clear_goal", Short: "GOAL", Label: "Clear goal", Polarity: 1, Instructions: "Is there a clear goal?"},
			{Key: "clear_plan", Short: "PLAN", Label: "Clear plan", Polarity: 1, Instructions: "Is there a clear plan?"},
			{Key: "clear_verification", Short: "VRFY", Label: "Verifiable", Polarity: 1, Instructions: "Are there clear acceptance criteria, specs, or checks to verify success?"},
			{Key: "enough_context", Short: "CTX", Label: "Enough context", Polarity: 1, Instructions: "Is there enough context to proceed?"},
			{Key: "ambiguity", Short: "AMBG", Label: "Ambiguity", Polarity: -1, Instructions: "Is there ambiguity?"},
			{Key: "missing_info", Short: "MISS", Label: "Missing info", Polarity: -1, Instructions: "Is key information missing?"},
			{Key: "contradiction", Short: "CNFL", Label: "Contradiction", Polarity: -1, Instructions: "Are there contradictions?"},
			{Key: "guessing_risk", Short: "GUES", Label: "Guessing risk", Polarity: -1, Instructions: "Is there high risk of guessing wrong?"},
		},
	},
	"fast_5": {
		ID:    "fast_5",
		Label: "5-probe Fast",
		Desc:  "Compact sub-2s bank (plan, verify, ambiguity, missing, conflict)",
		Probes: []types.ProbeDef{
			{Key: "clear_plan", Short: "PLAN", Label: "Clear plan", Polarity: 1, Instructions: "Is there a clear plan?"},
			{Key: "clear_verification", Short: "VRFY", Label: "Verifiable", Polarity: 1, Instructions: "Are there clear acceptance criteria, specs, or checks to verify success?"},
			{Key: "ambiguity", Short: "AMBG", Label: "Ambiguity", Polarity: -1, Instructions: "Is there ambiguity?"},
			{Key: "missing_info", Short: "MISS", Label: "Missing info", Polarity: -1, Instructions: "Is key information missing?"},
			{Key: "contradiction", Short: "CNFL", Label: "Contradiction", Polarity: -1, Instructions: "Are there contradictions?"},
		},
	},
	"coding_8": {
		ID:    "coding_8",
		Label: "8-probe Coding Gate",
		Desc:  "Strict pre-edit coding rubric",
		Probes: []types.ProbeDef{
			{Key: "clear_goal", Short: "GOAL", Label: "Coding goal", Polarity: 1, Instructions: "Is there a clear, specific coding goal?"},
			{Key: "clear_verification", Short: "VRFY", Label: "Verify steps", Polarity: 1, Instructions: "Are there clear verification steps (tests, commands, or demo criteria) to prove the task is done?"},
			{Key: "clear_checklist_plan", Short: "PLAN", Label: "Checklist plan", Polarity: 1, Instructions: "Is there a clear step-by-step checklist plan derived from the context?"},
			{Key: "targets_identified", Short: "FILE", Label: "Targets known", Polarity: 1, Instructions: "Are the exact files, functions, or modules to change identified?"},
			{Key: "context_sufficient", Short: "CTX", Label: "Code context", Polarity: 1, Instructions: "Does the context provide the relevant code, interfaces, or schemas needed without guessing?"},
			{Key: "bounded_scope", Short: "SCOP", Label: "Bounded scope", Polarity: 1, Instructions: "Is the scope tightly bounded with clear boundaries on what to change?"},
			{Key: "edge_cases_specified", Short: "EDGE", Label: "Edge cases", Polarity: 1, Instructions: "Are key constraints, error cases, or edge cases specified?"},
			{Key: "decisions_resolved", Short: "DECN", Label: "No ambiguity", Polarity: 1, Instructions: "Are all major architecture and design choices already decided without unresolved ambiguities?"},
		},
	},
}

var ProbeBankOrder = []string{"staged_cm", "impulse_8", "fast_5", "coding_8"}

func GetProbeBank(bankID string) types.ProbeBank {
	if b, ok := ProbeBanks[bankID]; ok {
		return b
	}
	return ProbeBanks[DefaultProbeBank]
}

func ListProbeBankSummaries() []types.ProbeBankSummary {
	out := make([]types.ProbeBankSummary, 0, len(ProbeBankOrder))
	for _, id := range ProbeBankOrder {
		b := ProbeBanks[id]
		out = append(out, types.ProbeBankSummary{
			ID:    b.ID,
			Label: b.Label,
			Desc:  b.Desc,
			Count: len(b.Probes),
		})
	}
	return out
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

type ImpulseMeta struct {
	Model       string
	ProbeBank   string
	InputTokens *int
	LatencyMs   *int64
	EvaluatedAt string
}

// ComputeGeometricMean computes the order-invariant N-dimensional Geometric Mean
// (Hypervolume^(1/N)) of the polarity-aligned channel coordinates r_1..r_N in [0,1]^N:
//
//	P = (Π_{i=1}^{N} r_i)^(1/N) = exp( (1/N) Σ_{i=1}^{N} ln(r_i) )
//
// Signal (+1) channels use r_i = raw_i; Entropy (-1) channels use r_i = 1 - raw_i.
// Any zero coordinate collapses P to 0.
func ComputeGeometricMean(channels []types.ChannelScore) float64 {
	n := len(channels)
	if n == 0 {
		return 0
	}
	var sumLog float64
	for _, c := range channels {
		r := clamp01(c.Aligned)
		if r <= 0 {
			return 0
		}
		sumLog += math.Log(r)
	}
	return clamp01(math.Exp(sumLog / float64(n)))
}

// BuildChannelScore converts one ProbeDef + raw probability into a ChannelScore.
func BuildChannelScore(def types.ProbeDef, rawVal float64) types.ChannelScore {
	raw := clamp01(rawVal)
	aligned := raw
	if def.Polarity < 0 {
		aligned = 1.0 - raw
	}
	return types.ChannelScore{
		Key:          def.Key,
		Short:        def.Short,
		Label:        def.Label,
		Polarity:     def.Polarity,
		Instructions: def.Instructions,
		Raw:          round4(raw),
		Aligned:      round4(aligned),
		Pct:          int(math.Round(raw * 100)),
		AlignedPct:   int(math.Round(aligned * 100)),
	}
}

// ComputeStagedGateStopped builds the Stage-1 ImpulseResult when a staged probe bank's
// gate prompt evaluates below threshold (e.g. not a code-monkey task), short-circuiting Stage 2.
func ComputeStagedGateStopped(bank types.ProbeBank, gateRaw float64, meta ImpulseMeta) *types.ImpulseResult {
	if bank.Gate == nil {
		return nil
	}
	gateCh := BuildChannelScore(bank.Gate.Probe, gateRaw)
	passed := false
	model := meta.Model
	if model == "" {
		model = "clef-flash"
	}
	evalAt := meta.EvaluatedAt
	if evalAt == "" {
		evalAt = time.Now().UTC().Format(time.RFC3339)
	}
	return &types.ImpulseResult{
		PConfidence: 0,
		PPercent:    0,
		SignalMean:  gateCh.Raw,
		EntropyMean: 0,
		Channels:    []types.ChannelScore{gateCh},
		Probes:      map[string]float64{gateCh.Key: gateCh.Raw},
		ProbeBank:   bank.ID,
		GatePassed:  &passed,
		GateChannel: &gateCh,
		Callout:     "small / non-code",
		Tone:        "none",
		Model:       model,
		InputTokens: meta.InputTokens,
		LatencyMs:   meta.LatencyMs,
		EvaluatedAt: evalAt,
	}
}

// ComputeCompositeImpulse turns raw noul probe outputs into an order-invariant N-D
// Geometric Mean confidence score P in [0,1] on a continuous spectrum (no hard gate).
func ComputeCompositeImpulse(rawProbes map[string]float64, meta ImpulseMeta) *types.ImpulseResult {
	bank := GetProbeBank(meta.ProbeBank)
	channels := make([]types.ChannelScore, 0, len(bank.Probes))
	var signalSum, entropySum float64
	var signalCount, entropyCount int

	for _, def := range bank.Probes {
		rawVal, ok := rawProbes[def.Key]
		if !ok || math.IsNaN(rawVal) || math.IsInf(rawVal, 0) {
			continue
		}
		raw := clamp01(rawVal)
		aligned := raw
		if def.Polarity < 0 {
			aligned = 1.0 - raw
			entropySum += raw
			entropyCount++
		} else {
			signalSum += raw
			signalCount++
		}
		channels = append(channels, types.ChannelScore{
			Key:          def.Key,
			Short:        def.Short,
			Label:        def.Label,
			Polarity:     def.Polarity,
			Instructions: def.Instructions,
			Raw:          round4(raw),
			Aligned:      round4(aligned),
			Pct:          int(math.Round(raw * 100)),
			AlignedPct:   int(math.Round(aligned * 100)),
		})
	}

	if len(channels) == 0 {
		return nil
	}

	pConfidence := ComputeGeometricMean(channels)
	pPercent := int(math.Round(pConfidence * 100))
	var signalMean, entropyMean float64
	if signalCount > 0 {
		signalMean = signalSum / float64(signalCount)
	}
	if entropyCount > 0 {
		entropyMean = entropySum / float64(entropyCount)
	}

	byKey := make(map[string]float64, len(channels))
	for _, c := range channels {
		byKey[c.Key] = c.Raw
	}

	callout := ""
	tone := "spectrum"
	var fault *string
	if cnfl, ok := byKey["contradiction"]; ok && cnfl >= 0.25 {
		f := "contradiction"
		fault = &f
		callout = "conflict!"
		tone = "bad"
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
		PConfidence: round4(pConfidence),
		PPercent:    pPercent,
		SignalMean:  round4(signalMean),
		EntropyMean: round4(entropyMean),
		Channels:    channels,
		Probes:      byKey,
		ProbeBank:   bank.ID,
		Callout:     callout,
		Tone:        tone,
		Fault:       fault,
		Model:       model,
		InputTokens: meta.InputTokens,
		LatencyMs:   meta.LatencyMs,
		EvaluatedAt: evalAt,
	}
}
