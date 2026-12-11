package daemon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"yo-illuminate/backend/internal/workspace"
)

func initDaemonTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "test@illuminate.local")
	run("config", "user.name", "Illuminate Test")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "main.txt")
	run("commit", "-m", "init")
	return dir
}

func TestWorkspaceAPIShipAndDiscard(t *testing.T) {
	repo := initDaemonTestRepo(t)
	mgr := workspace.NewManager(filepath.Join(t.TempDir(), "workspaces.json"))
	srv := &Server{workspaces: mgr}
	h := srv.Handler()

	// Create workspace 1 for shipping.
	ws1, err := mgr.Ensure(workspace.EnsureInput{RepoCWD: repo, ConversationID: "c1", Slug: "ship-me"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws1.WorktreePath, "feature.txt"), []byte("new feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// GET /api/workspaces
	req := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/workspaces status=%d body=%s", rec.Code, rec.Body.String())
	}

	// POST /api/workspace/ship
	body, _ := json.Marshal(map[string]string{"id": ws1.ID, "message": "Ship feature"})
	req = httptest.NewRequest(http.MethodPost, "/api/workspace/ship", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/workspace/ship status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repo, "feature.txt")); err != nil {
		t.Fatalf("expected feature.txt on main after API ship: %v", err)
	}

	// Create workspace 2 and discard via POST /api/workspace/discard.
	ws2, err := mgr.Ensure(workspace.EnsureInput{RepoCWD: repo, ConversationID: "c2", Slug: "drop-me"})
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]string{"id": ws2.ID})
	req = httptest.NewRequest(http.MethodPost, "/api/workspace/discard", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/workspace/discard status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(ws2.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("expected discarded worktree to be removed")
	}

	// POST /api/workspace/revert on shipped ws1
	body, _ = json.Marshal(map[string]string{"id": ws1.ID})
	req = httptest.NewRequest(http.MethodPost, "/api/workspace/revert", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/workspace/revert status=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repo, "feature.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected feature.txt removed after API revert")
	}

	// GET /api/bisect/status (inactive)
	req = httptest.NewRequest(http.MethodGet, "/api/bisect/status?repoCwd="+repo, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/bisect/status status=%d body=%s", rec.Code, rec.Body.String())
	}
}
