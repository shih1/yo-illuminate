package s1

import (
	"math"
	"testing"
)

func TestBuildGodspeedResult(t *testing.T) {
	res := BuildGodspeedResult(0.84, ImpulseMeta{Model: "clef-flash"})
	if res == nil {
		t.Fatal("expected non-nil ImpulseResult")
	}
	if math.Abs(res.PConfidence-0.84) > 1e-4 || res.PPercent != 84 {
		t.Fatalf("expected 0.84 / 84%%, got %.4f / %d%%", res.PConfidence, res.PPercent)
	}

	zeroRes := BuildGodspeedResult(0, ImpulseMeta{Model: "clef-flash"})
	if zeroRes == nil || zeroRes.PConfidence != 0 || zeroRes.PPercent != 0 {
		t.Fatalf("expected 0 on zero input, got %+v", zeroRes)
	}

	if BuildGodspeedResult(math.NaN(), ImpulseMeta{}) != nil {
		t.Fatal("expected nil on NaN")
	}
}
