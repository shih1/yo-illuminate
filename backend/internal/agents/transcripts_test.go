package agents

import (
	"os"
	"path/filepath"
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

func TestBuildSystemOneStatePreservesFullPreFlightSpecAndDropsStaleU1(t *testing.T) {
	longSpec := "## Pre-Flight Spec\n\n" +
		"**Goal:** Fix context window truncation in scorer.go.\n" +
		"**Non-Goals:** Changing llama serve flags.\n\n" +
		"### Files to Touch\n" +
		strings.Repeat("- backend/internal/agents/scorer.go — detailed change description for budget allocation.\n", 18) +
		"\n### Execution Plan\n" +
		"1. Track RecentExchanges in transcripts.go.\n" +
		"2. Prioritize Latest Instruction + Agent Response in scorer.go.\n" +
		"3. Add unit tests and run make build && make test.\n\n" +
		"### Verification Split\n" +
		"- Local: go test ./... and live Clef-Flash curl check.\n" +
		"- Human: Restart HUD and inspect meter.\n\n" +
		"**Status:** Ready for /godspeed"

	if len([]rune(longSpec)) < 2000 {
		t.Fatalf("expected test spec >= 2000 runes, got %d", len([]rune(longSpec)))
	}

	parsed := &ParsedTranscript{
		StepsCount:     40,
		AssistantTurns: 6,
		UserPrompts: []string{
			"STALE_U1_PROMPT: what did u do yesterday?",
			"second old task prompt",
			"third old task prompt",
			"fourth prompt: lets /pray and fix the context window issue",
			"looks good, any blockers?",
		},
		RecentExchanges: []TurnExchange{
			{User: "third old task prompt", Assistant: "Done editing old files.", WroteFiles: true},
			{User: "fourth prompt: lets /pray and fix the context window issue", Assistant: longSpec, WroteFiles: false},
			{User: "looks good, any blockers?", Assistant: longSpec, WroteFiles: false},
		},
		UniqueFilesRead:     []string{"scorer.go", "transcripts.go", "config.go", "probes.go", "client.go", "server.go"},
		UniqueFilesWritten:  []string{"fin_hook.go", "fin_hook_test.go", "hooks.json", "SKILL.md"},
		RecentTrace:         []string{`read_file: "read scorer.go"`, `read_file: "read transcripts.go"`, `run_command: "go test ./..."`, `read_file: "read Makefile"`},
		LatestAssistantNote: longSpec,
		LastTurnWroteFiles:  false,
	}

	state := buildSystemOneState("Gemini", "yo-illuminate", parsed)
	if len([]rune(state)) > maxStateChars {
		t.Fatalf("expected state <= %d runes, got %d", maxStateChars, len([]rune(state)))
	}
	if strings.Contains(state, "STALE_U1_PROMPT") {
		t.Fatalf("expected stale U1 to be dropped in >4-prompt session, got:\n%s", state)
	}
	for _, want := range []string{
		"### Execution Plan",
		"### Verification Split",
		"**Status:** Ready for /godspeed",
		"Telemetry:",
	} {
		if !strings.Contains(state, want) {
			t.Fatalf("expected full Pre-Flight Spec and Telemetry to survive intact (missing %q), got:\n%s", want, state)
		}
	}
}

func TestParseTranscriptPopulatesRecentExchanges(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "transcript_full.jsonl")
	content := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U1 old</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"A1 old"}
{"step_index":2,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U2 old</USER_REQUEST>"}
{"step_index":3,"type":"PLANNER_RESPONSE","status":"DONE","content":"A2 old"}
{"step_index":4,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U3 pray</USER_REQUEST>"}
{"step_index":5,"type":"PLANNER_RESPONSE","status":"DONE","content":"Pre-Flight Spec locked. Ready for /godspeed"}
{"step_index":6,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U4 looks good</USER_REQUEST>"}
`
	if err := os.WriteFile(fp, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp transcript: %v", err)
	}
	parsed := ParseTranscriptCached(fp)
	if parsed == nil {
		t.Fatalf("expected parsed transcript, got nil")
	}
	if len(parsed.RecentExchanges) != 3 {
		t.Fatalf("expected 3 recent exchanges, got %d: %+v", len(parsed.RecentExchanges), parsed.RecentExchanges)
	}
	if parsed.RecentExchanges[0].User != "U2 old" || parsed.RecentExchanges[2].User != "U4 looks good" {
		t.Fatalf("unexpected recent exchanges window: %+v", parsed.RecentExchanges)
	}
	state := buildSystemOneState("Gemini", "yo-illuminate", parsed)
	if !strings.Contains(state, "Pre-Flight Spec locked. Ready for /godspeed") {
		t.Fatalf("expected prior turn Pre-Flight Spec to be preserved after follow-up user message, got:\n%s", state)
	}
}

