package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"yo-illuminate/backend/internal/types"
)

var (
	bisectFirstBadRe = regexp.MustCompile(`(?m)^([0-9a-f]{7,40})\s+is the first bad commit`)
	bisectStepsRe    = regexp.MustCompile(`roughly\s+(\d+)\s+steps?`)
)

func runGH(dir string, args ...string) (string, error) {
	if _, err := exec.LookPath("gh"); err != nil {
		return "", errors.New("gh CLI not found in PATH; install GitHub CLI (brew install gh) to use GitHub PR commands")
	}
	cmd := exec.Command("gh", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		if trimmed != "" {
			return trimmed, fmt.Errorf("gh %s: %s", strings.Join(args, " "), trimmed)
		}
		return "", fmt.Errorf("gh %s: %w", strings.Join(args, " "), err)
	}
	return trimmed, nil
}

// Revert creates a clean revert commit on baseBranch for a previously shipped workspace.
// History is never rewritten or force-pushed, preserving full bisectability.
func (m *Manager) Revert(id string) (types.Workspace, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return types.Workspace{}, errors.New("workspace id is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return types.Workspace{}, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return types.Workspace{}, fmt.Errorf("workspace %q not found", id)
	}

	ws := list[idx]
	if ws.Status == StatusReverted {
		return ws, fmt.Errorf("workspace %q was already reverted (%s)", id, ws.RevertedCommit)
	}
	if ws.Status != StatusShipped || strings.TrimSpace(ws.ShippedCommit) == "" {
		return ws, fmt.Errorf("workspace %q is %q and has no shipped commit to revert", id, ws.Status)
	}

	// Refuse to touch a dirty main checkout (Commandment 1: no silent stash/overwrite).
	mainStatus, err := runGit(ws.RepoRoot, "status", "--porcelain")
	if err != nil {
		return ws, err
	}
	if mainStatus != "" {
		return ws, errors.New("main repository has uncommitted changes; commit or clear them before reverting")
	}

	curBranch, err := runGit(ws.RepoRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ws, err
	}
	if curBranch != ws.BaseBranch {
		if _, err := runGit(ws.RepoRoot, "checkout", ws.BaseBranch); err != nil {
			return ws, err
		}
	}

	if _, err := runGit(ws.RepoRoot, "revert", "--no-edit", ws.ShippedCommit); err != nil {
		_, _ = runGit(ws.RepoRoot, "revert", "--abort")
		ws.LastError = fmt.Sprintf("revert conflict for %s (%s): %v", ws.ID, ws.ShippedCommit, err)
		ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		list[idx] = ws
		_ = m.saveLocked(list)
		return ws, errors.New(ws.LastError)
	}

	revSHA, _ := runGit(ws.RepoRoot, "rev-parse", "--short", "HEAD")
	ws.Status = StatusReverted
	ws.RevertedCommit = revSHA
	ws.LastError = ""
	ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	list[idx] = ws
	if err := m.saveLocked(list); err != nil {
		return ws, err
	}
	return ws, nil
}

// resolveRefOrWorkspace maps either a workspace ID (using its ShippedCommit) or a raw git ref to a commit SHA.
func resolveRefOrWorkspace(repoRoot, ref string, list []types.Workspace) string {
	r := strings.TrimSpace(ref)
	if r == "" {
		return ""
	}
	for _, ws := range list {
		if ws.ID == r && ws.ShippedCommit != "" {
			return ws.ShippedCommit
		}
	}
	return r
}

// matchWorkspaceByCommit finds a shipped workspace whose ShippedCommit matches commitSHA (prefix-safe).
func matchWorkspaceByCommit(repoRoot, commitSHA string, list []types.Workspace) *types.Workspace {
	fullSHA, err := runGit(repoRoot, "rev-parse", commitSHA)
	if err != nil {
		fullSHA = strings.TrimSpace(commitSHA)
	}
	shortSHA, _ := runGit(repoRoot, "rev-parse", "--short", commitSHA)
	for i := range list {
		ws := &list[i]
		if ws.RepoRoot != repoRoot || ws.ShippedCommit == "" {
			continue
		}
		if ws.ShippedCommit == shortSHA || strings.HasPrefix(fullSHA, ws.ShippedCommit) {
			return ws
		}
	}
	return nil
}

func (m *Manager) buildBisectSessionLocked(repoRoot, commonGitDir, output string, list []types.Workspace) types.BisectSession {
	sess := types.BisectSession{
		RepoRoot: repoRoot,
		Message:  strings.TrimSpace(output),
	}

	bisectStartFile := filepath.Join(commonGitDir, "BISECT_START")
	if raw, err := os.ReadFile(bisectStartFile); err == nil {
		sess.Active = true
		sess.BaseBranch = strings.TrimSpace(string(raw))
	}

	if mSteps := bisectStepsRe.FindStringSubmatch(output); len(mSteps) == 2 {
		sess.StepsRemaining, _ = strconv.Atoi(mSteps[1])
	}

	if mBad := bisectFirstBadRe.FindStringSubmatch(output); len(mBad) == 2 {
		culpritSHA := mBad[1]
		shortCulprit, err := runGit(repoRoot, "rev-parse", "--short", culpritSHA)
		if err != nil {
			shortCulprit = culpritSHA
		}
		subj, _ := runGit(repoRoot, "log", "-1", "--format=%s", culpritSHA)
		sess.Found = true
		sess.CulpritCommit = shortCulprit
		sess.CulpritSubject = subj
		if ws := matchWorkspaceByCommit(repoRoot, culpritSHA, list); ws != nil {
			sess.CulpritWorkspaceID = ws.ID
			sess.CulpritSlug = ws.Slug
		}
	}

	if sess.Active {
		if headShort, err := runGit(repoRoot, "rev-parse", "--short", "HEAD"); err == nil {
			sess.CurrentCommit = headShort
			sess.CurrentSubject, _ = runGit(repoRoot, "log", "-1", "--format=%s", "HEAD")
			if ws := matchWorkspaceByCommit(repoRoot, headShort, list); ws != nil {
				sess.CurrentWorkspaceID = ws.ID
				sess.CurrentSlug = ws.Slug
			}
		}
	}

	return sess
}

// BisectStart starts a zero-git regression search between a known-good and known-bad commit or workspace ID.
func (m *Manager) BisectStart(repoCWD, badRef, goodRef string) (types.BisectSession, error) {
	repoRoot, commonGitDir, err := resolveMainRepoRoot(repoCWD)
	if err != nil {
		return types.BisectSession{}, err
	}
	if strings.TrimSpace(goodRef) == "" {
		return types.BisectSession{}, errors.New("good ref or workspace id is required")
	}

	mainStatus, err := runGit(repoRoot, "status", "--porcelain")
	if err != nil {
		return types.BisectSession{}, err
	}
	if mainStatus != "" {
		return types.BisectSession{}, errors.New("repository has uncommitted changes; commit or clear them before bisecting")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	list, _ := m.loadLocked()
	bad := resolveRefOrWorkspace(repoRoot, badRef, list)
	if bad == "" {
		bad = "HEAD"
	}
	good := resolveRefOrWorkspace(repoRoot, goodRef, list)

	out, err := runGit(repoRoot, "bisect", "start", bad, good)
	if err != nil {
		return types.BisectSession{}, err
	}
	sess := m.buildBisectSessionLocked(repoRoot, commonGitDir, out, list)
	sess.BadRef = bad
	sess.GoodRef = good
	return sess, nil
}

// BisectStep advances an active bisect session with verdict "good", "bad", or "skip".
func (m *Manager) BisectStep(repoCWD, verdict string) (types.BisectSession, error) {
	v := strings.ToLower(strings.TrimSpace(verdict))
	if v != "good" && v != "bad" && v != "skip" {
		return types.BisectSession{}, fmt.Errorf("invalid bisect verdict %q (want good, bad, or skip)", verdict)
	}
	repoRoot, commonGitDir, err := resolveMainRepoRoot(repoCWD)
	if err != nil {
		return types.BisectSession{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	list, _ := m.loadLocked()
	out, err := runGit(repoRoot, "bisect", v)
	if err != nil {
		return types.BisectSession{}, err
	}
	return m.buildBisectSessionLocked(repoRoot, commonGitDir, out, list), nil
}

// BisectStatus returns the current bisect session state without mutating the repository.
func (m *Manager) BisectStatus(repoCWD string) (types.BisectSession, error) {
	repoRoot, commonGitDir, err := resolveMainRepoRoot(repoCWD)
	if err != nil {
		return types.BisectSession{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	list, _ := m.loadLocked()
	return m.buildBisectSessionLocked(repoRoot, commonGitDir, "", list), nil
}

// BisectReset exits an active bisect session and restores the original branch.
func (m *Manager) BisectReset(repoCWD string) (types.BisectSession, error) {
	repoRoot, commonGitDir, err := resolveMainRepoRoot(repoCWD)
	if err != nil {
		return types.BisectSession{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	list, _ := m.loadLocked()
	out, err := runGit(repoRoot, "bisect", "reset")
	if err != nil {
		return types.BisectSession{}, err
	}
	return m.buildBisectSessionLocked(repoRoot, commonGitDir, out, list), nil
}

// OpenPR checkpoints worktree edits, pushes the task branch to origin, and opens (or reuses) a GitHub PR via `gh`.
func (m *Manager) OpenPR(id, title, body string) (types.Workspace, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return types.Workspace{}, errors.New("workspace id is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return types.Workspace{}, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return types.Workspace{}, fmt.Errorf("workspace %q not found", id)
	}

	ws := list[idx]
	if ws.Status == StatusShipped || ws.Status == StatusDiscarded || ws.Status == StatusReverted {
		return ws, fmt.Errorf("workspace %q is %q and cannot open a PR", id, ws.Status)
	}

	prTitle := strings.TrimSpace(title)
	if prTitle == "" {
		prTitle = fmt.Sprintf("illuminate: %s", ws.Slug)
	}
	prBody := strings.TrimSpace(body)
	if prBody == "" {
		prBody = fmt.Sprintf("Automated PR from Illuminate workspace `%s` (`%s` -> `%s`).", ws.ID, ws.Branch, ws.BaseBranch)
	}

	// Checkpoint any uncommitted edits in the worktree onto ws.Branch before pushing.
	if st, err := os.Stat(ws.WorktreePath); err == nil && st.IsDir() {
		wtStatus, err := runGit(ws.WorktreePath, "status", "--porcelain")
		if err != nil {
			return ws, err
		}
		if wtStatus != "" {
			if _, err := runGit(ws.WorktreePath, "add", "-A"); err != nil {
				return ws, err
			}
			if _, err := runGit(ws.WorktreePath, "commit", "-m", prTitle); err != nil {
				return ws, err
			}
		}
	}

	aheadStr, err := runGit(ws.RepoRoot, "rev-list", "--count", fmt.Sprintf("%s..%s", ws.BaseBranch, ws.Branch))
	if err != nil {
		return ws, err
	}
	ahead, _ := strconv.Atoi(strings.TrimSpace(aheadStr))
	if ahead == 0 {
		return ws, errors.New("workspace has no changes to open a PR")
	}

	if _, err := runGit(ws.RepoRoot, "push", "-u", "origin", ws.Branch); err != nil {
		return ws, err
	}

	// Reuse existing PR for this branch if already open, otherwise create one.
	if info, err := fetchGHPR(ws.RepoRoot, ws.Branch); err == nil && info.URL != "" {
		applyGHPR(&ws, info)
	} else {
		if _, err := runGH(ws.RepoRoot, "pr", "create",
			"--base", ws.BaseBranch,
			"--head", ws.Branch,
			"--title", prTitle,
			"--body", prBody,
		); err != nil {
			return ws, err
		}
		if info, err := fetchGHPR(ws.RepoRoot, ws.Branch); err == nil {
			applyGHPR(&ws, info)
		}
	}

	ws.Status = StatusPROpen
	ws.LastError = ""
	ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	list[idx] = ws
	if err := m.saveLocked(list); err != nil {
		return ws, err
	}
	return ws, nil
}

// PRStatus refreshes live GitHub PR state and CI checks for a workspace via `gh pr view`.
func (m *Manager) PRStatus(id string) (types.Workspace, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return types.Workspace{}, errors.New("workspace id is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return types.Workspace{}, err
	}
	idx := -1
	for i := range list {
		if list[i].ID == id {
			idx = i
			break
		}
	}
	if idx == -1 {
		return types.Workspace{}, fmt.Errorf("workspace %q not found", id)
	}

	ws := list[idx]
	ref := ws.Branch
	if ws.PRNumber > 0 {
		ref = strconv.Itoa(ws.PRNumber)
	}
	info, err := fetchGHPR(ws.RepoRoot, ref)
	if err != nil {
		return ws, err
	}
	applyGHPR(&ws, info)
	if ws.PRState == "MERGED" {
		ws.Status = StatusShipped
	}
	ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	list[idx] = ws
	if err := m.saveLocked(list); err != nil {
		return ws, err
	}
	return ws, nil
}

// SyncBase pushes the repository's current branch to origin so shipped/reverted commits stay backed up on GitHub.
func (m *Manager) SyncBase(repoCWD string) (string, error) {
	repoRoot, _, err := resolveMainRepoRoot(repoCWD)
	if err != nil {
		return "", err
	}
	branch, err := runGit(repoRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if branch == "" || branch == "HEAD" {
		return "", errors.New("cannot sync detached HEAD")
	}
	if _, err := runGit(repoRoot, "push", "origin", branch); err != nil {
		return "", err
	}
	return branch, nil
}

type ghPRView struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	State  string `json:"state"`
	Checks []struct {
		Conclusion string `json:"conclusion"`
		Status     string `json:"status"`
		State      string `json:"state"`
	} `json:"statusCheckRollup"`
}

func fetchGHPR(repoRoot, ref string) (ghPRView, error) {
	raw, err := runGH(repoRoot, "pr", "view", ref, "--json", "number,url,state,statusCheckRollup")
	if err != nil {
		return ghPRView{}, err
	}
	var info ghPRView
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		return ghPRView{}, fmt.Errorf("parse gh pr view: %w", err)
	}
	return info, nil
}

func applyGHPR(ws *types.Workspace, info ghPRView) {
	ws.PRNumber = info.Number
	ws.PRURL = info.URL
	ws.PRState = info.State
	if len(info.Checks) == 0 {
		ws.ChecksState = ""
		return
	}
	hasPending := false
	for _, c := range info.Checks {
		conc := strings.ToUpper(strings.TrimSpace(c.Conclusion))
		st := strings.ToUpper(strings.TrimSpace(c.Status))
		legacy := strings.ToUpper(strings.TrimSpace(c.State))
		if conc == "FAILURE" || conc == "TIMED_OUT" || conc == "CANCELLED" || legacy == "FAILURE" || legacy == "ERROR" {
			ws.ChecksState = "FAILING"
			return
		}
		if (st != "" && st != "COMPLETED") || legacy == "PENDING" {
			hasPending = true
		}
	}
	if hasPending {
		ws.ChecksState = "PENDING"
	} else {
		ws.ChecksState = "PASSING"
	}
}
