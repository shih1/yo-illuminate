package agents

import (
	"strings"
	"testing"
)

func TestTruncateHeadTailPreservesTrailingInstruction(t *testing.T) {
	paste := strings.Repeat("status log line 1234567890\n", 140) + "\nlets clean up the code. i like to use folders as organization now in a post ai world."
	out := TruncateHeadTail(paste, 650, 0.55)
	if len([]rune(out)) > 650 {
		t.Fatalf("expected length <= 650 runes, got %d", len([]rune(out)))
	}
	if !strings.Contains(out, "status log line") {
		t.Fatalf("expected head context preserved, got: %s", out)
	}
	if !strings.Contains(out, "lets clean up the code. i like to use folders as organization now in a post ai world.") {
		t.Fatalf("expected tail instruction preserved, got: %s", out)
	}
}

func TestExtractImpliedObjectiveFromPastedScrollback(t *testing.T) {
	pasted := "4. CLI Scripts & Synced Specs\n• Added npm scripts\n────────────────────────────────────────────\n> go\n\nBuilt the fast System One model hot-swapper.\n\nlets clean up th ecode.\n\ni like to use folders as organization now in a post ai world."
	clean := CleanUserPrompt(pasted)
	obj := ExtractImpliedObjective(clean, 44)
	if strings.HasPrefix(obj, "4. CLI Scripts") {
		t.Fatalf("expected trailing user instruction instead of top of paste, got: %s", obj)
	}
	if !strings.Contains(obj, "i like to use folders") {
		t.Fatalf("expected trailing paragraph in implied objective, got: %s", obj)
	}
}
