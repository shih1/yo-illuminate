package daemon

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

var (
	runsMu sync.Mutex
	runs   []types.GodspeedRun
	loaded bool
)

func runsFilePath() string {
	return filepath.Join(s1.AppPaths.IlluminateDir, "godspeed-runs.json")
}

func loadRunsLocked() {
	if loaded {
		return
	}
	loaded = true
	raw, err := os.ReadFile(runsFilePath())
	if err != nil {
		return
	}
	_ = json.Unmarshal(raw, &runs)
}

func saveRunsLocked() {
	_ = os.MkdirAll(filepath.Dir(runsFilePath()), 0o755)
	if len(runs) > 25 {
		runs = runs[:25]
	}
	b, err := json.MarshalIndent(runs, "", "  ")
	if err == nil {
		_ = os.WriteFile(runsFilePath(), b, 0o644)
	}
}

func ListGodspeedRuns() []types.GodspeedRun {
	runsMu.Lock()
	defer runsMu.Unlock()
	loadRunsLocked()
	out := make([]types.GodspeedRun, len(runs))
	copy(out, runs)
	return out
}

func upsertRun(r types.GodspeedRun) {
	runsMu.Lock()
	defer runsMu.Unlock()
	loadRunsLocked()
	for i := range runs {
		if runs[i].ID == r.ID {
			runs[i] = r
			saveRunsLocked()
			return
		}
	}
	runs = append([]types.GodspeedRun{r}, runs...)
	saveRunsLocked()
}

func resolveResultURL(cwd string) (string, string) {
	if cwd == "" {
		return "", ""
	}
	// 1. Prefer an open GitHub PR URL if `gh` is installed and a PR exists for the current branch.
	ghCmd := exec.Command("gh", "pr", "view", "--json", "url", "-q", ".url")
	ghCmd.Dir = cwd
	if prOut, err := ghCmd.Output(); err == nil {
		if u := strings.TrimSpace(string(prOut)); strings.HasPrefix(u, "http") {
			return u, ""
		}
	}
	// 2. Fallback to GitHub commit URL derived from git origin + HEAD.
	shaCmd := exec.Command("git", "-C", cwd, "rev-parse", "HEAD")
	shaBytes, err := shaCmd.Output()
	if err != nil {
		return "", ""
	}
	sha := strings.TrimSpace(string(shaBytes))
	remoteCmd := exec.Command("git", "-C", cwd, "remote", "get-url", "origin")
	remBytes, err := remoteCmd.Output()
	if err != nil {
		return "", sha
	}
	rem := strings.TrimSpace(string(remBytes))
	rem = strings.TrimSuffix(rem, ".git")
	if strings.HasPrefix(rem, "git@github.com:") {
		rem = "https://github.com/" + strings.TrimPrefix(rem, "git@github.com:")
	}
	if strings.HasPrefix(rem, "https://github.com/") && sha != "" {
		return rem + "/commit/" + sha, sha
	}
	return "", sha
}
