package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/types"
)

func finPendingDir() string {
	return filepath.Join(s1.AppPaths.IlluminateDir, "fin-pending")
}

func safeConvFilename(convID string) string {
	convID = strings.TrimSpace(convID)
	if convID == "" {
		return ""
	}
	return filepath.Base(convID)
}

func FinPendingPath(convID string) string {
	name := safeConvFilename(convID)
	if name == "" || name == "." || name == "/" {
		return ""
	}
	return filepath.Join(finPendingDir(), name)
}

// MarkFinPending arms the /fin stop guard and callback for a conversation.
func MarkFinPending(convID, taskID string) {
	p := FinPendingPath(convID)
	if p == "" {
		return
	}
	_ = os.MkdirAll(finPendingDir(), 0o755)
	_ = os.WriteFile(p, []byte(strings.TrimSpace(taskID)+"\n"), 0o644)
}

func IsFinPending(convID string) bool {
	p := FinPendingPath(convID)
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return false
	}
	// Expire stale markers after 15 minutes so an abandoned turn never permanently locks a session.
	if time.Since(st.ModTime()) > 15*time.Minute {
		_ = os.Remove(p)
		return false
	}
	return true
}

func ClearFinPending(convID string) {
	if p := FinPendingPath(convID); p != "" {
		_ = os.Remove(p)
	}
}

// IsConversationFin returns true if convID has already completed with /fin.
func IsConversationFin(convID string) bool {
	convID = strings.TrimSpace(convID)
	if convID == "" {
		return false
	}
	runsMu.Lock()
	defer runsMu.Unlock()
	loadRunsLocked()
	for _, r := range runs {
		if r.ConversationID == convID && r.Status == "fin" {
			return true
		}
	}
	return false
}

// MarkConversationFin records a /fin completion in godspeed-runs.json so the HUD updates immediately.
func MarkConversationFin(convID, cwd, reason string) types.GodspeedRun {
	convID = strings.TrimSpace(convID)
	cwd = strings.TrimSpace(cwd)
	now := time.Now().UTC().Format(time.RFC3339)

	runsMu.Lock()
	loadRunsLocked()
	var existing *types.GodspeedRun
	for i := range runs {
		if runs[i].ConversationID == convID && runs[i].Status == "running" {
			cp := runs[i]
			existing = &cp
			break
		}
	}
	runsMu.Unlock()

	var run types.GodspeedRun
	if existing != nil {
		run = *existing
	} else {
		repo := ""
		if cwd != "" {
			repo = filepath.Base(cwd)
		}
		run = types.GodspeedRun{
			ID:             fmt.Sprintf("fin-%d", time.Now().UnixMilli()),
			ConversationID: convID,
			Repo:           repo,
			CWD:            cwd,
			StartedAt:      now,
		}
	}
	if run.CWD == "" && cwd != "" {
		run.CWD = cwd
	}
	if run.Repo == "" && run.CWD != "" {
		run.Repo = filepath.Base(run.CWD)
	}
	run.Status = "fin"
	run.FinishedAt = now
	if url, sha := resolveResultURL(run.CWD); url != "" || sha != "" {
		run.ResultURL = url
		run.CommitSHA = sha
	}
	if run.Summary == "" && strings.TrimSpace(reason) != "" {
		run.Summary = "Stopped via /fin (" + strings.TrimSpace(reason) + ")"
	}
	upsertRun(run)
	return run
}

type hookInput struct {
	HookEventName     string `json:"hookEventName"`
	ConversationID    string `json:"conversationId"`
	CWD               string `json:"cwd"`
	TerminationReason string `json:"terminationReason"`
}

func notifyDaemonFin(convID, cwd, reason string) {
	addr := strings.TrimSpace(os.Getenv("ILLUMINATE_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:17171"
	}
	body, _ := json.Marshal(map[string]string{
		"conversationId": convID,
		"cwd":            cwd,
		"reason":         reason,
	})
	client := &http.Client{Timeout: 300 * time.Millisecond}
	resp, err := client.Post("http://"+addr+"/api/agent/fin", "application/json", bytes.NewReader(body))
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

// HandleHook processes an Antigravity lifecycle hook payload from stdin and writes JSON to stdout.
func HandleHook(stdin io.Reader, stdout io.Writer) error {
	raw, err := io.ReadAll(stdin)
	if err != nil {
		_, _ = io.WriteString(stdout, "{}\n")
		return nil
	}
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		_, _ = io.WriteString(stdout, "{}\n")
		return nil
	}

	switch in.HookEventName {
	case "PreInvocation":
		if IsConversationFin(in.ConversationID) && !IsFinPending(in.ConversationID) {
			return json.NewEncoder(stdout).Encode(map[string]any{
				"injectSteps": []map[string]any{
					{
						"errorMessage": map[string]any{
							"userMessage": "This conversation finished with /fin. Start a new session or click Continue in Illuminate.",
						},
					},
				},
				"terminationBehavior": "terminate",
			})
		}
		_, _ = io.WriteString(stdout, "{}\n")
		return nil

	case "PreToolUse":
		if IsFinPending(in.ConversationID) {
			return json.NewEncoder(stdout).Encode(map[string]any{
				"decision": "deny",
				"reason":   "/fin already recorded completion for this turn. Print your concise wake-up summary and stop cleanly.",
			})
		}
		return json.NewEncoder(stdout).Encode(map[string]any{"decision": "allow"})

	case "Stop":
		if IsFinPending(in.ConversationID) {
			ClearFinPending(in.ConversationID)
			MarkConversationFin(in.ConversationID, in.CWD, in.TerminationReason)
			notifyDaemonFin(in.ConversationID, in.CWD, in.TerminationReason)
		}
		_, _ = io.WriteString(stdout, "{}\n")
		return nil

	default:
		_, _ = io.WriteString(stdout, "{}\n")
		return nil
	}
}
