package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func initTempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	mustGit := func(args ...string) {
		t.Helper()
		if out, err := runGit(dir, args...); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, out)
		}
	}
	mustGit("init", "-b", "main")
	mustGit("config", "user.email", "test@illuminate.local")
	mustGit("config", "user.name", "Illuminate Test")

	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# yo-game\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit("add", "README.md")
	mustGit("commit", "-m", "initial commit")
	return dir
}

func TestEnsureIdempotentAndLocalExclude(t *testing.T) {
	repo := initTempRepo(t)
	mgr := NewManager(filepath.Join(t.TempDir(), "workspaces.json"))

	ws1, err := mgr.Ensure(EnsureInput{
		RepoCWD:        repo,
		ConversationID: "conv-123",
		Slug:           "Add Jump Physics!",
	})
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}
	if ws1.Status != StatusIsolated {
		t.Fatalf("expected isolated, got %q", ws1.Status)
	}
	if !strings.HasPrefix(ws1.WorktreePath, filepath.Join(repo, ".illuminate", "worktrees")) {
		t.Fatalf("expected worktree inside repo/.illuminate/worktrees, got %q", ws1.WorktreePath)
	}
	if ws1.BaseBranch != "main" {
		t.Fatalf("expected baseBranch=main, got %q", ws1.BaseBranch)
	}

	// Main repo git status must stay completely clean (worktrees excluded via .git/info/exclude).
	st, err := runGit(repo, "status", "--porcelain")
	if err != nil {
		t.Fatalf("git status failed: %v", err)
	}
	if st != "" {
		t.Fatalf("expected clean main repo status, got %q", st)
	}

	// Re-calling Ensure with same ConversationID (even from inside the worktree) returns the same workspace.
	ws2, err := mgr.Ensure(EnsureInput{
		RepoCWD:        ws1.WorktreePath,
		ConversationID: "conv-123",
		Slug:           "ignored-slug",
	})
	if err != nil {
		t.Fatalf("second Ensure failed: %v", err)
	}
	if ws2.ID != ws1.ID || ws2.WorktreePath != ws1.WorktreePath {
		t.Fatalf("expected idempotent workspace %q, got %q", ws1.ID, ws2.ID)
	}
}

func TestShipSquashMergesAndCleansUp(t *testing.T) {
	repo := initTempRepo(t)
	mgr := NewManager(filepath.Join(t.TempDir(), "workspaces.json"))

	ws, err := mgr.Ensure(EnsureInput{
		RepoCWD:        repo,
		ConversationID: "conv-ship",
		Slug:           "player-dash",
	})
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}

	// Make two edits inside the isolated worktree (one committed, one uncommitted).
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "dash.go"), []byte("package game\nfunc Dash() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ws.WorktreePath, "add", "dash.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ws.WorktreePath, "commit", "-m", "wip dash"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "dash_test.go"), []byte("package game\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Main repo must still NOT have dash.go yet.
	if _, err := os.Stat(filepath.Join(repo, "dash.go")); !os.IsNotExist(err) {
		t.Fatalf("expected main repo to remain untouched before Ship")
	}

	shipped, err := mgr.Ship(ws.ID, "Add player dash mechanic")
	if err != nil {
		t.Fatalf("Ship failed: %v", err)
	}
	if shipped.Status != StatusShipped || shipped.ShippedCommit == "" {
		t.Fatalf("expected shipped with commit SHA, got %+v", shipped)
	}

	// Both files should now exist on main in a single squash commit.
	if _, err := os.Stat(filepath.Join(repo, "dash.go")); err != nil {
		t.Fatalf("expected dash.go on main after Ship: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "dash_test.go")); err != nil {
		t.Fatalf("expected dash_test.go on main after Ship: %v", err)
	}

	count, err := runGit(repo, "rev-list", "--count", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if count != "2" {
		t.Fatalf("expected 2 total commits on main (initial + 1 squash), got %s", count)
	}

	// Worktree directory and temporary branch should be removed.
	if _, err := os.Stat(ws.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("expected worktree directory to be removed")
	}
	if _, err := runGit(repo, "rev-parse", "--verify", ws.Branch); err == nil {
		t.Fatalf("expected temporary branch %s to be deleted", ws.Branch)
	}
}

func TestShipRejectsDirtyMainAndHandlesConflictCleanly(t *testing.T) {
	repo := initTempRepo(t)
	mgr := NewManager(filepath.Join(t.TempDir(), "workspaces.json"))

	ws, err := mgr.Ensure(EnsureInput{
		RepoCWD:        repo,
		ConversationID: "conv-conflict",
		Slug:           "readme-edit",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Edit README.md in worktree.
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "README.md"), []byte("# yo-game (worktree version)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Dirty main checkout -> Ship must refuse honestly without stashing.
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# yo-game (main dirty)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Ship(ws.ID, "Update README"); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("expected dirty-main error, got %v", err)
	}

	// Commit conflicting change on main -> Ship must detect conflict and leave main clean.
	if _, err := runGit(repo, "add", "README.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(repo, "commit", "-m", "main conflicting edit"); err != nil {
		t.Fatal(err)
	}

	res, err := mgr.Ship(ws.ID, "Update README")
	if err == nil {
		t.Fatalf("expected merge conflict error")
	}
	if res.Status != StatusConflict {
		t.Fatalf("expected status=conflict, got %q", res.Status)
	}
	st, _ := runGit(repo, "status", "--porcelain")
	if st != "" {
		t.Fatalf("expected main repo to be cleanly reset after conflict, got %q", st)
	}
}

func TestDiscardRemovesWorktreeAndBranch(t *testing.T) {
	repo := initTempRepo(t)
	mgr := NewManager(filepath.Join(t.TempDir(), "workspaces.json"))

	ws, err := mgr.Ensure(EnsureInput{
		RepoCWD:        repo,
		ConversationID: "conv-discard",
		Slug:           "experiment",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "scratch.txt"), []byte("discard me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	disc, err := mgr.Discard(ws.ID)
	if err != nil {
		t.Fatalf("Discard failed: %v", err)
	}
	if disc.Status != StatusDiscarded {
		t.Fatalf("expected discarded, got %q", disc.Status)
	}
	if _, err := os.Stat(ws.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("expected worktree dir removed")
	}
	if _, err := runGit(repo, "rev-parse", "--verify", ws.Branch); err == nil {
		t.Fatalf("expected branch %s deleted", ws.Branch)
	}
	if _, err := os.Stat(filepath.Join(repo, "scratch.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected main repo untouched")
	}
}
