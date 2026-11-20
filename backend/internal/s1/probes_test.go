package s1

import "testing"

func TestComputeCompositeImpulse(t *testing.T) {
	raw := map[string]float64{
		"clear_goal":         0.9,
		"clear_plan":         0.85,
		"clear_verification": 0.88,
		"enough_context":     0.8,
		"ambiguity":          0.08,
		"missing_info":       0.12,
		"contradiction":      0.01,
		"guessing_risk":      0.1,
	}
	res := ComputeCompositeImpulse(raw, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if res == nil {
		t.Fatal("expected non-nil ImpulseResult")
	}
	if res.Tone != "good" || res.Callout != "godspeed o7" {
		t.Fatalf("expected good/godspeed o7, got %s/%s (P=%d%%)", res.Tone, res.Callout, res.PPercent)
	}
	if res.PPercent < 78 {
		t.Fatalf("expected PPercent >= 78 via N-gon polygon area, got %d", res.PPercent)
	}

	// Weak GOAL (38%) and PLAN (27%) must not be masked into >=70% by low entropy (6%, 6%, 1%, 2%)
	weakGoalPlan := map[string]float64{
		"clear_goal":         0.38,
		"clear_plan":         0.27,
		"clear_verification": 0.73,
		"enough_context":     0.64,
		"ambiguity":          0.06,
		"missing_info":       0.06,
		"contradiction":      0.01,
		"guessing_risk":      0.02,
	}
	weakRes := ComputeCompositeImpulse(weakGoalPlan, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if weakRes.PPercent >= 60 {
		t.Fatalf("expected N-gon polygon area to penalize weak GOAL/PLAN (<60%%), got %d%%", weakRes.PPercent)
	}
	if weakRes.Callout != "needs plan" || weakRes.Tone != "warn" {
		t.Fatalf("expected needs plan / warn on weak GOAL/PLAN, got %s / %s", weakRes.Callout, weakRes.Tone)
	}

	// Contradiction spike override
	raw["contradiction"] = 0.30
	conflictRes := ComputeCompositeImpulse(raw, ImpulseMeta{Model: "clef-flash", ProbeBank: "impulse_8"})
	if conflictRes.Callout != "conflict!" || conflictRes.Tone != "bad" {
		t.Fatalf("expected conflict!/bad on contradiction spike, got %s/%s", conflictRes.Callout, conflictRes.Tone)
	}
}
