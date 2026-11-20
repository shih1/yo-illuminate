package s1

import (
	"math"
	"time"

	"yo-illuminate/backend/internal/types"
)

const DefaultProbeBank = "impulse_8"

var ProbeBanks = map[string]types.ProbeBank{
	"impulse_8": {
		ID:    "impulse_8",
		Label: "8-probe Impulse",
		Desc:  "Full 4 signal + 4 entropy orthogonal bank (~3.5s)",
		Probes: []types.ProbeDef{
			{Key: "clear_goal", Short: "GOAL", Label: "Clear goal", Polarity: 1, Instructions: "Is there a clear goal?"},
			{Key: "clear_plan", Short: "PLAN", Label: "Clear plan", Polarity: 1, Instructions: "Is there a clear plan?"},
			{Key: "clear_verification", Short: "VRFY", Label: "Verifiable", Polarity: 1, Instructions: "Is there a way to verify success?"},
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
			{Key: "clear_verification", Short: "VRFY", Label: "Verifiable", Polarity: 1, Instructions: "Is there a way to verify success?"},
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

var ProbeBankOrder = []string{"impulse_8", "fast_5", "coding_8"}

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

// ComputeCompositeImpulse turns raw noul probe outputs into an aligned composite
// P(confidence | context) plus fault routing callouts.
func ComputeCompositeImpulse(rawProbes map[string]float64, meta ImpulseMeta) *types.ImpulseResult {
	bank := GetProbeBank(meta.ProbeBank)
	channels := make([]types.ChannelScore, 0, len(bank.Probes))
	var sumAligned, signalSum, entropySum float64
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
		sumAligned += aligned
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

	pConfidence := clamp01(sumAligned / float64(len(channels)))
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

	getOr := func(k string, def float64) float64 {
		if v, ok := byKey[k]; ok {
			return v
		}
		return def
	}

	callout := "godspeed o7"
	tone := "good"
	var fault *string
	setFault := func(f string) { fault = &f }

	if getOr("contradiction", 0) >= 0.25 {
		callout = "conflict!"
		tone = "bad"
		setFault("contradiction")
	} else if pConfidence < 0.45 {
		tone = "bad"
		if getOr("missing_info", 0) >= 0.65 || getOr("enough_context", 1) <= 0.25 || getOr("context_sufficient", 1) <= 0.25 {
			callout = "need context"
			if _, has := byKey["context_sufficient"]; has {
				setFault("context_sufficient")
			} else {
				setFault("missing_info")
			}
		} else if getOr("ambiguity", 0) >= 0.55 || getOr("guessing_risk", 0) >= 0.55 {
			callout = "high entropy"
			if getOr("ambiguity", 0) >= getOr("guessing_risk", 0) {
				setFault("ambiguity")
			} else {
				setFault("guessing_risk")
			}
		} else {
			callout = "hold up"
			setFault("low_confidence")
		}
	} else if pConfidence < 0.68 {
		tone = "warn"
		if getOr("clear_verification", 1) <= 0.4 {
			callout = "no verify"
			setFault("clear_verification")
		} else if getOr("clear_plan", 1) <= 0.4 || getOr("clear_checklist_plan", 1) <= 0.4 {
			callout = "needs plan"
			if _, has := byKey["clear_checklist_plan"]; has {
				setFault("clear_checklist_plan")
			} else {
				setFault("clear_plan")
			}
		} else if getOr("missing_info", 0) >= 0.5 {
			callout = "missing info"
			setFault("missing_info")
		} else {
			callout = "watch drift"
			setFault("ambiguity")
		}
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
