package s1

import (
	"math"
	"testing"
)

func TestGodspeedSingleProbe(t *testing.T) {
	bank := GetProbeBank("godspeed")
	if len(bank.Probes) != 1 || bank.Probes[0].Key != "godspeed" {
		t.Fatalf("expected single godspeed probe, got %+v", bank.Probes)
	}

	res := ComputeCompositeImpulse(map[string]float64{"godspeed": 0.84}, ImpulseMeta{Model: "clef-flash", ProbeBank: "godspeed"})
	if res == nil {
		t.Fatal("expected non-nil ImpulseResult")
	}
	if math.Abs(res.PConfidence-0.84) > 1e-4 || res.PPercent != 84 {
		t.Fatalf("expected 0.84 / 84%%, got %.4f / %d%%", res.PConfidence, res.PPercent)
	}
	if len(res.Channels) != 1 || res.Channels[0].Short != "GODSPEED" {
		t.Fatalf("unexpected channels: %+v", res.Channels)
	}

	zeroRes := ComputeCompositeImpulse(map[string]float64{"godspeed": 0}, ImpulseMeta{Model: "clef-flash", ProbeBank: "godspeed"})
	if zeroRes == nil || zeroRes.PConfidence != 0 || zeroRes.PPercent != 0 {
		t.Fatalf("expected 0 on zero input, got %+v", zeroRes)
	}
}
