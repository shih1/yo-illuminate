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

func TestBuildSystemOneStateIncludesCompressedWholeContext(t *testing.T) {
	rate := 0.85
	parsed := &ParsedTranscript{
		StepsCount:            24,
		AssistantTurns:        3,
		UserPrompts:           []string{"Initial request: audit S1 probes", "Second prompt: wire hot-swapper", "Third prompt: clean up code into folders"},
		ToolNames:             []string{"read_file", "edit_file", "run_command"},
		UniqueFilesRead:       []string{"probes.go", "scorer.go"},
		UniqueFilesWritten:    []string{"transcripts.go", "explainer.go"},
		TurnDigest:            []string{"T1: [read probes.go] -> Audited 8-probe bank", "T2: [edit transcripts.go] -> Added full context compression"},
		RecentTrace:           []string{`edit_file: "edit transcripts.go"`, `run_command: "npm run check"`},
		LatestAssistantNote:   "All checks passed.",
		LastTurnWroteFiles:    true,
		LastTurnContextTokens: 48200,
		LastCacheHitRate:      &rate,
	}
	state := buildSystemOneState("Gemini", "yo-illuminate", parsed)
	for _, want := range []string{
		"Initial Request (U1):",
		"Recent Context:",
		"Second prompt: wire hot-swapper",
		"Latest Instruction (U3):",
		"Third prompt: clean up code into folders",
		"Files: edited=[transcripts.go, explainer.go] | read=[probes.go, scorer.go]",
		"Recent Actions:",
		`edit_file: "edit transcripts.go"`,
	} {
		if !strings.Contains(state, want) {
			t.Fatalf("expected compressed full context to contain %q, got:\n%s", want, state)
		}
	}
	if strings.Contains(state, "All checks passed.") {
		t.Fatalf("expected post-edit LatestAssistantNote to be omitted, got:\n%s", state)
	}

	// When the latest turn did NOT edit files (e.g., /pray Pre-Flight Spec or confirmation),
	// Agent Response must be included even if earlier turns edited files.
	parsed.LastTurnWroteFiles = false
	parsed.LatestAssistantNote = "Yes — Pre-Flight Spec locked. Status: Ready for /godspeed."
	stateWithPlan := buildSystemOneState("Gemini", "yo-illuminate", parsed)
	if !strings.Contains(stateWithPlan, "Agent Response:") || !strings.Contains(stateWithPlan, "Ready for /godspeed") {
		t.Fatalf("expected non-edit Agent Response to be preserved, got:\n%s", stateWithPlan)
	}
}

