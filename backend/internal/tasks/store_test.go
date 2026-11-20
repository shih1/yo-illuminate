package tasks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initTempGitRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}

	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("line 1\nline 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "hello.txt")
	run("commit", "-m", "initial commit")
	sha := run("rev-parse", "HEAD")
	return dir, sha
}

func TestRecordLoadAndAutoDetectPlan(t *testing.T) {
	repoDir, sha := initTempGitRepo(t)
	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "completed-tasks.jsonl")
	brainDir := filepath.Join(tmp, "brain")

	convID := "conv-1234"
	planDir := filepath.Join(brainDir, convID)
	logDir := filepath.Join(planDir, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	planPath := filepath.Join(planDir, "implementation_plan.md")
	planBody := "# Completed Task Plan\n\nBuild end-to-end traceability from plan to commit.\n"
	if err := os.WriteFile(planPath, []byte(planBody), 0o644); err != nil {
		t.Fatal(err)
	}
	transcriptPath := filepath.Join(logDir, "transcript_full.jsonl")
	if err := os.WriteFile(transcriptPath, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec, err := RecordCompleted(storePath, brainDir, RecordInput{
		Title:          "Ship Traceability",
		Summary:        "Added completed task log and inline plan viewer.",
		CWD:            repoDir,
		ConversationID: convID,
		Verification:   []string{"go test ./...", "npm run check"},
	})
	if err != nil {
		t.Fatalf("RecordCompleted failed: %v", err)
	}

	if rec.Status != "completed" {
		t.Errorf("expected status completed, got %q", rec.Status)
	}
	if rec.Git.Commit != sha {
		t.Errorf("expected commit %s, got %s", sha, rec.Git.Commit)
	}
	if rec.Git.Branch != "main" {
		t.Errorf("expected branch main, got %q", rec.Git.Branch)
	}
	if rec.Git.FilesChanged != 1 || rec.Git.Insertions != 2 {
		t.Errorf("unexpected git stats: %+v", rec.Git)
	}
	if rec.Plan.Path != planPath {
		t.Errorf("expected auto-detected plan %s, got %s", planPath, rec.Plan.Path)
	}
	if rec.Plan.Title != "Completed Task Plan" {
		t.Errorf("expected plan title 'Completed Task Plan', got %q", rec.Plan.Title)
	}
	if rec.Agent.TranscriptPath != transcriptPath {
		t.Errorf("expected auto-detected transcript %s, got %s", transcriptPath, rec.Agent.TranscriptPath)
	}

	list, err := LoadCompleted(storePath)
	if err != nil {
		t.Fatalf("LoadCompleted failed: %v", err)
	}
	if len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("expected 1 loaded task matching %s, got %+v", rec.ID, list)
	}

	planRes := ReadTaskPlan(storePath, rec.ID)
	if !planRes.OK || planRes.Content != planBody {
		t.Fatalf("expected plan content, got %+v", planRes)
	}
}

func TestReadTaskPlanErrors(t *testing.T) {
	tmp := t.TempDir()
	storePath := filepath.Join(tmp, "completed-tasks.jsonl")

	// Empty store returns empty list, no error.
	list, err := LoadCompleted(storePath)
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list for missing file, got len=%d err=%v", len(list), err)
	}

	// Missing task ID returns explicit error.
	res := ReadTaskPlan(storePath, "task-does-not-exist")
	if res.OK || res.Error == "" {
		t.Fatalf("expected explicit error for missing task, got %+v", res)
	}

	// Task with no linked plan returns explicit error.
	rec, err := RecordCompleted(storePath, tmp, RecordInput{
		Title:   "No Plan Task",
		Summary: "Direct fix without plan",
		CWD:     tmp,
	})
	if err != nil {
		t.Fatalf("RecordCompleted failed: %v", err)
	}
	noPlan := ReadTaskPlan(storePath, rec.ID)
	if noPlan.OK || !strings.Contains(noPlan.Error, "No implementation plan") {
		t.Fatalf("expected explicit missing plan error, got %+v", noPlan)
	}
}
