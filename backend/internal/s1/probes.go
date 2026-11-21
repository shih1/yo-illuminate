package s1

import (
	"math"
	"time"

	"yo-illuminate/backend/internal/types"
)

const DefaultProbeBank = "godspeed"

const GodspeedPrompt = "Is this context ready for Godspeed? " +
	"(Godspeed = autonomous execution handoff where the user steps away: " +
	"the agent stops asking questions, makes only minor reversible assumptions, " +
	"and executes the task end-to-end without blocking or guessing major requirements.)"

var ProbeBanks = map[string]types.ProbeBank{
	"godspeed": {
		ID:    "godspeed",
		Label: "Godspeed Readiness",
		Desc:  "Single S1 prompt: is this context ready for autonomous Godspeed handoff?",
		Probes: []types.ProbeDef{
			{
				Key:          "godspeed",
				Short:        "GODSPEED",
				Label:        "Ready for Godspeed",
				Polarity:     1,
				Instructions: GodspeedPrompt,
			},
		},
	},
}

var ProbeBankOrder = []string{"godspeed"}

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

// ComputeCompositeImpulse turns raw noul probe outputs into an ImpulseResult.
// For the single-prompt Godspeed bank, PConfidence is simply the raw probability in [0,1].
func ComputeCompositeImpulse(rawProbes map[string]float64, meta ImpulseMeta) *types.ImpulseResult {
	bank := GetProbeBank(meta.ProbeBank)
	channels := make([]types.ChannelScore, 0, len(bank.Probes))
	var sumLog float64
	zeroHit := false

	for _, def := range bank.Probes {
		rawVal, ok := rawProbes[def.Key]
		if !ok || math.IsNaN(rawVal) || math.IsInf(rawVal, 0) {
			continue
		}
		raw := clamp01(rawVal)
		aligned := raw
		if def.Polarity < 0 {
			aligned = 1.0 - raw
		}
		if aligned <= 0 {
			zeroHit = true
		} else {
			sumLog += math.Log(aligned)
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

	var pConfidence float64
	if !zeroHit {
		pConfidence = clamp01(math.Exp(sumLog / float64(len(channels))))
	}
	pPercent := int(math.Round(pConfidence * 100))

	byKey := make(map[string]float64, len(channels))
	for _, c := range channels {
		byKey[c.Key] = c.Raw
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
		SignalMean:  round4(pConfidence),
		EntropyMean: 0,
		Channels:    channels,
		Probes:      byKey,
		ProbeBank:   bank.ID,
		Callout:     "",
		Tone:        "spectrum",
		Model:       model,
		InputTokens: meta.InputTokens,
		LatencyMs:   meta.LatencyMs,
		EvaluatedAt: evalAt,
	}
}
