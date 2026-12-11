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
	"yo-illuminate/backend/internal/workspace"
)

type Server struct {
	workspaces *workspace.Manager
}

func NewServer() *Server {
	return &Server{workspaces: workspace.DefaultManager()}
}

func (s *Server) wsMgr() *workspace.Manager {
	if s != nil && s.workspaces != nil {
		return s.workspaces
	}
	return workspace.DefaultManager()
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

	workspaces, _ := s.wsMgr().List()
	if workspaces == nil {
		workspaces = []types.Workspace{}
	}
	wsByID := make(map[string]types.Workspace, len(workspaces))
	wsByConv := make(map[string]types.Workspace, len(workspaces))
	for _, ws := range workspaces {
		wsByID[ws.ID] = ws
		if ws.ConversationID != "" {
			if _, exists := wsByConv[ws.ConversationID]; !exists {
				wsByConv[ws.ConversationID] = ws
			}
		}
	}

	// Hydrate completed tasks with the latest workspace status (e.g. isolated -> shipped/discarded).
	for i := range completedTasks {
		t := &completedTasks[i]
		if t.Workspace != nil {
			if latest, ok := wsByID[t.Workspace.ID]; ok {
				copyWS := latest
				t.Workspace = &copyWS
			}
		} else if cid := strings.TrimSpace(t.Agent.ConversationID); cid != "" {
			if latest, ok := wsByConv[cid]; ok {
				copyWS := latest
				t.Workspace = &copyWS
			}
		}
	}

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
		if ws, ok := wsByConv[ag.ConversationID]; ok {
			copyWS := ws
			ag.Workspace = &copyWS
		}
	}

	return types.HudStatePayload{
		OK:             true,
		Agents:         disc.Agents,
		CompletedTasks: completedTasks,
		Conversations:  conversations,
		GodspeedRuns:   godspeedRuns,
		Workspaces:     workspaces,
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

	// Force-refresh S1 P(godspeed) scores for all live agents currently in pray.
	mux.HandleFunc("/api/s1/refresh", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		s1.RefreshCache()
		payload := s.GetCurrentPayload()
		refreshedCount := 0
		for _, ag := range payload.Agents {
			if ag.InPray {
				refreshedCount++
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"refreshedCount": refreshedCount,
			"payload":        payload,
		})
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

	// System 2 isolated agent diagnosis: "Why is the pray bar not higher?"
	// GET  /api/s2/why?pid=<pid>|conversation=<id>[&auto=1]
	// POST /api/s2/why {"pid": 123, "conversation": "...", "force": true}
	mux.HandleFunc("/api/s2/why", func(w http.ResponseWriter, r *http.Request) {
		var pidStr, convID string
		var autoTrigger, forceTrigger bool

		switch r.Method {
		case http.MethodGet:
			pidStr = strings.TrimSpace(r.URL.Query().Get("pid"))
			convID = strings.TrimSpace(r.URL.Query().Get("conversation"))
			autoTrigger = r.URL.Query().Get("auto") == "1" || r.URL.Query().Get("auto") == "true"
			forceTrigger = r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"
		case http.MethodPost:
			var req struct {
				PID          int    `json:"pid"`
				Conversation string `json:"conversation"`
				Force        bool   `json:"force"`
				Auto         bool   `json:"auto"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, types.S2WhyResponse{OK: false, Question: s2WhyQuestion, Status: "error", Error: err.Error()})
				return
			}
			if req.PID > 0 {
				pidStr = strconv.Itoa(req.PID)
			}
			convID = strings.TrimSpace(req.Conversation)
			forceTrigger = req.Force || !req.Auto
			autoTrigger = req.Auto
		default:
			writeJSON(w, http.StatusMethodNotAllowed, types.S2WhyResponse{OK: false, Question: s2WhyQuestion, Status: "error", Error: "GET or POST required"})
			return
		}

		var filePath string
		var proc *types.ProcessInfo
		var pidPtr *int

		if pidStr != "" {
			pid, err := strconv.Atoi(pidStr)
			if err != nil || pid <= 0 {
				writeJSON(w, http.StatusBadRequest, types.S2WhyResponse{OK: false, Question: s2WhyQuestion, Status: "error", Error: "invalid pid"})
				return
			}
			pidPtr = &pid
			filePath, proc = agents.FindTranscriptForPID(pid)
		} else if convID != "" {
			filePath = agents.ResolveTranscriptByConversation(convID)
		} else {
			writeJSON(w, http.StatusBadRequest, types.S2WhyResponse{OK: false, Question: s2WhyQuestion, Status: "error", Error: "pid or conversation is required"})
			return
		}

		if filePath == "" {
			writeJSON(w, http.StatusNotFound, types.S2WhyResponse{
				OK:             false,
				PID:            pidPtr,
				ConversationID: convID,
				Question:       s2WhyQuestion,
				Status:         "no_context",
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

		res := GetOrTriggerS2Why(dbg, filePath, autoTrigger, forceTrigger)
		writeJSON(w, http.StatusOK, res)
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

	// Managed git worktree workspaces (higher-order zero-git isolation).
	mux.HandleFunc("/api/workspaces", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "GET required"})
			return
		}
		list, err := s.wsMgr().List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if list == nil {
			list = []types.Workspace{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspaces": list})
	})

	mux.HandleFunc("/api/workspace/ship", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id is required"})
			return
		}
		ws, err := s.wsMgr().Ship(req.ID, req.Message)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": err.Error(), "workspace": ws})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
	})

	mux.HandleFunc("/api/workspace/discard", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id is required"})
			return
		}
		ws, err := s.wsMgr().Discard(req.ID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "workspace": ws})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
	})

	mux.HandleFunc("/api/workspace/revert", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id is required"})
			return
		}
		ws, err := s.wsMgr().Revert(req.ID)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": err.Error(), "workspace": ws})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
	})

	mux.HandleFunc("/api/workspace/pr", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if strings.TrimSpace(req.ID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id is required"})
			return
		}
		ws, err := s.wsMgr().OpenPR(req.ID, req.Title, req.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "workspace": ws})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
	})

	mux.HandleFunc("/api/workspace/pr-status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "GET required"})
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "id query param required"})
			return
		}
		ws, err := s.wsMgr().PRStatus(id)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "workspace": ws})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace": ws})
	})

	// Zero-git regression bisect over shipped tasks.
	mux.HandleFunc("/api/bisect/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			RepoCWD string `json:"repoCwd"`
			Bad     string `json:"bad"`
			Good    string `json:"good"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sess, err := s.wsMgr().BisectStart(req.RepoCWD, req.Bad, req.Good)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bisect": sess})
	})

	mux.HandleFunc("/api/bisect/step", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			RepoCWD string `json:"repoCwd"`
			Verdict string `json:"verdict"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sess, err := s.wsMgr().BisectStep(req.RepoCWD, req.Verdict)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bisect": sess})
	})

	mux.HandleFunc("/api/bisect/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "GET required"})
			return
		}
		sess, err := s.wsMgr().BisectStatus(r.URL.Query().Get("repoCwd"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bisect": sess})
	})

	mux.HandleFunc("/api/bisect/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST required"})
			return
		}
		var req struct {
			RepoCWD string `json:"repoCwd"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sess, err := s.wsMgr().BisectReset(req.RepoCWD)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bisect": sess})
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
