package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"yo-illuminate/backend/internal/agents"
	"yo-illuminate/backend/internal/comms"
	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/tasks"
	"yo-illuminate/backend/internal/types"
)

type Server struct{}

func NewServer() *Server {
	return &Server{}
}

func mergeS1Status(probeStatus types.S1ServerBadgeStatus, s1Proc *types.ProcessInfo, active *types.ModelEntry) types.S1ServerBadgeStatus {
	tr, lastErr := s1.GetLifecycleState()
	out := probeStatus

	if tr != "" {
		out.Status = tr
	} else if probeStatus.Status == "scoring" {
		out.Status = "scoring"
	} else if s1Proc != nil {
		out.Status = "online"
		out.Running = true
	} else if active != nil && active.Source == "external_http" && probeStatus.Status == "online" {
		out.Status = "online"
		out.Running = true
	} else if probeStatus.Status != "online" {
		out.Status = "offline"
		out.Running = false
	}

	if active != nil {
		id := active.ID
		name := active.Name
		out.ActiveModelID = &id
		out.ActiveModelName = &name
		out.Model = active.Name
	}
	if out.Model == "" {
		out.Model = "Clef-Flash"
	}
	if lastErr != nil && *lastErr != "" {
		out.LastError = lastErr
	}
	return out
}

func (s *Server) GetCurrentPayload() types.HudStatePayload {
	active := s1.GetActiveModel()
	activeEndpoint := s1.EffectiveDefaultS1URL()
	activeAPIModel := "clef-flash"
	modelKey := activeAPIModel
	if active != nil {
		if active.Endpoint != "" {
			activeEndpoint = active.Endpoint
		}
		if active.APIModel != "" {
			activeAPIModel = active.APIModel
		}
		if active.ID != "" {
			modelKey = active.ID
		}
	}

	completedTasks, _ := tasks.LoadCompleted(tasks.DefaultStorePath())
	if completedTasks == nil {
		completedTasks = []types.CompletedTask{}
	}
	conversations := tasks.GroupByConversation(completedTasks)
	swarmMessages := comms.ListRecentAcrossSwarms(comms.DefaultSwarmsDir(), 20)

	disc := agents.DiscoverAgents(agents.ScoreOptions{
		S1Endpoint: activeEndpoint,
		S1Model:    activeAPIModel,
		S1ModelID:  modelKey,
	})

	return types.HudStatePayload{
		OK:             true,
		Agents:         disc.Agents,
		CompletedTasks: completedTasks,
		Conversations:  conversations,
		SwarmMessages:  swarmMessages,
		LiveCount:      disc.LiveCount,
		S1Server:       mergeS1Status(disc.S1Server, disc.S1Proc, active),
		S1Models:       s1.GetRegistrySnapshot(disc.S1Proc, true),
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
		active := s1.GetActiveModel()
		endpoint := s1.EffectiveDefaultS1URL()
		model := "clef-flash"
		if active != nil {
			if active.Endpoint != "" {
				endpoint = active.Endpoint
			}
			if active.APIModel != "" {
				model = active.APIModel
			}
		}
		res, err := s1.ProbeSystemOne(stateText, s1.ProbeOptions{Endpoint: endpoint, Model: model})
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

	mux.HandleFunc("/api/s1/models", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s1.GetRegistrySnapshot(nil, false))
	})

	mux.HandleFunc("/api/s1/models/hot-swap", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ModelID string `json:"modelId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		res := s1.HotSwapModel(body.ModelID, s1.DefaultSleepIdleSec)
		writeJSON(w, http.StatusOK, res)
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

	mux.HandleFunc("/api/swarm/messages", func(w http.ResponseWriter, r *http.Request) {
		swarmID := strings.TrimSpace(r.URL.Query().Get("swarm"))
		toFilter := strings.TrimSpace(r.URL.Query().Get("to"))
		var msgs []types.SwarmMessage
		var err error
		if swarmID != "" {
			msgs, err = comms.Read(comms.DefaultSwarmsDir(), swarmID, toFilter, 50)
		} else {
			msgs = comms.ListRecentAcrossSwarms(comms.DefaultSwarmsDir(), 50)
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "messages": msgs})
	})

	if uiDir := resolveUIDir(); uiDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(uiDir)))
	}

	return mux
}

func resolveUIDir() string {
	candidates := []string{"ui", "../ui"}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "..", "..", "ui"),
			filepath.Join(exeDir, "..", "ui"),
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}
