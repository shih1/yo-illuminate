package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRevertShippedWorkspace(t *testing.T) {
	repo := initTempRepo(t)
	mgr := NewManager(filepath.Join(t.TempDir(), "workspaces.json"))

	ws, err := mgr.Ensure(EnsureInput{RepoCWD: repo, ConversationID: "conv-rev", Slug: "bad-change"})
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "buggy.txt"), []byte("oops\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	shipped, err := mgr.Ship(ws.ID, "Ship buggy change")
	if err != nil {
		t.Fatalf("Ship failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "buggy.txt")); err != nil {
		t.Fatalf("expected buggy.txt on main after ship: %v", err)
	}

	// Dirty main must block revert (Commandment 1: no silent stash).
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Revert(shipped.ID); err == nil {
		t.Fatalf("expected Revert to fail on dirty main")
	}
	_, _ = runGit(repo, "checkout", "--", "README.md")

	// Clean revert removes buggy.txt and records RevertedCommit.
	reverted, err := mgr.Revert(shipped.ID)
	if err != nil {
		t.Fatalf("Revert failed: %v", err)
	}
	if reverted.Status != StatusReverted {
		t.Fatalf("expected status=%q, got %q", StatusReverted, reverted.Status)
	}
	if reverted.RevertedCommit == "" {
		t.Fatalf("expected RevertedCommit to be populated")
	}
	if _, err := os.Stat(filepath.Join(repo, "buggy.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected buggy.txt to be removed by revert")
	}
}

func TestBisectFindsShippedWorkspaceCulprit(t *testing.T) {
	repo := initTempRepo(t)
	mgr := NewManager(filepath.Join(t.TempDir(), "workspaces.json"))

	shipTask := func(conv, slug, file, content string) string {
		t.Helper()
		ws, err := mgr.Ensure(EnsureInput{RepoCWD: repo, ConversationID: conv, Slug: slug})
		if err != nil {
			t.Fatalf("Ensure %s: %v", slug, err)
		}
		if err := os.WriteFile(filepath.Join(ws.WorktreePath, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		shipped, err := mgr.Ship(ws.ID, "ship "+slug)
		if err != nil {
			t.Fatalf("Ship %s: %v", slug, err)
		}
		return shipped.ID
	}

	goodID := shipTask("c1", "step-one", "a.txt", "ok\n")
	culpritID := shipTask("c2", "introduces-bug", "bug.txt", "BROKEN\n")
	badID := shipTask("c3", "step-three", "c.txt", "after\n")

	// Start bisect using workspace IDs directly (zero raw git SHAs).
	sess, err := mgr.BisectStart(repo, badID, goodID)
	if err != nil {
		t.Fatalf("BisectStart failed: %v", err)
	}
	if !sess.Active {
		t.Fatalf("expected bisect session to be active")
	}

	// Step until culprit is found by checking whether bug.txt exists.
	for i := 0; i < 6 && !sess.Found; i++ {
		_, err := os.Stat(filepath.Join(repo, "bug.txt"))
		verdict := "good"
		if err == nil {
			verdict = "bad"
		}
		sess, err = mgr.BisectStep(repo, verdict)
		if err != nil {
			t.Fatalf("BisectStep(%s) failed: %v", verdict, err)
		}
	}

	if !sess.Found {
		t.Fatalf("expected bisect to identify culprit, got: %+v", sess)
	}
	if sess.CulpritWorkspaceID != culpritID {
		t.Fatalf("expected culprit workspace %q, got %q (commit=%s)", culpritID, sess.CulpritWorkspaceID, sess.CulpritCommit)
	}
	if sess.CulpritSlug != "introduces-bug" {
		t.Fatalf("expected culprit slug 'introduces-bug', got %q", sess.CulpritSlug)
	}

	// Reset cleanly restores main.
	afterReset, err := mgr.BisectReset(repo)
	if err != nil {
		t.Fatalf("BisectReset failed: %v", err)
	}
	if afterReset.Active {
		t.Fatalf("expected bisect to be inactive after reset")
	}
	branch, _ := runGit(repo, "rev-parse", "--abbrev-ref", "HEAD")
	if strings.TrimSpace(branch) != "main" {
		t.Fatalf("expected HEAD back on main after reset, got %q", branch)
	}
}
