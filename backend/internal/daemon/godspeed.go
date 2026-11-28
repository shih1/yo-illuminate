package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

// LaunchGodspeed dispatches `/godspeed` + `/fin` to an agy conversation asynchronously.
func LaunchGodspeed(pid int, convID, repo, cwd string) (types.GodspeedRun, error) {
	convID = strings.TrimSpace(convID)
	if convID == "" {
		return types.GodspeedRun{}, fmt.Errorf("conversationId is required to launch godspeed")
	}
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	if repo == "" && cwd != "" {
		repo = filepath.Base(cwd)
	}

	run := types.GodspeedRun{
		ID:             fmt.Sprintf("gs-%d", time.Now().UnixMilli()),
		PID:            pid,
		ConversationID: convID,
		Repo:           repo,
		CWD:            cwd,
		Status:         "running",
		StartedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	upsertRun(run)

	go func(r types.GodspeedRun) {
		prompt := "/godspeed Execute the locked plan end-to-end without asking questions. When done, apply /fin: run `illuminate complete`, summarize the result, and stop cleanly."
		cmd := exec.Command("agy", "--resume", r.ConversationID, "--dangerously-skip-permissions", "--print", prompt)
		if r.CWD != "" {
			cmd.Dir = r.CWD
		}
		var outBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &outBuf
		err := cmd.Run()

		r.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		url, sha := resolveResultURL(r.CWD)
		r.ResultURL = url
		r.CommitSHA = sha

		outStr := strings.TrimSpace(outBuf.String())
		if len(outStr) > 360 {
			outStr = outStr[len(outStr)-360:]
		}
		r.Summary = outStr

		if err != nil {
			r.Status = "error"
			r.Error = err.Error()
		} else {
			r.Status = "fin"
		}
		upsertRun(r)
	}(run)

	return run, nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func appleScriptEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// LaunchContinueAgent opens a new interactive agy session in Terminal seeded with the finished Godspeed context.
func LaunchContinueAgent(convID, repo, cwd, summary, resultURL string) error {
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	var seedParts []string
	seedParts = append(seedParts, fmt.Sprintf("You are continuing after a finished /godspeed + /fin run in repo %s (prior conversation: %s).", repo, convID))
	if resultURL != "" {
		seedParts = append(seedParts, "Result link: "+resultURL)
	}
	if summary != "" {
		seedParts = append(seedParts, "Last summary: "+summary)
	}
	seedParts = append(seedParts, "Inspect the recent git commits and transcript if needed, give a brief 2-line recap of what was shipped, and wait for my questions.")
	seedPrompt := strings.Join(seedParts, " ")

	shellCmd := fmt.Sprintf("cd %s && agy -i %s", shellSingleQuote(cwd), shellSingleQuote(seedPrompt))
	script := fmt.Sprintf(`tell application "Terminal"
	activate
	do script "%s"
end tell`, appleScriptEscape(shellCmd))

	return exec.Command("osascript", "-e", script).Run()
}
