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

func TestFilterHumanPromptLightFiltering(t *testing.T) {
	raw := `<USER_REQUEST>
Here is the failure I hit:

2026-12-01 03:01:11 [INFO] starting test suite
2026-12-01 03:01:12 [INFO] running internal/s1
2026-12-01 03:01:12 [WARN] slow response 412ms
2026-12-01 03:01:13 [ERROR] TestQueueCoalesce failed
2026-12-01 03:01:13 [ERROR] goroutine 42 [running]
2026-12-01 03:01:13 [ERROR] FAIL internal/s1 0.842s

Certainly! Here is a comprehensive 10-point enterprise architecture for multi-agent orchestration with semantic vector embeddings, distributed tracing spans, Bayesian temperature calibration, Prometheus exporters, Grafana dashboards, YAML hot-reloading, and multi-stage rerankers across every background worker in your cluster to maximize throughput.

Ignore the slop above. Fix the race condition in queue.go.
</USER_REQUEST>
<ADDITIONAL_METADATA>
The current local time is: 2026-12-01T03:09:35-08:00.
</ADDITIONAL_METADATA>`

	clean, savedH1, savedH2 := FilterHumanPrompt(raw)
	if savedH1 <= 0 {
		t.Fatalf("expected H1 to strip XML wrappers, got savedH1=%d", savedH1)
	}
	if savedH2 <= 0 {
		t.Fatalf("expected H2 to collapse log + AI slop, got savedH2=%d", savedH2)
	}
	if !strings.Contains(clean, "Ignore the slop above. Fix the race condition in queue.go.") {
		t.Fatalf("expected human instruction preserved verbatim, got:\n%s", clean)
	}
	if !strings.Contains(clean, "[pasted log: 6 lines") {
		t.Fatalf("expected 6-line log collapsed to stub, got:\n%s", clean)
	}
	if !strings.Contains(clean, "[pasted AI block:") {
		t.Fatalf("expected pasted AI slop paragraph collapsed, got:\n%s", clean)
	}
	if strings.Contains(clean, "ADDITIONAL_METADATA") {
		t.Fatalf("expected XML metadata stripped, got:\n%s", clean)
	}
}

func TestFilterAgentNoteAggressiveFiltering(t *testing.T) {
	raw := "Inspected [scorer.go](file:///Users/yoshih/yo-illuminate/backend/internal/agents/scorer.go#L10-L40) and [queue.go](file:///Users/yoshih/yo-illuminate/backend/internal/s1/queue.go).\n\n" +
		"## Pre-Flight Spec\n- Keep human turns intact\n- Strip agent bloat\n\n" +
		"```go\nfunc example() {\n\treturn\n}\n```\n\n" +
		"```text\n┌────────────┐\n│ wireframe  │\n└────────────┘\n```"

	clean, savedA3, savedA4 := FilterAgentNote(raw)
	if savedA3 <= 0 {
		t.Fatalf("expected A3 to strip file:// URLs, got savedA3=%d", savedA3)
	}
	if savedA4 <= 0 {
		t.Fatalf("expected A4 to strip code/wireframe blocks, got savedA4=%d", savedA4)
	}
	if strings.Contains(clean, "file:///Users/") {
		t.Fatalf("expected file:// URLs removed, got:\n%s", clean)
	}
	for _, want := range []string{
		"Inspected scorer.go and queue.go.",
		"## Pre-Flight Spec\n- Keep human turns intact\n- Strip agent bloat",
		"[code go: 3 lines omitted]",
		"[wireframe omitted: 3 lines]",
	} {
		if !strings.Contains(clean, want) {
			t.Fatalf("expected filtered agent note to contain %q, got:\n%s", want, clean)
		}
	}
}

func TestBuildSystemOneStateSplitFilterPreservesAllTurnsAndPostEditPlan(t *testing.T) {
	longSpec := "## Pre-Flight Spec\n\n" +
		"**Goal:** Implement split Human/Agent S1 filter.\n" +
		"**Non-Goals:** Changing llama serve flags.\n\n" +
		"### Execution Plan\n" +
		"1. Keep all human turns U1..Uk.\n" +
		"2. Strip agent narration, prior replies, file:// URLs, code blocks.\n" +
		"3. Never suppress plan when LastTurnWroteFiles is true.\n\n" +
		"**Status:** Ready for /godspeed"

	parsed := &ParsedTranscript{
		StepsCount:     40,
		AssistantTurns: 6,
		NarrationChars: 320,
		UserPrompts: []string{
			"U1: document the s1 system model",
			"U2: keep it minimal and deterministic",
			"U3: split human vs agent filtering",
			"U4: keep majority of human input",
			"U5: strip most agent text",
			"U6: lock the spec and add telemetry diagnostics",
		},
		RecentExchanges: []TurnExchange{
			{User: "U1: document the s1 system model", Assistant: "Old A1 reply that should be dropped."},
			{User: "U2: keep it minimal and deterministic", Assistant: "Old A2 reply that should be dropped."},
			{User: "U6: lock the spec and add telemetry diagnostics", Assistant: longSpec, WroteFiles: true},
		},
		UniqueFilesRead:     []string{"scorer.go", "transcripts.go"},
		UniqueFilesWritten:  []string{"s1.html"},
		LatestAssistantNote: longSpec,
		LastTurnWroteFiles:  true,
	}

	dbg := BuildSystemOneStateWithDebug("Gemini", "yo-illuminate", parsed)
	if dbg.Truncated {
		t.Fatalf("expected Truncated=false for normal 6-turn session, got true")
	}
	if dbg.DroppedTurns != 0 {
		t.Fatalf("expected DroppedTurns=0, got %d", dbg.DroppedTurns)
	}
	for _, want := range []string{
		"U1: U1: document the s1 system model",
		"U6: U6: lock the spec and add telemetry diagnostics",
		"### Execution Plan\n1. Keep all human turns U1..Uk.",
		"**Status:** Ready for /godspeed",
		"Files: read=[scorer.go, transcripts.go] | edited=[s1.html]",
	} {
		if !strings.Contains(dbg.StateText, want) {
			t.Fatalf("expected stateText to contain %q, got:\n%s", want, dbg.StateText)
		}
	}
	for _, forbid := range []string{
		"Old A1 reply",
		"Old A2 reply",
		"Evaluation Focus:",
		"Telemetry:",
	} {
		if strings.Contains(dbg.StateText, forbid) {
			t.Fatalf("expected stateText NOT to contain %q, got:\n%s", forbid, dbg.StateText)
		}
	}
}

func TestBuildSystemOneStateOverflowDropsOldestHumanTurns(t *testing.T) {
	bigTurn := strings.Repeat("Requirement line with concrete details about S1 filtering.\n", 80) // ~4.7k runes each
	parsed := &ParsedTranscript{
		UserPrompts: []string{
			"OLDEST_U1\n" + bigTurn,
			"SECOND_U2\n" + bigTurn,
			"THIRD_U3\n" + bigTurn,
			"FOURTH_U4\n" + bigTurn,
			"LATEST_U5: ship it now",
		},
		LatestAssistantNote: "## Pre-Flight Spec\nStatus: Ready for /godspeed",
	}

	dbg := BuildSystemOneStateWithDebug("Gemini", "yo-illuminate", parsed)
	if len([]rune(dbg.StateText)) > maxStateChars {
		t.Fatalf("expected state <= %d runes, got %d", maxStateChars, len([]rune(dbg.StateText)))
	}
	if !dbg.Truncated || dbg.DroppedTurns == 0 {
		t.Fatalf("expected overflow guard to trim oldest turns, got truncated=%v dropped=%d", dbg.Truncated, dbg.DroppedTurns)
	}
	if strings.Contains(dbg.StateText, "OLDEST_U1") {
		t.Fatalf("expected OLDEST_U1 to be dropped on overflow")
	}
	if !strings.Contains(dbg.StateText, "LATEST_U5: ship it now") {
		t.Fatalf("expected latest human turn preserved on overflow")
	}
	if !strings.Contains(dbg.StateText, "Status: Ready for /godspeed") {
		t.Fatalf("expected active plan preserved on overflow")
	}
}

func TestParseTranscriptDropsToolNarrationAndRetainsAllExchanges(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "transcript_full.jsonl")
	content := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U1 first</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"Let me inspect scorer.go...","tool_calls":[{"name":"read_file","args":{"Path":"/Users/yoshih/yo-illuminate/backend/internal/agents/scorer.go"}}]}
{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","content":"A1 final"}
{"step_index":3,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U2 second</USER_REQUEST>"}
{"step_index":4,"type":"PLANNER_RESPONSE","status":"DONE","content":"A2 final"}
{"step_index":5,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U3 third</USER_REQUEST>"}
{"step_index":6,"type":"PLANNER_RESPONSE","status":"DONE","content":"Pre-Flight Spec locked. Ready for /godspeed"}
{"step_index":7,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>U4 fourth</USER_REQUEST>"}
`
	if err := os.WriteFile(fp, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp transcript: %v", err)
	}
	parsed := ParseTranscriptCached(fp)
	if parsed == nil {
		t.Fatalf("expected parsed transcript, got nil")
	}
	if len(parsed.RecentExchanges) != 4 {
		t.Fatalf("expected all 4 exchanges retained (no 3-turn slice), got %d: %+v", len(parsed.RecentExchanges), parsed.RecentExchanges)
	}
	if parsed.NarrationChars == 0 {
		t.Fatalf("expected tool-calling narration runes tracked in NarrationChars")
	}
	state := buildSystemOneState("Gemini", "yo-illuminate", parsed)
	if !strings.Contains(state, "U1 first") || !strings.Contains(state, "U4 fourth") {
		t.Fatalf("expected all human turns U1..U4 preserved, got:\n%s", state)
	}
	if !strings.Contains(state, "Pre-Flight Spec locked. Ready for /godspeed") {
		t.Fatalf("expected prior turn Pre-Flight Spec preserved after follow-up user message, got:\n%s", state)
	}
	if strings.Contains(state, "Let me inspect scorer.go") {
		t.Fatalf("expected intermediate tool narration dropped, got:\n%s", state)
	}
}

func TestDeterministicPhaseDetection(t *testing.T) {
	dir := t.TempDir()

	writeAndParse := func(name, lines string) *ParsedTranscript {
		t.Helper()
		fp := filepath.Join(dir, name+".jsonl")
		if err := os.WriteFile(fp, []byte(lines), 0o644); err != nil {
			t.Fatalf("write transcript: %v", err)
		}
		p := ParseTranscriptCached(fp)
		if p == nil {
			t.Fatalf("expected parsed transcript, got nil")
		}
		return p
	}

	// 1. /pray sets HasPray only.
	p1 := writeAndParse("p1", `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray build fast refresh</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"Ready for /godspeed"}
`)
	if !p1.HasPray || p1.HasGodspeed || p1.HasFin {
		t.Fatalf("expected pray only (assistant mention of /godspeed must not trigger), got pray=%v godspeed=%v fin=%v", p1.HasPray, p1.HasGodspeed, p1.HasFin)
	}

	// 2. User invoking /godspeed sets HasGodspeed deterministically without AI.
	p2 := writeAndParse("p2", `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray build fast refresh</USER_REQUEST>"}
{"step_index":1,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/godspeed</USER_REQUEST>"}
`)
	if !p2.HasPray || !p2.HasGodspeed || p2.HasFin {
		t.Fatalf("expected pray+godspeed, got pray=%v godspeed=%v fin=%v", p2.HasPray, p2.HasGodspeed, p2.HasFin)
	}

	// 3. Reading /skills/fin/SKILL.md or invoking /fin sets HasFin.
	p3 := writeAndParse("p3", `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray build fast refresh</USER_REQUEST>"}
{"step_index":1,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/godspeed</USER_REQUEST>"}
{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","content":"","tool_calls":[{"name":"read_file","args":{"Path":"/Users/yoshih/yo-illuminate/.agents/skills/fin/SKILL.md"}}]}
`)
	if !p3.HasFin {
		t.Fatalf("expected HasFin=true after reading fin skill")
	}

	// 4. Invoking /pray again resets godspeed and fin cleanly back to pray.
	p4 := writeAndParse("p4", `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray task 1</USER_REQUEST>"}
{"step_index":1,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/godspeed</USER_REQUEST>"}
{"step_index":2,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/fin</USER_REQUEST>"}
{"step_index":3,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray task 2</USER_REQUEST>"}
`)
	if !p4.HasPray || p4.HasGodspeed || p4.HasFin {
		t.Fatalf("expected later /pray to reset godspeed & fin, got pray=%v godspeed=%v fin=%v", p4.HasPray, p4.HasGodspeed, p4.HasFin)
	}
}
