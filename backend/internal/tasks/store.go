package tasks

import (
	"bufio"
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
	"yo-illuminate/backend/internal/workspace"
)

var (
	storeMu         sync.Mutex
	filesChangedRe  = regexp.MustCompile(`(\d+)\s+files?\s+changed`)
	insertionsRe    = regexp.MustCompile(`(\d+)\s+insertions?\(\+\)`)
	deletionsRe     = regexp.MustCompile(`(\d+)\s+deletions?\(-\)`)
	whitespaceRunRe = regexp.MustCompile(`\s+`)
)

// RecordInput defines the inputs accepted when logging a completed task.
type RecordInput struct {
	Title          string   `json:"title"`
	Summary        string   `json:"summary"`
	Status         string   `json:"status,omitempty"`
	CWD            string   `json:"cwd,omitempty"`
	Repo           string   `json:"repo,omitempty"`
	PlanPath       string   `json:"planPath,omitempty"`
	ConversationID string   `json:"conversationId,omitempty"`
	TranscriptPath string   `json:"transcriptPath,omitempty"`
	AgentKind      string   `json:"agentKind,omitempty"`
	Commit         string           `json:"commit,omitempty"`
	Verification   []string         `json:"verification,omitempty"`
	Workspace      *types.Workspace `json:"workspace,omitempty"`
}

func DefaultStorePath() string {
	return s1.AppPaths.CompletedTasksPath
}

func DefaultBrainDir() string {
	return s1.AppPaths.BrainDir
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func runGit(cwd string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func captureGitMetadata(cwd, commitRef string) (types.CompletedTaskGit, string) {
	var meta types.CompletedTaskGit
	if cwd == "" {
		return meta, ""
	}
	topLevel, err := runGit(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return meta, ""
	}
	repoName := filepath.Base(topLevel)

	if branch, err := runGit(cwd, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && branch != "" {
		meta.Branch = branch
	}

	ref := strings.TrimSpace(commitRef)
	if ref == "" {
		ref = "HEAD"
	}
	if full, err := runGit(cwd, "rev-parse", ref); err == nil && full != "" {
		meta.Commit = full
	}
	if short, err := runGit(cwd, "rev-parse", "--short", ref); err == nil && short != "" {
		meta.ShortSha = short
	}
	if stat, err := runGit(cwd, "show", "--shortstat", "--format=", ref); err == nil && stat != "" {
		if m := filesChangedRe.FindStringSubmatch(stat); len(m) == 2 {
			meta.FilesChanged, _ = strconv.Atoi(m[1])
		}
		if m := insertionsRe.FindStringSubmatch(stat); len(m) == 2 {
			meta.Insertions, _ = strconv.Atoi(m[1])
		}
		if m := deletionsRe.FindStringSubmatch(stat); len(m) == 2 {
			meta.Deletions, _ = strconv.Atoi(m[1])
		}
	}
	return meta, repoName
}

func inferConversationIDFromPlan(planPath, brainDir string) string {
	if planPath == "" || brainDir == "" {
		return ""
	}
	cleanPlan := filepath.Clean(planPath)
	cleanBrain := filepath.Clean(brainDir)
	rel, err := filepath.Rel(cleanBrain, cleanPlan)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) >= 2 && parts[0] != "" && parts[0] != "." {
		return parts[0]
	}
	return ""
}

func parsePlanMetadata(planPath string) types.CompletedTaskPlan {
	plan := types.CompletedTaskPlan{Path: planPath}
	if planPath == "" {
		return plan
	}
	raw, err := os.ReadFile(planPath)
	if err != nil {
		return plan
	}
	var excerptParts []string
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if plan.Title == "" {
				plan.Title = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			}
			continue
		}
		if len(excerptParts) < 4 {
			excerptParts = append(excerptParts, trimmed)
		}
	}
	if plan.Title == "" {
		plan.Title = filepath.Base(planPath)
	}
	if len(excerptParts) > 0 {
		ex := whitespaceRunRe.ReplaceAllString(strings.Join(excerptParts, " "), " ")
		runes := []rune(ex)
		if len(runes) > 220 {
			ex = strings.TrimSpace(string(runes[:217])) + "…"
		}
		plan.Excerpt = ex
	}
	return plan
}

// RecordCompleted builds a CompletedTask record, auto-capturing git & plan metadata,
// and appends it as a single JSONL line to storePath.
func RecordCompleted(storePath, brainDir string, in RecordInput) (types.CompletedTask, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return types.CompletedTask{}, errors.New("title is required")
	}

	cwd := strings.TrimSpace(in.CWD)
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(cwd); err == nil {
		cwd = abs
	}

	gitMeta, gitRepo := captureGitMetadata(cwd, in.Commit)

	ws := in.Workspace
	if ws == nil {
		if cid := strings.TrimSpace(in.ConversationID); cid != "" {
			ws = workspace.DefaultManager().FindByConversation(cid)
		}
		if ws == nil && cwd != "" {
			ws = workspace.DefaultManager().FindByPath(cwd)
		}
	}

	repo := strings.TrimSpace(in.Repo)
	if repo == "" {
		if ws != nil && ws.Repo != "" {
			repo = ws.Repo
		} else if gitRepo != "" {
			repo = gitRepo
		} else if cwd != "" {
			repo = filepath.Base(cwd)
		}
	}

	convID := strings.TrimSpace(in.ConversationID)
	planPath := strings.TrimSpace(in.PlanPath)
	if planPath != "" {
		if abs, err := filepath.Abs(planPath); err == nil {
			planPath = abs
		}
		if convID == "" {
			convID = inferConversationIDFromPlan(planPath, brainDir)
		}
	} else if convID != "" && brainDir != "" {
		candidate := filepath.Join(brainDir, convID, "implementation_plan.md")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			planPath = candidate
		}
	}

	transcriptPath := strings.TrimSpace(in.TranscriptPath)
	if transcriptPath == "" && convID != "" && brainDir != "" {
		candidate := filepath.Join(brainDir, convID, ".system_generated", "logs", "transcript_full.jsonl")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			transcriptPath = candidate
		}
	}

	agentKind := strings.TrimSpace(in.AgentKind)
	if agentKind == "" {
		agentKind = "agy"
	}

	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "completed"
	}

	verif := make([]string, 0, len(in.Verification))
	for _, v := range in.Verification {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			verif = append(verif, trimmed)
		}
	}

	now := time.Now().UTC()
	rec := types.CompletedTask{
		ID:           fmt.Sprintf("task-%d-%s", now.UnixMilli(), randomHex(3)),
		CompletedAt:  now.Format(time.RFC3339),
		Status:       status,
		Repo:         repo,
		CWD:          cwd,
		Title:        title,
		Summary:      strings.TrimSpace(in.Summary),
		Verification: verif,
		Agent: types.CompletedTaskAgent{
			Kind:           agentKind,
			ConversationID: convID,
			TranscriptPath: transcriptPath,
		},
		Plan:      parsePlanMetadata(planPath),
		Git:       gitMeta,
		Workspace: ws,
	}

	line, err := json.Marshal(rec)
	if err != nil {
		return types.CompletedTask{}, err
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(storePath), 0o755); err != nil {
		return types.CompletedTask{}, err
	}
	f, err := os.OpenFile(storePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return types.CompletedTask{}, err
	}
	defer f.Close()

	if _, err := f.Write(append(line, '\n')); err != nil {
		return types.CompletedTask{}, err
	}

	// Also mirror per-conversation JSON file under ~/.illuminate/conversations/<convID>.json
	if convID != "" && s1.AppPaths.ConversationsDir != "" {
		_ = appendConversationRecord(s1.AppPaths.ConversationsDir, convID, rec)
	}
	return rec, nil
}

func appendConversationRecord(convDir, convID string, rec types.CompletedTask) error {
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(convDir, filepath.Base(convID)+".json")
	var list []types.CompletedTask
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &list)
	}
	list = append([]types.CompletedTask{rec}, list...)
	out, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, out, 0o644)
}

// GroupByConversation groups completed tasks (already newest-first) by originating conversation ID.
func GroupByConversation(list []types.CompletedTask) []types.ConversationGroup {
	idxByKey := make(map[string]int)
	var groups []types.ConversationGroup
	for _, t := range list {
		key := strings.TrimSpace(t.Agent.ConversationID)
		if key == "" {
			if t.Repo != "" {
				key = "repo:" + t.Repo
			} else {
				key = "unassigned"
			}
		}
		if idx, ok := idxByKey[key]; ok {
			groups[idx].Tasks = append(groups[idx].Tasks, t)
		} else {
			idxByKey[key] = len(groups)
			groups = append(groups, types.ConversationGroup{
				ConversationID: key,
				AgentKind:      t.Agent.Kind,
				Repo:           t.Repo,
				LastCompleted:  t.CompletedAt,
				Tasks:          []types.CompletedTask{t},
			})
		}
	}
	if groups == nil {
		groups = []types.ConversationGroup{}
	}
	return groups
}

// LoadCompleted reads all completed task records from storePath, newest first.
func LoadCompleted(storePath string) ([]types.CompletedTask, error) {
	storeMu.Lock()
	defer storeMu.Unlock()

	f, err := os.Open(storePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []types.CompletedTask{}, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []types.CompletedTask
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec types.CompletedTask
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if rec.Verification == nil {
			rec.Verification = []string{}
		}
		out = append(out, rec)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// Reverse so newest records appear first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if out == nil {
		out = []types.CompletedTask{}
	}
	return out, nil
}

// ReadTaskPlan looks up a completed task by ID and reads its linked plan markdown.
func ReadTaskPlan(storePath, taskID string) types.CompletedTaskPlanResponse {
	id := strings.TrimSpace(taskID)
	if id == "" {
		return types.CompletedTaskPlanResponse{
			OK:    false,
			Error: "Missing task id.",
		}
	}
	list, err := LoadCompleted(storePath)
	if err != nil {
		return types.CompletedTaskPlanResponse{
			OK:     false,
			TaskID: id,
			Error:  err.Error(),
		}
	}
	for _, t := range list {
		if t.ID != id {
			continue
		}
		if t.Plan.Path == "" {
			return types.CompletedTaskPlanResponse{
				OK:     false,
				TaskID: id,
				Error:  "No implementation plan linked to this task.",
			}
		}
		raw, err := os.ReadFile(t.Plan.Path)
		if err != nil {
			return types.CompletedTaskPlanResponse{
				OK:     false,
				TaskID: id,
				Path:   t.Plan.Path,
				Title:  t.Plan.Title,
				Error:  fmt.Sprintf("Plan file unreadable: %v", err),
			}
		}
		return types.CompletedTaskPlanResponse{
			OK:      true,
			TaskID:  id,
			Path:    t.Plan.Path,
			Title:   t.Plan.Title,
			Content: string(raw),
		}
	}
	return types.CompletedTaskPlanResponse{
		OK:     false,
		TaskID: id,
		Error:  fmt.Sprintf("Completed task not found: %s", id),
	}
}
