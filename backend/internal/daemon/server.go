package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"yo-illuminate/backend/internal/agents"
	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/tasks"
	"yo-illuminate/backend/internal/types"
)

type Server struct{}

func NewServer() *Server {
	return &Server{}
}

func mergeS1Status(probeStatus types.S1ServerBadgeStatus, s1Proc *types.ProcessInfo) types.S1ServerBadgeStatus {
	out := probeStatus
	if probeStatus.Status == "scoring" {
		out.Status = "scoring"
	} else if s1Proc != nil || probeStatus.Status == "online" {
		out.Status = "online"
		out.Running = true
	} else {
		out.Status = "offline"
		out.Running = false
	}
	if out.Model == "" {
		out.Model = "Clef-Flash"
	}
	return out
}

func (s *Server) GetCurrentPayload() types.HudStatePayload {
	activeEndpoint := s1.EffectiveDefaultS1URL()
	activeAPIModel := "clef-flash"

	completedTasks, _ := tasks.LoadCompleted(tasks.DefaultStorePath())
	if completedTasks == nil {
		completedTasks = []types.CompletedTask{}
	}
	conversations := tasks.GroupByConversation(completedTasks)

	disc := agents.DiscoverAgents(agents.ScoreOptions{
		S1Endpoint: activeEndpoint,
		S1Model:    activeAPIModel,
		S1ModelID:  activeAPIModel,
	})

	godspeedRuns := ListGodspeedRuns()

	// Reconcile live agents with completed tasks / fin runs:
	// if a conversation was completed at or after its latest user prompt, mark it COMPLETE (not READY).
	latestDoneByConv := make(map[string]types.CompletedTask)
	for _, t := range completedTasks {
		cid := strings.TrimSpace(t.Agent.ConversationID)
		if cid == "" {
			continue
		}
		if _, exists := latestDoneByConv[cid]; !exists {
			latestDoneByConv[cid] = t
		}
	}
	latestFinByConv := make(map[string]types.GodspeedRun)
	for _, r := range godspeedRuns {
		if r.Status == "fin" && r.ConversationID != "" {
			if _, exists := latestFinByConv[r.ConversationID]; !exists {
				latestFinByConv[r.ConversationID] = r
			}
		}
	}

	for i := range disc.Agents {
		ag := &disc.Agents[i]
		if ag.ConversationID == "" {
			continue
		}
		var doneMs int64
		var doneAt, taskID, resURL, taskCWD string

		if t, ok := latestDoneByConv[ag.ConversationID]; ok {
			if ts, err := time.Parse(time.RFC3339, t.CompletedAt); err == nil {
				doneMs = ts.UnixMilli()
				doneAt = t.CompletedAt
				taskID = t.ID
				taskCWD = t.CWD
			}
		}
		if r, ok := latestFinByConv[ag.ConversationID]; ok && r.FinishedAt != "" {
			if ts, err := time.Parse(time.RFC3339, r.FinishedAt); err == nil && ts.UnixMilli() >= doneMs {
				doneMs = ts.UnixMilli()
				doneAt = r.FinishedAt
				resURL = r.ResultURL
				if taskCWD == "" {
					taskCWD = r.CWD
				}
			}
		}

		if doneMs > 0 && (ag.LastUserPromptMs == 0 || doneMs+5000 >= ag.LastUserPromptMs) {
			ag.IsCompleted = true
			ag.CTAReady = false
			ag.CompletedAt = doneAt
			ag.CompletedTaskID = taskID
			if resURL == "" {
				cwd := taskCWD
				if cwd == "" && ag.CWDFull != nil {
					cwd = *ag.CWDFull
				}
				if u, _ := resolveResultURL(cwd); u != "" {
					resURL = u
				}
			}
			ag.ResultURL = resURL
		}
	}

	return types.HudStatePayload{
		OK:             true,
		Agents:         disc.Agents,
		CompletedTasks: completedTasks,
		Conversations:  conversations,
		GodspeedRuns:   godspeedRuns,
		LiveCount:      disc.LiveCount,
		S1Server:       mergeS1Status(disc.S1Server, disc.S1Proc),
		UpdatedAt:      disc.UpdatedAt,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "illuminate-go-daemon"})
	})

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.GetCurrentPayload())
	})

	// Minimal statusline endpoint for Claude Code / Codex status bars.
	mux.HandleFunc("/api/statusline", func(w http.ResponseWriter, r *http.Request) {
		payload := s.GetCurrentPayload()
		pidStr := strings.TrimSpace(r.URL.Query().Get("pid"))
		var matched *types.AgentCard
		if pidStr != "" {
			if pid, err := strconv.Atoi(pidStr); err == nil {
				for i := range payload.Agents {
					if payload.Agents[i].PID != nil && *payload.Agents[i].PID == pid {
						matched = &payload.Agents[i]
						break
					}
				}
			}
		} else if len(payload.Agents) > 0 {
			matched = &payload.Agents[0]
		}
		if matched == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"liveCount": payload.LiveCount,
				"s1Status":  payload.S1Server.Status,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"pid":              matched.PID,
			"kind":             matched.Kind,
			"modelProvider":    matched.ModelProvider,
			"repo":             matched.Repo,
			"pPercent":         matched.PPercent,
			"ctaReady":         matched.CTAReady,
			"s1Status":         matched.S1Status,
			"contextTokens":    matched.ContextTokens,
			"humanPhraseCount": matched.Metrics.HumanPhraseCount,
			"liveCount":        payload.LiveCount,
		})
	})

	// Direct P(godspeed | context) scoring endpoint for external tools and skills.
	mux.HandleFunc("/api/s1/godspeed", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			Context   string   `json:"context"`
			ModelType string   `json:"modelType"`
			History   []string `json:"history"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		stateText := strings.TrimSpace(req.Context)
		if len(req.History) > 0 {
			stateText = strings.TrimSpace(strings.Join(req.History, "\n") + "\n\n" + stateText)
		}
		if stateText == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "context is required"})
			return
		}
		endpoint := s1.EffectiveDefaultS1URL()
		res, err := s1.ProbeSystemOne(stateText, s1.ProbeOptions{Endpoint: endpoint, Model: "clef-flash"})
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		phrases := agents.CountHumanPhrases(append(req.History, req.Context))
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"pConfidence":      res.PConfidence,
			"pPercent":         res.PPercent,
			"ctaReady":         res.PPercent >= agents.CTAReadyPct,
			"humanPhraseCount": phrases,
			"modelType":        req.ModelType,
			"s1Model":          res.Model,
			"inputTokens":      res.InputTokens,
			"latencyMs":        res.LatencyMs,
		})
	})

	// Read-only GET for completed tasks (written to disk directly via CLI).
	mux.HandleFunc("/api/tasks/completed", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
				"ok":    false,
				"error": "read-only endpoint; write completed tasks to disk via `illuminate complete`",
			})
			return
		}
		list, err := tasks.LoadCompleted(tasks.DefaultStorePath())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		convFilter := strings.TrimSpace(r.URL.Query().Get("conversation"))
		if convFilter != "" {
			var filtered []types.CompletedTask
			for _, t := range list {
				if t.Agent.ConversationID == convFilter {
					filtered = append(filtered, t)
				}
			}
			if filtered == nil {
				filtered = []types.CompletedTask{}
			}
			list = filtered
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"tasks":         list,
			"conversations": tasks.GroupByConversation(list),
		})
	})

	mux.HandleFunc("/api/tasks/plan", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		res := tasks.ReadTaskPlan(tasks.DefaultStorePath(), id)
		writeJSON(w, http.StatusOK, res)
	})

	// Local Braintrust-style turn trace viewer endpoint: GET /api/trace?pid=<pid> or ?conversation=<id>
	mux.HandleFunc("/api/trace", func(w http.ResponseWriter, r *http.Request) {
		pidStr := strings.TrimSpace(r.URL.Query().Get("pid"))
		convID := strings.TrimSpace(r.URL.Query().Get("conversation"))
		var filePath string
		var pidPtr *int
		var repo string

		if pidStr != "" {
			pid, err := strconv.Atoi(pidStr)
			if err != nil || pid <= 0 {
				writeJSON(w, http.StatusBadRequest, types.TraceResponse{OK: false, Error: "invalid pid"})
				return
			}
			pidPtr = &pid
			fp, proc := agents.FindTranscriptForPID(pid)
			filePath = fp
			if proc != nil && proc.RepoFromCWD != nil {
				repo = *proc.RepoFromCWD
			}
		} else if convID != "" {
			filePath = agents.ResolveTranscriptByConversation(convID)
		} else {
			writeJSON(w, http.StatusBadRequest, types.TraceResponse{OK: false, Error: "pid or conversation is required"})
			return
		}

		if filePath == "" {
			writeJSON(w, http.StatusNotFound, types.TraceResponse{OK: false, PID: pidPtr, ConversationID: convID, Error: "transcript not found"})
			return
		}

		trace, err := agents.LoadTurnTrace(filePath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, types.TraceResponse{OK: false, PID: pidPtr, Error: err.Error()})
			return
		}
		trace.PID = pidPtr
		if trace.Repo == "" && repo != "" {
			trace.Repo = repo
		}
		writeJSON(w, http.StatusOK, trace)
	})

	// S1 Model Kwargs / context diagnostics endpoint for the HUD Telemetry tab:
	// GET /api/s1/debug?pid=<pid> or ?conversation=<id>
	mux.HandleFunc("/api/s1/debug", func(w http.ResponseWriter, r *http.Request) {
		pidStr := strings.TrimSpace(r.URL.Query().Get("pid"))
		convID := strings.TrimSpace(r.URL.Query().Get("conversation"))
		var filePath string
		var proc *types.ProcessInfo
		var pidPtr *int

		if pidStr != "" {
			pid, err := strconv.Atoi(pidStr)
			if err != nil || pid <= 0 {
				writeJSON(w, http.StatusBadRequest, types.S1ContextDebug{OK: false, Error: "invalid pid"})
				return
			}
			pidPtr = &pid
			filePath, proc = agents.FindTranscriptForPID(pid)
		} else if convID != "" {
			filePath = agents.ResolveTranscriptByConversation(convID)
		} else {
			writeJSON(w, http.StatusBadRequest, types.S1ContextDebug{OK: false, Error: "pid or conversation is required"})
			return
		}

		if filePath == "" {
			writeJSON(w, http.StatusNotFound, types.S1ContextDebug{
				OK:             false,
				PID:            pidPtr,
				ConversationID: convID,
				Model:          "clef-flash",
				QuestionKey:    "godspeed",
				QuestionPrompt: s1.GodspeedPrompt,
				S1Status:       "no_context",
				Error:          "transcript not found",
			})
			return
		}

		dbg := agents.BuildS1DebugForTranscript(filePath, proc, s1.EffectiveDefaultS1URL())
		if dbg.PID == nil && pidPtr != nil {
			dbg.PID = pidPtr
		}
		if dbg.ConversationID == "" && convID != "" {
			dbg.ConversationID = convID
		}
		writeJSON(w, http.StatusOK, dbg)
	})

	// Focus the terminal tab / editor hosting a live agent (right-click deeplink in HUD).
	mux.HandleFunc("/api/agent/focus", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			PID int    `json:"pid"`
			TTY string `json:"tty"`
			CWD string `json:"cwd"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if req.PID <= 0 && strings.TrimSpace(req.TTY) == "" && strings.TrimSpace(req.CWD) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "pid, tty, or cwd is required"})
			return
		}
		via, err := FocusAgent(req.PID, req.TTY, req.CWD)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "via": via})
	})

	// Launch /godspeed -> /fin for an active agy conversation.
	mux.HandleFunc("/api/agent/godspeed", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			PID            int    `json:"pid"`
			ConversationID string `json:"conversationId"`
			Repo           string `json:"repo"`
			CWD            string `json:"cwd"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		run, err := LaunchGodspeed(req.PID, req.ConversationID, req.Repo, req.CWD)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "run": run})
	})

	// Callback endpoint invoked by the /fin Stop hook when an agent finishes cleanly.
	mux.HandleFunc("/api/agent/fin", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			ConversationID string `json:"conversationId"`
			CWD            string `json:"cwd"`
			Reason         string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ConversationID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "conversationId is required"})
			return
		}
		run := MarkConversationFin(req.ConversationID, req.CWD, req.Reason)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "run": run})
	})

	// Launch a new interactive agy agent seeded with the finished /godspeed + /fin context.
	mux.HandleFunc("/api/agent/continue", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			ConversationID string `json:"conversationId"`
			Repo           string `json:"repo"`
			CWD            string `json:"cwd"`
			Summary        string `json:"summary"`
			ResultURL      string `json:"resultUrl"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := LaunchContinueAgent(req.ConversationID, req.Repo, req.CWD, req.Summary, req.ResultURL); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	// Open a PR / commit URL in the default browser (used by View Results in WKWebView).
	mux.HandleFunc("/api/open-url", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		u := strings.TrimSpace(req.URL)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "valid http(s) url required"})
			return
		}
		if err := exec.Command("open", u).Run(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	if uiDir := resolveUIDir(); uiDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(uiDir)))
	} else {
		fmt.Fprintln(os.Stderr, "illuminate warning: ui/ directory not found; serving API only (set ILLUMINATE_UI_DIR to override)")
	}

	return mux
}

func resolveUIDir() string {
	var candidates []string
	if envDir := strings.TrimSpace(os.Getenv("ILLUMINATE_UI_DIR")); envDir != "" {
		candidates = append(candidates, envDir)
	}
	candidates = append(candidates, "ui", "../ui")
	if exe, err := os.Executable(); err == nil {
		exePaths := []string{exe}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != exe {
			exePaths = append([]string{resolved}, exePaths...)
		}
		for _, p := range exePaths {
			exeDir := filepath.Dir(p)
			candidates = append(candidates,
				filepath.Join(exeDir, "..", "..", "ui"),
				filepath.Join(exeDir, "..", "ui"),
			)
		}
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}
