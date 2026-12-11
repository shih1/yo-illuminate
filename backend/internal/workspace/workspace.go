package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

const (
	StatusIsolated  = "isolated"
	StatusPROpen    = "pr_open"
	StatusShipped   = "shipped"
	StatusReverted  = "reverted"
	StatusDiscarded = "discarded"
	StatusConflict  = "conflict"

	worktreeRelDir = ".illuminate/worktrees"
	excludePattern = ".illuminate/worktrees/"
)

var (
	nonSlugRe      = regexp.MustCompile(`[^a-z0-9]+`)
	filesChangedRe = regexp.MustCompile(`(\d+)\s+files?\s+changed`)
	insertionsRe   = regexp.MustCompile(`(\d+)\s+insertions?\(\+\)`)
	deletionsRe    = regexp.MustCompile(`(\d+)\s+deletions?\(-\)`)

	defaultMgrOnce sync.Once
	defaultMgr     *Manager
)

// EnsureInput defines inputs for creating or reusing an isolated task workspace.
type EnsureInput struct {
	RepoCWD        string `json:"repoCwd,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
	Slug           string `json:"slug,omitempty"`
}

// Manager provides higher-order, git-free workspace operations persisted in workspaces.json.
type Manager struct {
	mu        sync.Mutex
	storePath string
}

// NewManager creates a Manager backed by storePath.
func NewManager(storePath string) *Manager {
	return &Manager{storePath: storePath}
}

// DefaultStorePath returns ~/.illuminate/workspaces.json.
func DefaultStorePath() string {
	return filepath.Join(s1.AppPaths.IlluminateDir, "workspaces.json")
}

// DefaultManager returns the process-wide workspace Manager.
func DefaultManager() *Manager {
	defaultMgrOnce.Do(func() {
		defaultMgr = NewManager(DefaultStorePath())
	})
	return defaultMgr
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func sanitizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 28 {
		s = strings.Trim(s[:28], "-")
	}
	if s == "" {
		return "task"
	}
	return s
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		if trimmed != "" {
			return trimmed, fmt.Errorf("git %s: %s", strings.Join(args, " "), trimmed)
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return trimmed, nil
}

// resolveMainRepoRoot returns the main repository root and common .git directory,
// resolving back to the primary checkout even if cwd is already inside a worktree.
func resolveMainRepoRoot(cwd string) (repoRoot string, commonGitDir string, err error) {
	if strings.TrimSpace(cwd) == "" {
		cwd, err = os.Getwd()
		if err != nil {
			return "", "", err
		}
	}
	absCWD, err := filepath.Abs(cwd)
	if err != nil {
		return "", "", err
	}
	commonRaw, err := runGit(absCWD, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", "", fmt.Errorf("not inside a git repository (%s): %w", absCWD, err)
	}
	if !filepath.IsAbs(commonRaw) {
		commonRaw = filepath.Join(absCWD, commonRaw)
	}
	commonGitDir = filepath.Clean(commonRaw)

	// For standard repos, commonGitDir is <repoRoot>/.git.
	if filepath.Base(commonGitDir) == ".git" {
		repoRoot = filepath.Dir(commonGitDir)
	} else {
		top, err := runGit(absCWD, "rev-parse", "--show-toplevel")
		if err != nil {
			return "", "", err
		}
		repoRoot = filepath.Clean(top)
	}
	if resolved, err := filepath.EvalSymlinks(repoRoot); err == nil {
		repoRoot = resolved
	}
	if resolved, err := filepath.EvalSymlinks(commonGitDir); err == nil {
		commonGitDir = resolved
	}
	return repoRoot, commonGitDir, nil
}

// ensureLocalExclude adds .illuminate/worktrees/ to <commonGitDir>/info/exclude
// so worktrees inside the repo never dirty git status or modify tracked .gitignore.
func ensureLocalExclude(commonGitDir string) error {
	excludePath := filepath.Join(commonGitDir, "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(excludePath), 0o755); err != nil {
		return err
	}
	existing, _ := os.ReadFile(excludePath)
	for _, line := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(line) == excludePattern {
			return nil
		}
	}
	prefix := ""
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		prefix = "\n"
	}
	f, err := os.OpenFile(excludePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(prefix + excludePattern + "\n")
	return err
}

func (m *Manager) loadLocked() ([]types.Workspace, error) {
	raw, err := os.ReadFile(m.storePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []types.Workspace{}, nil
		}
		return nil, err
	}
	var list []types.Workspace
	if err := json.Unmarshal(raw, &list); err != nil {
		return []types.Workspace{}, nil
	}
	return list, nil
}

func (m *Manager) saveLocked(list []types.Workspace) error {
	if err := os.MkdirAll(filepath.Dir(m.storePath), 0o755); err != nil {
		return err
	}
	if len(list) > 100 {
		list = list[:100]
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.storePath, b, 0o644)
}

func parseShortstat(stat string) (files, ins, del int) {
	if m := filesChangedRe.FindStringSubmatch(stat); len(m) == 2 {
		files, _ = strconv.Atoi(m[1])
	}
	if m := insertionsRe.FindStringSubmatch(stat); len(m) == 2 {
		ins, _ = strconv.Atoi(m[1])
	}
	if m := deletionsRe.FindStringSubmatch(stat); len(m) == 2 {
		del, _ = strconv.Atoi(m[1])
	}
	return
}

func refreshWorkspaceStats(ws *types.Workspace) {
	if ws == nil || (ws.Status != StatusIsolated && ws.Status != StatusPROpen && ws.Status != StatusConflict) {
		return
	}
	st, err := os.Stat(ws.WorktreePath)
	if err != nil || !st.IsDir() {
		return
	}
	// Diff working tree (including staged + committed on branch) against baseBranch.
	stat, err := runGit(ws.WorktreePath, "diff", "--shortstat", ws.BaseBranch)
	if err == nil && stat != "" {
		ws.FilesChanged, ws.Insertions, ws.Deletions = parseShortstat(stat)
		ws.HasChanges = ws.FilesChanged > 0 || ws.Insertions > 0 || ws.Deletions > 0
	} else {
		ws.FilesChanged, ws.Insertions, ws.Deletions = 0, 0, 0
		ws.HasChanges = false
	}
	// Also detect untracked files inside the worktree.
	if porcelain, err := runGit(ws.WorktreePath, "status", "--porcelain"); err == nil && porcelain != "" {
		ws.HasChanges = true
		if ws.FilesChanged == 0 {
			ws.FilesChanged = len(strings.Split(porcelain, "\n"))
		}
	}
}

// Ensure creates (or idempotently reuses for ConversationID) an isolated git worktree
// inside <repoRoot>/.illuminate/worktrees/<id>.
func (m *Manager) Ensure(in EnsureInput) (types.Workspace, error) {
	repoRoot, commonGitDir, err := resolveMainRepoRoot(in.RepoCWD)
	if err != nil {
		return types.Workspace{}, err
	}
	if err := ensureLocalExclude(commonGitDir); err != nil {
		return types.Workspace{}, fmt.Errorf("configure local git exclude: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return types.Workspace{}, err
	}

	convID := strings.TrimSpace(in.ConversationID)
	if convID != "" {
		for i := range list {
			ws := &list[i]
			if ws.ConversationID == convID && ws.RepoRoot == repoRoot && (ws.Status == StatusIsolated || ws.Status == StatusConflict) {
				if st, err := os.Stat(ws.WorktreePath); err == nil && st.IsDir() {
					refreshWorkspaceStats(ws)
					return *ws, nil
				}
			}
		}
	}

	baseBranch, err := runGit(repoRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || baseBranch == "" || baseBranch == "HEAD" {
		// Detached HEAD fallback: use commit SHA as base ref.
		sha, shaErr := runGit(repoRoot, "rev-parse", "--short", "HEAD")
		if shaErr != nil {
			return types.Workspace{}, fmt.Errorf("repository has no commits yet: %w", shaErr)
		}
		baseBranch = sha
	}

	slug := sanitizeSlug(in.Slug)
	suffix := randomHex(3)
	id := fmt.Sprintf("%s-%s", slug, suffix)
	branch := fmt.Sprintf("illuminate/%s", id)
	worktreePath := filepath.Join(repoRoot, worktreeRelDir, id)

	if err := os.MkdirAll(filepath.Dir(worktreePath), 0o755); err != nil {
		return types.Workspace{}, err
	}

	if _, err := runGit(repoRoot, "worktree", "add", "-b", branch, worktreePath, baseBranch); err != nil {
		return types.Workspace{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ws := types.Workspace{
		ID:             id,
		Repo:           filepath.Base(repoRoot),
		RepoRoot:       repoRoot,
		WorktreePath:   worktreePath,
		Branch:         branch,
		BaseBranch:     baseBranch,
		ConversationID: convID,
		Slug:           slug,
		Status:         StatusIsolated,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	list = append([]types.Workspace{ws}, list...)
	if err := m.saveLocked(list); err != nil {
		return types.Workspace{}, err
	}
	return ws, nil
}

// List returns all recorded workspaces (newest first), refreshing live diff stats for active ones.
func (m *Manager) List() ([]types.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return nil, err
	}
	for i := range list {
		refreshWorkspaceStats(&list[i])
	}
	return list, nil
}

// Get returns a single workspace by ID with refreshed live stats.
func (m *Manager) Get(id string) (types.Workspace, error) {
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
	for i := range list {
		if list[i].ID == id {
			refreshWorkspaceStats(&list[i])
			return list[i], nil
		}
	}
	return types.Workspace{}, fmt.Errorf("workspace %q not found", id)
}

// FindByConversation returns the newest workspace linked to convID, if any.
func (m *Manager) FindByConversation(convID string) *types.Workspace {
	convID = strings.TrimSpace(convID)
	if convID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return nil
	}
	for i := range list {
		if list[i].ConversationID == convID {
			ws := list[i]
			refreshWorkspaceStats(&ws)
			return &ws
		}
	}
	return nil
}

// FindByPath returns the workspace whose WorktreePath contains cwd, if any.
func (m *Manager) FindByPath(cwd string) *types.Workspace {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return nil
	}
	absCWD, err := filepath.Abs(cwd)
	if err != nil {
		return nil
	}
	if resolved, err := filepath.EvalSymlinks(absCWD); err == nil {
		absCWD = resolved
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadLocked()
	if err != nil {
		return nil
	}
	for i := range list {
		wt := filepath.Clean(list[i].WorktreePath)
		if absCWD == wt || strings.HasPrefix(absCWD, wt+string(filepath.Separator)) {
			ws := list[i]
			refreshWorkspaceStats(&ws)
			return &ws
		}
	}
	return nil
}

// Ship squash-merges the workspace's task branch into its base branch in repoRoot,
// then removes the worktree and deletes the temporary branch.
func (m *Manager) Ship(id, commitMsg string) (types.Workspace, error) {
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
	if ws.Status == StatusShipped {
		return ws, fmt.Errorf("workspace %q is already shipped", id)
	}
	if ws.Status == StatusDiscarded {
		return ws, fmt.Errorf("workspace %q was already discarded", id)
	}

	// 1. Refuse to touch a dirty main checkout (obeys Commandment 1: no silent stash/overwrite).
	mainStatus, err := runGit(ws.RepoRoot, "status", "--porcelain")
	if err != nil {
		return ws, err
	}
	if mainStatus != "" {
		return ws, errors.New("main repository has uncommitted changes; commit or clear them before shipping")
	}

	msg := strings.TrimSpace(commitMsg)
	if msg == "" {
		msg = fmt.Sprintf("illuminate: %s", ws.Slug)
	}

	// 2. If the worktree itself has uncommitted edits, checkpoint them onto the task branch first.
	if st, err := os.Stat(ws.WorktreePath); err == nil && st.IsDir() {
		wtStatus, err := runGit(ws.WorktreePath, "status", "--porcelain")
		if err != nil {
			return ws, err
		}
		if wtStatus != "" {
			if _, err := runGit(ws.WorktreePath, "add", "-A"); err != nil {
				return ws, err
			}
			if _, err := runGit(ws.WorktreePath, "commit", "-m", msg); err != nil {
				return ws, err
			}
		}
	}

	// 3. Verify the task branch actually has changes relative to baseBranch.
	aheadCountStr, err := runGit(ws.RepoRoot, "rev-list", "--count", fmt.Sprintf("%s..%s", ws.BaseBranch, ws.Branch))
	if err != nil {
		return ws, err
	}
	aheadCount, _ := strconv.Atoi(strings.TrimSpace(aheadCountStr))
	if aheadCount == 0 {
		return ws, errors.New("workspace has no changes to ship")
	}

	// Capture final diff stats before squash-merging.
	if stat, err := runGit(ws.RepoRoot, "diff", "--shortstat", fmt.Sprintf("%s...%s", ws.BaseBranch, ws.Branch)); err == nil && stat != "" {
		ws.FilesChanged, ws.Insertions, ws.Deletions = parseShortstat(stat)
		ws.HasChanges = true
	}

	// 4. Ensure main checkout is on baseBranch (safe since mainStatus is clean).
	curBranch, err := runGit(ws.RepoRoot, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ws, err
	}
	if curBranch != ws.BaseBranch {
		if _, err := runGit(ws.RepoRoot, "checkout", ws.BaseBranch); err != nil {
			return ws, err
		}
	}

	// 5. Squash-merge into baseBranch; abort cleanly on conflict so main stays unbroken.
	if _, err := runGit(ws.RepoRoot, "merge", "--squash", ws.Branch); err != nil {
		_, _ = runGit(ws.RepoRoot, "reset", "--merge")
		ws.Status = StatusConflict
		ws.LastError = fmt.Sprintf("merge conflict shipping %s into %s: %v", ws.Branch, ws.BaseBranch, err)
		ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		list[idx] = ws
		_ = m.saveLocked(list)
		return ws, errors.New(ws.LastError)
	}

	// Verify squash produced staged changes before committing.
	staged, err := runGit(ws.RepoRoot, "diff", "--cached", "--name-only")
	if err != nil {
		return ws, err
	}
	if staged == "" {
		return ws, errors.New("workspace changes are already identical to base branch")
	}

	if _, err := runGit(ws.RepoRoot, "commit", "-m", msg); err != nil {
		return ws, err
	}
	shippedSHA, _ := runGit(ws.RepoRoot, "rev-parse", "--short", "HEAD")

	// 6. Remove worktree and delete temporary branch cleanly.
	_, _ = runGit(ws.RepoRoot, "worktree", "remove", "--force", ws.WorktreePath)
	_ = os.RemoveAll(ws.WorktreePath)
	_, _ = runGit(ws.RepoRoot, "worktree", "prune")
	_, _ = runGit(ws.RepoRoot, "branch", "-D", ws.Branch)

	ws.Status = StatusShipped
	ws.ShippedCommit = shippedSHA
	ws.LastError = ""
	ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	list[idx] = ws
	if err := m.saveLocked(list); err != nil {
		return ws, err
	}
	return ws, nil
}

// Discard removes the isolated worktree and deletes the temporary branch without touching baseBranch.
func (m *Manager) Discard(id string) (types.Workspace, error) {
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
	if ws.Status == StatusShipped {
		return ws, fmt.Errorf("workspace %q is already shipped and cannot be discarded", id)
	}

	_, _ = runGit(ws.RepoRoot, "worktree", "remove", "--force", ws.WorktreePath)
	_ = os.RemoveAll(ws.WorktreePath)
	_, _ = runGit(ws.RepoRoot, "worktree", "prune")
	_, _ = runGit(ws.RepoRoot, "branch", "-D", ws.Branch)

	ws.Status = StatusDiscarded
	ws.LastError = ""
	ws.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	list[idx] = ws
	if err := m.saveLocked(list); err != nil {
		return ws, err
	}
	return ws, nil
}
