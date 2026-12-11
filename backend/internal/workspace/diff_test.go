package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseUnifiedDiffBasicAndRenameAndBinary(t *testing.T) {
	raw := strings.Join([]string{
		"diff --git a/foo.go b/foo.go",
		"index 1111111..2222222 100644",
		"--- a/foo.go",
		"+++ b/foo.go",
		"@@ -1,4 +1,5 @@ package main",
		" package main",
		"-var x = 1",
		"+var x = 2",
		"+var y = 3",
		" func main() {}",
		"diff --git a/old name.txt b/new name.txt",
		"similarity index 90%",
		"rename from old name.txt",
		"rename to new name.txt",
		"--- a/old name.txt",
		"+++ b/new name.txt",
		"@@ -1,2 +1,2 @@",
		"-hello",
		"+hello world",
		" end",
		"diff --git a/img.png b/img.png",
		"new file mode 100644",
		"Binary files /dev/null and b/img.png differ",
		"diff --git a/removed.txt b/removed.txt",
		"deleted file mode 100644",
		"--- a/removed.txt",
		"+++ /dev/null",
		"@@ -1 +0,0 @@",
		"-bye",
	}, "\n")

	files, trunc := ParseUnifiedDiff(raw)
	if trunc {
		t.Fatalf("expected truncated=false")
	}
	if len(files) != 4 {
		t.Fatalf("expected 4 files, got %d", len(files))
	}

	// File 0: modified foo.go
	f0 := files[0]
	if f0.Path != "foo.go" || f0.Status != "M" || f0.Insertions != 2 || f0.Deletions != 1 {
		t.Fatalf("unexpected file 0: %+v", f0)
	}
	if len(f0.Hunks) != 1 || len(f0.Hunks[0].Lines) != 5 {
		t.Fatalf("unexpected hunks for file 0: %+v", f0.Hunks)
	}
	if f0.Hunks[0].Lines[1].Type != "del" || f0.Hunks[0].Lines[1].OldNum != 2 {
		t.Fatalf("unexpected del line: %+v", f0.Hunks[0].Lines[1])
	}
	if f0.Hunks[0].Lines[2].Type != "add" || f0.Hunks[0].Lines[2].NewNum != 2 {
		t.Fatalf("unexpected add line: %+v", f0.Hunks[0].Lines[2])
	}

	// File 1: renamed with spaces
	f1 := files[1]
	if f1.Status != "R" || f1.OldPath != "old name.txt" || f1.Path != "new name.txt" {
		t.Fatalf("unexpected rename file: %+v", f1)
	}

	// File 2: binary added
	f2 := files[2]
	if f2.Status != "A" || !f2.Binary || f2.Path != "img.png" {
		t.Fatalf("unexpected binary file: %+v", f2)
	}

	// File 3: deleted
	f3 := files[3]
	if f3.Status != "D" || f3.Deletions != 1 || f3.Path != "removed.txt" {
		t.Fatalf("unexpected deleted file: %+v", f3)
	}
}

func TestBuildDiffOnWorktreeAndShippedCommit(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit := func(dir string, args ...string) {
		t.Helper()
		if _, err := runGit(dir, args...); err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
	}
	mustGit(repo, "init", "-b", "main")
	mustGit(repo, "config", "user.email", "test@example.com")
	mustGit(repo, "config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(repo, "app.txt"), []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(repo, "add", ".")
	mustGit(repo, "commit", "-m", "initial")

	mgr := NewManager(filepath.Join(tmp, "workspaces.json"))
	ws, err := mgr.Ensure(EnsureInput{
		RepoCWD:        repo,
		ConversationID: "conv-diff-1",
		Slug:           "diff-test",
	})
	if err != nil {
		t.Fatalf("Ensure failed: %v", err)
	}

	// Modify tracked file + add untracked file inside isolated worktree.
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "app.txt"), []byte("line1\nline2-edited\nline3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws.WorktreePath, "new_file.go"), []byte("package foo\n\nfunc Hi() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	diff := mgr.BuildDiff(DiffInput{ConversationID: "conv-diff-1"})
	if !diff.OK {
		t.Fatalf("BuildDiff error: %s", diff.Error)
	}
	if diff.Source != "workspace" || diff.WorkspaceID != ws.ID {
		t.Fatalf("unexpected diff source/ws: %+v", diff)
	}
	if diff.TotalFiles != 2 {
		t.Fatalf("expected 2 files (1 modified + 1 untracked), got %d: %+v", diff.TotalFiles, diff.Files)
	}
	if diff.TotalAdd != 5 || diff.TotalDel != 1 {
		t.Fatalf("expected +5/-1, got +%d/-%d", diff.TotalAdd, diff.TotalDel)
	}

	// Ship workspace and verify BuildDiff switches to shipped commit diff.
	shipped, err := mgr.Ship(ws.ID, "ship diff test")
	if err != nil {
		t.Fatalf("Ship failed: %v", err)
	}
	if shipped.ShippedCommit == "" {
		t.Fatalf("expected shipped commit sha")
	}

	shippedDiff := mgr.BuildDiff(DiffInput{WorkspaceID: ws.ID})
	if !shippedDiff.OK || shippedDiff.Source != "commit" || shippedDiff.TotalFiles != 2 {
		t.Fatalf("unexpected shipped diff: %+v", shippedDiff)
	}
}
