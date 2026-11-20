package s1

import (
	"math"
	"testing"

	"yo-illuminate/backend/internal/types"
)

func TestComputeCompositeImpulseGeometricMean(t *testing.T) {
	raw := map[string]float64{
		"clear_goal":         0.90,
		"clear_plan":         0.85,
		"clear_verification": 0.88,
		"enough_context":     0.80,
		"ambiguity":          0.08, // aligned 0.92
		"missing_info":       0.12, // aligned 0.88
		"contradiction":      0.01, // aligned 0.99
		"guessing_risk":      0.10, // aligned 0.90
	}
	res := ComputeCompositeImpulse(raw, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if res == nil {
		t.Fatal("expected non-nil ImpulseResult")
	}
	if res.Tone != "spectrum" || res.Fault != nil {
		t.Fatalf("expected spectrum/nil fault, got %s/%v", res.Tone, res.Fault)
	}
	// Exact geometric mean of [0.90, 0.85, 0.88, 0.80, 0.92, 0.88, 0.99, 0.90] ≈ 0.8886
	if math.Abs(res.PConfidence-0.8886) > 0.005 {
		t.Fatalf("expected PConfidence ~0.8886, got %.4f", res.PConfidence)
	}

	// Order invariance check in [0,1]^N
	rev := make([]types.ChannelScore, len(res.Channels))
	for i := range res.Channels {
		rev[len(res.Channels)-1-i] = res.Channels[i]
	}
	if math.Abs(ComputeGeometricMean(res.Channels)-ComputeGeometricMean(rev)) > 1e-12 {
		t.Fatal("expected geometric mean to be order-invariant")
	}

	// Weak GOAL/PLAN pulls geometric mean down
	weak := map[string]float64{
		"clear_goal":         0.38,
		"clear_plan":         0.27,
		"clear_verification": 0.73,
		"enough_context":     0.64,
		"ambiguity":          0.06,
		"missing_info":       0.06,
		"contradiction":      0.01,
		"guessing_risk":      0.02,
	}
	weakRes := ComputeCompositeImpulse(weak, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if weakRes.PPercent >= 70 {
		t.Fatalf("expected weak GOAL/PLAN geometric mean < 70%%, got %d%%", weakRes.PPercent)
	}

	// High ambiguity (raw = 1.0 -> aligned = 0.0) collapses geometric mean to 0
	rawZero := map[string]float64{
		"clear_goal": 0.95, "clear_plan": 0.95, "clear_verification": 0.95, "enough_context": 0.95,
		"ambiguity": 1.0, "missing_info": 0.05, "contradiction": 0.01, "guessing_risk": 0.05,
	}
	zeroRes := ComputeCompositeImpulse(rawZero, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if zeroRes.PConfidence != 0 {
		t.Fatalf("expected PConfidence == 0 when ambiguity == 1.0, got %.4f", zeroRes.PConfidence)
	}

	// Contradiction spike alert
	raw["contradiction"] = 0.30
	conflictRes := ComputeCompositeImpulse(raw, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if conflictRes.Callout != "conflict!" || conflictRes.Tone != "bad" || conflictRes.Fault == nil || *conflictRes.Fault != "contradiction" {
		t.Fatalf("expected conflict!/bad on contradiction spike, got %s/%s/%v", conflictRes.Callout, conflictRes.Tone, conflictRes.Fault)
	}
}

func TestStagedCodeMonkeyBank(t *testing.T) {
	bank := GetProbeBank("staged_cm")
	if bank.Gate == nil {
		t.Fatal("expected staged_cm to define a Stage-1 gate")
	}

	// Stage 1 reject (small edit or Q&A)
	stopped := ComputeStagedGateStopped(bank, 0.02, ImpulseMeta{Model: "clef-flash", ProbeBank: "staged_cm"})
	if stopped == nil || stopped.GatePassed == nil || *stopped.GatePassed {
		t.Fatalf("expected Stage-1 gate stop, got %+v", stopped)
	}
	if stopped.Callout != "small / non-code" || len(stopped.Channels) != 1 || stopped.Channels[0].Short != "TASK" {
		t.Fatalf("unexpected Stage-1 stop payload: %+v", stopped)
	}

	// Stage 2 readiness composite (GOAL + LIST + UNSUP)
	s2 := ComputeCompositeImpulse(map[string]float64{
		"clear_goal":              0.90,
		"clear_checklist":         0.80,
		"unsupervised_confidence": 0.72,
	}, ImpulseMeta{Model: "clef-flash", ProbeBank: "staged_cm"})
	if s2 == nil || len(s2.Channels) != 3 {
		t.Fatalf("expected 3 Stage-2 channels, got %+v", s2)
	}
	// (0.90 * 0.80 * 0.72)^(1/3) ≈ 0.8033
	if math.Abs(s2.PConfidence-0.8033) > 0.005 {
		t.Fatalf("expected PConfidence ~0.8033, got %.4f", s2.PConfidence)
	}
}
