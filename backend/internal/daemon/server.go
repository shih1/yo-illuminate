package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"yo-illuminate/backend/internal/agents"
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

	out.ActiveProbeBank = s1.DefaultProbeBank
	if active != nil {
		id := active.ID
		name := active.Name
		out.ActiveModelID = &id
		out.ActiveModelName = &name
		out.ActiveProbeBank = active.ProbeBank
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
	activeProbeBank := s1.DefaultProbeBank
	modelKey := activeAPIModel
	if active != nil {
		if active.Endpoint != "" {
			activeEndpoint = active.Endpoint
		}
		if active.APIModel != "" {
			activeAPIModel = active.APIModel
		}
		if active.ProbeBank != "" {
			activeProbeBank = active.ProbeBank
		}
		if active.ID != "" {
			modelKey = active.ID
		}
	}

	completedTasks, _ := tasks.LoadCompleted(tasks.DefaultStorePath())
	if completedTasks == nil {
		completedTasks = []types.CompletedTask{}
	}

	disc := agents.DiscoverAgents(agents.ScoreOptions{
		LoopThreshold: 3,
		S1Endpoint:    activeEndpoint,
		S1Model:       activeAPIModel,
		S1ModelID:     modelKey,
		S1ProbeBank:   activeProbeBank,
	})

	return types.HudStatePayload{
		OK:             true,
		Agents:         disc.Agents,
		CompletedTasks: completedTasks,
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

	mux.HandleFunc("/api/tasks/completed", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var input tasks.RecordInput
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			rec, err := tasks.RecordCompleted(tasks.DefaultStorePath(), tasks.DefaultBrainDir(), input)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": rec})
			return
		}
		list, err := tasks.LoadCompleted(tasks.DefaultStorePath())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tasks": list})
	})

	mux.HandleFunc("/api/tasks/plan", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		res := tasks.ReadTaskPlan(tasks.DefaultStorePath(), id)
		writeJSON(w, http.StatusOK, res)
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
