package agents

import (
	"os"
	"path/filepath"
	"testing"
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
