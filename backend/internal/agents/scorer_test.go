package agents

import "testing"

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
	claude := ExtractConversationID("/Users/yoshih/.claude/projects/foo/abc123.jsonl")
	if claude != "abc123" {
		t.Fatalf("expected claude conv id, got %q", claude)
	}
}
