package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

func TestCountHumanPhrases(t *testing.T) {
	got := CountHumanPhrases([]string{
		"Add a vertical VU meter. Highlight ready agents in the left sidebar!",
		"- Drop POST /api/tasks/completed\n- Add Linux --help output\nok",
	})
	// 4 multi-word phrases; "ok" is 1 word and ignored.
	if got != 4 {
		t.Fatalf("expected 4 phrases, got %d", got)
	}
}

func TestExtractConversationID(t *testing.T) {
	agy := ExtractConversationID("/Users/yoshih/.gemini/antigravity-cli/brain/7f158b34-0403/transcript_full.jsonl")
	if agy != "7f158b34-0403" {
		t.Fatalf("expected agy conv id, got %q", agy)
	}
}

func TestLoadTurnTrace(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "transcript.jsonl")
	content := `{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"2026-11-28T17:00:00Z","content":"<USER_REQUEST>\nCheck status\n</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T17:00:01Z","model":"gemini-4-neon-medium","input_tokens":1200,"cache_read_tokens":800,"output_tokens":90,"tool_calls":[{"name":"read_file","args":{"Path":"/Users/yoshih/yo-illuminate/README.md"}}]}
{"step_index":2,"type":"GENERIC","status":"DONE","created_at":"2026-11-28T17:00:02Z","content":"Showing lines 1-10"}
{"step_index":3,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T17:00:03Z","model":"gemini-4-neon-medium","input_tokens":1300,"cache_read_tokens":900,"output_tokens":40,"content":"All good!"}
`
	if err := os.WriteFile(fp, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp transcript: %v", err)
	}
	tr, err := LoadTurnTrace(fp)
	if err != nil {
		t.Fatalf("LoadTurnTrace failed: %v", err)
	}
	if len(tr.Turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(tr.Turns))
	}
	turn := tr.Turns[0]
	if turn.UserPrompt != "Check status" || len(turn.ToolSpans) != 1 || turn.ToolSpans[0].Name != "read_file" || turn.AssistantOutput != "All good!" {
		t.Fatalf("unexpected trace turn: %+v", turn)
	}
}


func TestScoreTranscriptFileIsolatesS1CacheAcrossConversationsOnSamePID(t *testing.T) {
	s1.ResetCache()
	t.Cleanup(s1.ResetCache)

	releaseSecond := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			State     string         `json:"state"`
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		w.Header().Set("Content-Type", "application/json")
		if _, isFilter := req.Questions["load_bearing"]; isFilter {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "clef-flash-test",
				"answers": map[string]any{
					"load_bearing": map[string]any{"noul": 0.92},
				},
			})
			return
		}

		noul := 0.88
		if strings.Contains(req.State, "/illuminate:pray") {
			<-releaseSecond
			noul = 0.04
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "clef-flash-test",
			"answers": map[string]any{
				"godspeed": map[string]any{"noul": noul},
			},
			"usage": map[string]any{"input_tokens": 120},
		})
	}))
	defer srv.Close()

	root := t.TempDir()
	oldPath := filepath.Join(root, "brain", "conv-old-ready", ".system_generated", "logs", "transcript_full.jsonl")
	newPath := filepath.Join(root, "brain", "conv-new-pray", ".system_generated", "logs", "transcript_full.jsonl")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		t.Fatal(err)
	}

	oldContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray Ship the locked spec</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","content":"Pre-Flight Spec locked. Ready for /godspeed."}
`
	newContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/illuminate:pray to start</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","content":"Ready to plan. What are we building?"}
`
	if err := os.WriteFile(oldPath, []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}

	repo := "yo-illuminate"
	proc := &types.ProcessInfo{PID: 43274, Kind: "AGY", RepoFromCWD: &repo}
	opts := ScoreOptions{
		S1Endpoint: srv.URL + "/v1/systemone",
		S1Model:    "clef-flash",
		S1ModelID:  "clef-flash",
		Proc:       proc,
		Kind:       "AGY",
	}

	// Score the first conversation until S1 caches 88% (ctaReady=true).
	var oldCard types.AgentCard
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		oldCard = ScoreTranscriptFile(oldPath, opts)
		if oldCard.S1Status == "ready" && oldCard.PPercent != nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if oldCard.PPercent == nil || *oldCard.PPercent != 88 || !oldCard.CTAReady {
		t.Fatalf("expected old conversation to reach 88%% ctaReady=true, got status=%s p=%v ctaReady=%v", oldCard.S1Status, oldCard.PPercent, oldCard.CTAReady)
	}

	// Now score a brand-new /pray conversation on the SAME PID while S1 is still in flight.
	// It must NOT inherit the 88% / ctaReady=true score from conv-old-ready.
	newCard := ScoreTranscriptFile(newPath, opts)
	if newCard.CTAReady || newCard.PPercent != nil {
		t.Fatalf("PID cache bleed: new /pray conversation inherited p=%v ctaReady=%v (status=%s)", newCard.PPercent, newCard.CTAReady, newCard.S1Status)
	}
	if newCard.S1Status != "scoring" {
		t.Fatalf("expected s1Status=scoring for fresh conversation, got %q", newCard.S1Status)
	}

	// Release S1 and verify the new conversation settles at 4% (PRAY, ctaReady=false).
	close(releaseSecond)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		newCard = ScoreTranscriptFile(newPath, opts)
		if newCard.S1Status == "ready" && newCard.PPercent != nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if newCard.PPercent == nil || *newCard.PPercent != 4 || newCard.CTAReady {
		t.Fatalf("expected new /pray conversation to settle at 4%% ctaReady=false, got status=%s p=%v ctaReady=%v", newCard.S1Status, newCard.PPercent, newCard.CTAReady)
	}
}

func TestTwoStageS1DropsSideChatterAndPreservesSpec(t *testing.T) {
	s1.ResetCache()
	t.Cleanup(s1.ResetCache)

	var filterCalls int
	var lastStage2State string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			State     string         `json:"state"`
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")

		if _, isFilter := req.Questions["load_bearing"]; isFilter {
			filterCalls++
			score := 0.92
			if strings.Contains(req.State, "pray bar") || strings.Contains(req.State, "/api/s1/debug") {
				score = 0.04
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "clef-flash-test",
				"answers": map[string]any{
					"load_bearing": map[string]any{"noul": score},
				},
			})
			return
		}

		lastStage2State = req.State
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "clef-flash-test",
			"answers": map[string]any{
				"godspeed": map[string]any{"noul": 0.91},
			},
			"usage": map[string]any{"input_tokens": 200},
		})
	}))
	defer srv.Close()

	root := t.TempDir()
	fp := filepath.Join(root, "brain", "conv-two-stage", ".system_generated", "logs", "transcript_full.jsonl")
	if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>Change pwd to ~/yo-illuminate /pray</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","content":"## Pre-Flight Spec\nGoal: Format pwd as ~/yo-illuminate.\nFiles: ui/js/state.js."}
{"step_index":2,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>why isnt your pray bar more full?</USER_REQUEST>"}
{"step_index":3,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","content":"Checked /api/s1/debug payload — currently 44%."}
`
	if err := os.WriteFile(fp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	repo := "yo-illuminate"
	proc := &types.ProcessInfo{PID: 55501, Kind: "AGY", RepoFromCWD: &repo}
	opts := ScoreOptions{
		S1Endpoint: srv.URL + "/v1/systemone",
		S1Model:    "clef-flash",
		S1ModelID:  "clef-flash",
		Proc:       proc,
		Kind:       "AGY",
	}

	var card types.AgentCard
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		card = ScoreTranscriptFile(fp, opts)
		if card.S1Status == "ready" && card.PPercent != nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if card.S1Status != "ready" || card.PPercent == nil || *card.PPercent != 91 {
		t.Fatalf("expected 2-stage S1 to reach ready 91%%, got status=%s p=%v", card.S1Status, card.PPercent)
	}
	if strings.Contains(lastStage2State, "pray bar") {
		t.Fatalf("expected side-chatter user turn dropped from Stage 2 state:\n%s", lastStage2State)
	}
	if strings.Contains(lastStage2State, "/api/s1/debug") {
		t.Fatalf("expected side-answer agent reply dropped from Stage 2 state:\n%s", lastStage2State)
	}
	if !strings.Contains(lastStage2State, "## Pre-Flight Spec") {
		t.Fatalf("expected Pre-Flight Spec preserved in Stage 2 state:\n%s", lastStage2State)
	}

	// Verify Stage 1 filter cache prevents repeat calls on subsequent polls.
	callsBefore := filterCalls
	_ = ScoreTranscriptFile(fp, opts)
	if filterCalls != callsBefore {
		t.Fatalf("expected Stage 1 SHA-1 cache hit (0 new filter calls), got +%d", filterCalls-callsBefore)
	}

	// Verify BuildS1DebugForTranscript reports H3 and A6 drop events.
	dbg := BuildS1DebugForTranscript(fp, proc, opts.S1Endpoint)
	var sawH3, sawA6 bool
	for _, ev := range dbg.Events {
		if ev.Rule == "H3" {
			sawH3 = true
		}
		if ev.Rule == "A6" {
			sawA6 = true
		}
	}
	if !sawH3 || !sawA6 {
		t.Fatalf("expected H3 and A6 filter events in debug payload, got %+v", dbg.Events)
	}
}

func TestPreviewScoreDoesNotFallbackToDaemonCWD(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "brain", "conv-no-paths", ".system_generated", "logs", "transcript_full.jsonl")
	if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>yo</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"Yo!"}
`
	if err := os.WriteFile(fp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	card := ScoreTranscriptFile(fp, ScoreOptions{Kind: "AGY", SkipS1: true})
	if card.Repo != "" {
		t.Fatalf("expected preview without seen paths to have empty Repo, got %q", card.Repo)
	}
}

func TestScoreTranscriptFileRequiresManualPrayEntry(t *testing.T) {
	s1.ResetCache()
	t.Cleanup(s1.ResetCache)

	s1Calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s1Calls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "clef-flash-test",
			"answers": map[string]any{
				"godspeed": map[string]any{"noul": 0.90},
			},
			"usage": map[string]any{"input_tokens": 100},
		})
	}))
	defer srv.Close()

	dir := t.TempDir()
	plainPath := filepath.Join(dir, "brain", "conv-plain", ".system_generated", "logs", "transcript_full.jsonl")
	prayPath := filepath.Join(dir, "brain", "conv-pray", ".system_generated", "logs", "transcript_full.jsonl")
	skillPath := filepath.Join(dir, "brain", "conv-skill", ".system_generated", "logs", "transcript_full.jsonl")
	for _, p := range []string{plainPath, prayPath, skillPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	plainContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>Fix a typo in README.md</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","content":"Done! Fixed the typo."}
`
	prayContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>lets enter /illuminate:pray for this change</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","content":"Pre-Flight Spec ready."}
`
	skillContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>plan this carefully</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","model":"gemini-4-neon-medium","tool_calls":[{"name":"read_file","args":{"Path":"/Users/yoshih/yo-illuminate/.agents/plugins/illuminate/skills/pray/SKILL.md"}}]}
`
	if err := os.WriteFile(plainPath, []byte(plainContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prayPath, []byte(prayContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillPath, []byte(skillContent), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := ScoreOptions{
		S1Endpoint: srv.URL + "/v1/systemone",
		S1Model:    "clef-flash",
		S1ModelID:  "clef-flash",
		Kind:       "AGY",
	}

	plainCard := ScoreTranscriptFile(plainPath, opts)
	if plainCard.InPray {
		t.Fatalf("expected plain transcript InPray=false, got true")
	}
	if plainCard.S1Status != "idle" || plainCard.PPercent != nil || plainCard.CTAReady {
		t.Fatalf("expected plain transcript to skip S1 (idle, nil pPercent, ctaReady=false), got status=%q p=%v ctaReady=%v", plainCard.S1Status, plainCard.PPercent, plainCard.CTAReady)
	}
	if s1Calls != 0 {
		t.Fatalf("expected 0 S1 calls for plain transcript, got %d", s1Calls)
	}

	prayCard := ScoreTranscriptFile(prayPath, opts)
	if !prayCard.InPray {
		t.Fatalf("expected /illuminate:pray transcript InPray=true, got false")
	}
	if prayCard.S1Status == "idle" {
		t.Fatalf("expected /illuminate:pray transcript to trigger S1, got status=idle")
	}

	skillCard := ScoreTranscriptFile(skillPath, ScoreOptions{Kind: "AGY", SkipS1: true})
	if !skillCard.InPray {
		t.Fatalf("expected pray/SKILL.md read transcript InPray=true, got false")
	}
}

func TestParseLsofOutputExtractsCWDAndActiveConversation(t *testing.T) {
	raw := strings.Join([]string{
		"p75876",
		"fcwd",
		"n/Users/yoshih/yo-illuminate",
		"f15",
		"n/Users/yoshih/.gemini/antigravity-cli/brain/old-cleared-conv-1111",
		"f13",
		"n/Users/yoshih/.gemini/antigravity-cli/conversations/active-conv-2222.db",
		"f29",
		"n/Users/yoshih/.gemini/antigravity-cli/presence/active-conv-2222.lock",
		"p99999",
		"fcwd",
		"n/Users/yoshih/yo-illuminate",
		"f20",
		"n/Users/yoshih/.gemini/antigravity-cli/brain/old-cleared-conv-3333",
		"",
	}, "\n")

	got := parseLsofOutput(raw)
	m1, ok := got[75876]
	if !ok {
		t.Fatalf("expected PID 75876 in lsof output")
	}
	if m1.CWD != "/Users/yoshih/yo-illuminate" {
		t.Fatalf("expected CWD /Users/yoshih/yo-illuminate, got %q", m1.CWD)
	}
	if m1.ActiveConversationID != "active-conv-2222" {
		t.Fatalf("expected active-conv-2222, got %q", m1.ActiveConversationID)
	}

	m2, ok := got[99999]
	if !ok {
		t.Fatalf("expected PID 99999 in lsof output")
	}
	if m2.CWD != "/Users/yoshih/yo-illuminate" {
		t.Fatalf("expected CWD /Users/yoshih/yo-illuminate for cleared PID, got %q", m2.CWD)
	}
	if m2.ActiveConversationID != "" {
		t.Fatalf("expected empty ActiveConversationID for freshly cleared PID, got %q", m2.ActiveConversationID)
	}
}

func TestMatchProcsToTranscriptsHandlesClearWithoutStealingOldTranscript(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "brain", "conv-old", ".system_generated", "logs", "transcript_full.jsonl")
	newPath := filepath.Join(root, "brain", "conv-new", ".system_generated", "logs", "transcript_full.jsonl")
	for _, p := range []string{oldPath, newPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Old transcript has seen paths in repo "yo-illuminate".
	oldContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>/pray old task</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"read_file","args":{"Path":"/Users/yoshih/yo-illuminate/README.md"}}]}
`
	// New post-/clear transcript has NO file paths yet (Repo == "").
	newContent := `{"step_index":0,"type":"USER_INPUT","status":"DONE","content":"<USER_REQUEST>fresh chat</USER_REQUEST>"}
{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"Hi!"}
`
	if err := os.WriteFile(oldPath, []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}

	repo := "yo-illuminate"
	transcripts := []TranscriptMeta{
		{Kind: "AGY", FilePath: newPath, SessionID: "conv-new", MtimeMs: 2000},
		{Kind: "AGY", FilePath: oldPath, SessionID: "conv-old", MtimeMs: 1000},
	}

	// Case 1: Freshly /cleared PID with new conv ID whose transcript doesn't exist yet -> must stay empty (""), NOT steal conv-old.
	procs := []types.ProcessInfo{
		{PID: 1001, Kind: "AGY", RepoFromCWD: &repo, ActiveConversationID: "conv-brand-new-empty", LsofInspected: true},
	}
	matched := matchProcsToTranscripts(procs, transcripts, func(string) string { return "" })
	if matched[0] != "" {
		t.Fatalf("expected empty transcript for brand-new /cleared conv, got %q", matched[0])
	}

	// Case 2: Freshly /cleared PID inspected by lsof with no open presence/db yet -> must stay empty (""), NOT steal conv-old.
	procs = []types.ProcessInfo{
		{PID: 1002, Kind: "AGY", RepoFromCWD: &repo, ActiveConversationID: "", LsofInspected: true},
	}
	matched = matchProcsToTranscripts(procs, transcripts, func(string) string { return "" })
	if matched[0] != "" {
		t.Fatalf("expected empty transcript for blank /cleared agy PID, got %q", matched[0])
	}

	// Case 3: Post-/clear PID with first prompt sent (conv-new has Repo=="") -> must bind to conv-new, NOT conv-old!
	procs = []types.ProcessInfo{
		{PID: 1003, Kind: "AGY", RepoFromCWD: &repo, ActiveConversationID: "conv-new", LsofInspected: true},
	}
	matched = matchProcsToTranscripts(procs, transcripts, func(string) string { return "" })
	if matched[0] != newPath {
		t.Fatalf("expected PID 1003 to bind to %q, got %q", newPath, matched[0])
	}
}
