package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"

	"yo-illuminate/backend/internal/agents"
	"yo-illuminate/backend/internal/s1"
	"yo-illuminate/backend/internal/tasks"
	"yo-illuminate/backend/internal/types"
)

func DefaultSettings() types.Settings {
	return types.Settings{
		AlwaysOnTop:    false,
		AllWorkspaces:  false,
		PollIntervalMs: 1000,
		LoopThreshold:  3,
		S1Endpoint:     s1.EffectiveDefaultS1URL(),
		S1SleepIdleSec: s1.DefaultSleepIdleSec,
		S1ModelPath:    "",
		LLMEndpoint:    s1.DefaultLLMURL,
		LLMModel:       s1.DefaultLLMModel,
	}
}

func LoadSettings() types.Settings {
	def := DefaultSettings()
	raw, err := os.ReadFile(s1.AppPaths.SettingsPath)
	if err != nil {
		return def
	}
	_ = json.Unmarshal(raw, &def)
	if def.PollIntervalMs <= 0 {
		def.PollIntervalMs = 1000
	}
	if def.LoopThreshold <= 0 {
		def.LoopThreshold = 3
	}
	if def.S1Endpoint == "" {
		def.S1Endpoint = s1.EffectiveDefaultS1URL()
	}
	if def.LLMEndpoint == "" {
		def.LLMEndpoint = s1.DefaultLLMURL
	}
	if def.LLMModel == "" {
		def.LLMModel = s1.DefaultLLMModel
	}
	return def
}

func SaveSettings(next types.Settings) {
	_ = os.MkdirAll(s1.AppPaths.IlluminateDir, 0o755)
	b, err := json.MarshalIndent(next, "", "  ")
	if err == nil {
		_ = os.WriteFile(s1.AppPaths.SettingsPath, append(b, '\n'), 0o644)
	}
}

type Server struct {
	mu          sync.Mutex
	settings    types.Settings
	mode        string // "AUTO" | "DEMO"
	demoIndex   int
	lastDemoAdv time.Time
	pinnedFiles []string
}

func NewServer() *Server {
	return &Server{
		settings:    LoadSettings(),
		mode:        "AUTO",
		lastDemoAdv: time.Now(),
	}
}

func (s *Server) s1ManagerOptions() s1.ServerOptions {
	s.mu.Lock()
	sleep := s.settings.S1SleepIdleSec
	ep := s.settings.S1Endpoint
	mp := s.settings.S1ModelPath
	s.mu.Unlock()

	if active := s1.GetActiveModel(); active != nil {
		return s1.GetModelManagerOptions(*active, sleep)
	}
	return s1.ServerOptions{
		Endpoint:         ep,
		SleepIdleSeconds: &sleep,
		ModelPath:        mp,
	}
}

func mergeS1Status(probeStatus types.S1ServerBadgeStatus, procTel types.S1Telemetry, active *types.ModelEntry) types.S1ServerBadgeStatus {
	status := procTel.Status
	if procTel.Transition != nil && *procTel.Transition != "" {
		status = *procTel.Transition
	} else if probeStatus.Status == "scoring" {
		status = "scoring"
	} else if !procTel.IsLocal && probeStatus.Status == "online" {
		status = "online"
	} else if active != nil && active.Source == "external_http" && probeStatus.Status == "online" {
		status = "online"
	}

	out := probeStatus
	out.Status = status
	out.Running = procTel.Running || (!procTel.IsLocal && probeStatus.Status == "online")
	out.PID = procTel.PID
	out.CPUPct = procTel.CPUPct
	out.MemPct = procTel.MemPct
	out.RSSMb = procTel.RSSMb
	out.Elapsed = procTel.Elapsed
	out.LaunchAtBoot = procTel.LaunchAtBoot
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
		if probeStatus.Model != "" {
			out.Model = probeStatus.Model
		} else if procTel.Config.ModelName != nil {
			out.Model = *procTel.Config.ModelName
		} else {
			out.Model = "Clef-Flash"
		}
	}
	if procTel.LastError != nil && *procTel.LastError != "" {
		out.LastError = procTel.LastError
	}
	return out
}

func (s *Server) GetFullS1Telemetry() types.S1Telemetry {
	active := s1.GetActiveModel()
	opts := s.s1ManagerOptions()
	opts.CheckHealth = true
	opts.IncludeMetrics = true
	opts.IncludeLogs = true
	procTel := s1.GetTelemetry(opts)
	probeSnap := s1.GetTelemetrySnapshot()
	if procTel.Transition != nil && *procTel.Transition != "" {
		procTel.Status = *procTel.Transition
	} else if probeSnap.ActiveAgentID != nil {
		procTel.Status = "scoring"
	}
	procTel.ActiveModel = active
	procTel.Probes = &probeSnap
	return procTel
}

func (s *Server) GetCurrentPayload() types.HudStatePayload {
	s.mu.Lock()
	mode := s.mode
	if mode == "DEMO" && time.Since(s.lastDemoAdv) >= 2800*time.Millisecond {
		s.demoIndex = (s.demoIndex + 1) % len(agents.DemoAgentsTimeline)
		s.lastDemoAdv = time.Now()
	}
	dIdx := s.demoIndex
	cfg := s.settings
	pinned := append([]string(nil), s.pinnedFiles...)
	s.mu.Unlock()

	active := s1.GetActiveModel()
	activeEndpoint := cfg.S1Endpoint
	activeAPIModel := "clef-flash"
	activeProbeBank := s1.DefaultProbeBank
	var activeIDPtr, activeNamePtr *string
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
		id := active.ID
		name := active.Name
		activeIDPtr = &id
		activeNamePtr = &name
	}
	if activeEndpoint == "" {
		activeEndpoint = s1.EffectiveDefaultS1URL()
	}

	completedTasks, _ := tasks.LoadCompleted(tasks.DefaultStorePath())
	if completedTasks == nil {
		completedTasks = []types.CompletedTask{}
	}

	if mode == "DEMO" {
		demoAgents := agents.DemoAgentsTimeline[dIdx%len(agents.DemoAgentsTimeline)]
		demoLat := int64(3620)
		modelName := "Clef-Flash (demo)"
		if active != nil {
			modelName = active.Name
		}
		return types.HudStatePayload{
			OK:             true,
			Mode:           "DEMO",
			Agents:         demoAgents,
			CompletedTasks: completedTasks,
			LiveCount:      len(demoAgents),
			S1Server: types.S1ServerBadgeStatus{
				Status:          "online",
				Running:         true,
				Endpoint:        activeEndpoint,
				Model:           modelName,
				ActiveModelID:   activeIDPtr,
				ActiveModelName: activeNamePtr,
				ActiveProbeBank: activeProbeBank,
				LastLatencyMs:   &demoLat,
				QueueDepth:      0,
				LaunchAtBoot:    s1.GetLaunchAtBootState(),
			},
			S1Models:  s1.GetRegistrySnapshot(nil, false),
			Settings:  cfg,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		}
	}

	modelKey := activeAPIModel
	if active != nil && active.ID != "" {
		modelKey = active.ID
	}
	disc := agents.DiscoverAgents(agents.ScoreOptions{
		LoopThreshold: cfg.LoopThreshold,
		S1Endpoint:    activeEndpoint,
		S1Model:       activeAPIModel,
		S1ModelID:     modelKey,
		S1ProbeBank:   activeProbeBank,
		PinnedFiles:   pinned,
	})
	mgrOpts := s.s1ManagerOptions()
	mgrOpts.S1Proc = disc.S1Proc
	mgrOpts.HasS1Proc = true
	procTel := s1.GetTelemetry(mgrOpts)

	return types.HudStatePayload{
		OK:             true,
		Mode:           "AUTO",
		Agents:         disc.Agents,
		CompletedTasks: completedTasks,
		LiveCount:      disc.LiveCount,
		S1Server:       mergeS1Status(disc.S1Server, procTel, active),
		S1Models:       s1.GetRegistrySnapshot(disc.S1Proc, true),
		Settings:       cfg,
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

	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			s.mu.Lock()
			cfg := s.settings
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, cfg)
			return
		}
		var patch map[string]any
		_ = json.NewDecoder(r.Body).Decode(&patch)
		s.mu.Lock()
		prevEp := s.settings.S1Endpoint
		prevLLMEp := s.settings.LLMEndpoint
		prevLLMModel := s.settings.LLMModel
		if v, ok := patch["alwaysOnTop"].(bool); ok {
			s.settings.AlwaysOnTop = v
		}
		if v, ok := patch["allWorkspaces"].(bool); ok {
			s.settings.AllWorkspaces = v
		}
		if v, ok := patch["pollIntervalMs"].(float64); ok && v > 0 {
			s.settings.PollIntervalMs = int(v)
		}
		if v, ok := patch["loopThreshold"].(float64); ok && v > 0 {
			s.settings.LoopThreshold = int(v)
		}
		if v, ok := patch["s1Endpoint"].(string); ok && v != "" {
			s.settings.S1Endpoint = v
		}
		if v, ok := patch["s1SleepIdleSec"].(float64); ok && v >= 0 {
			s.settings.S1SleepIdleSec = int(v)
		}
		if v, ok := patch["s1ModelPath"].(string); ok {
			s.settings.S1ModelPath = v
		}
		if v, ok := patch["llmEndpoint"].(string); ok && v != "" {
			s.settings.LLMEndpoint = v
		}
		if v, ok := patch["llmModel"].(string); ok && v != "" {
			s.settings.LLMModel = v
		}
		next := s.settings
		s.mu.Unlock()

		if next.S1Endpoint != prevEp {
			s1.ResetCache()
		}
		if next.LLMEndpoint != prevLLMEp || next.LLMModel != prevLLMModel {
			s1.ClearExplanationCache()
		}
		SaveSettings(next)
		writeJSON(w, http.StatusOK, next)
	})

	mux.HandleFunc("/api/mode/toggle", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		if s.mode == "AUTO" {
			s.mode = "DEMO"
			s.demoIndex = 0
			s.lastDemoAdv = time.Now()
		} else {
			s.mode = "AUTO"
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, s.GetCurrentPayload())
	})

	mux.HandleFunc("/api/pin-transcript", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FilePath string `json:"filePath"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.FilePath != "" {
			s.mu.Lock()
			exists := false
			for _, p := range s.pinnedFiles {
				if p == body.FilePath {
					exists = true
					break
				}
			}
			if !exists {
				s.pinnedFiles = append(s.pinnedFiles, body.FilePath)
			}
			s.mode = "AUTO"
			s.mu.Unlock()
		}
		writeJSON(w, http.StatusOK, s.GetCurrentPayload())
	})

	mux.HandleFunc("/api/s1/telemetry", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.GetFullS1Telemetry())
	})

	mux.HandleFunc("/api/s1/start", func(w http.ResponseWriter, _ *http.Request) {
		res := s1.StartServer(s.s1ManagerOptions())
		tel := s.GetFullS1Telemetry()
		res.Telemetry = &tel
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/s1/stop", func(w http.ResponseWriter, _ *http.Request) {
		res := s1.StopServer(s.s1ManagerOptions())
		tel := s.GetFullS1Telemetry()
		res.Telemetry = &tel
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/s1/restart", func(w http.ResponseWriter, _ *http.Request) {
		res := s1.RestartServer(s.s1ManagerOptions())
		tel := s.GetFullS1Telemetry()
		res.Telemetry = &tel
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/s1/boot", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		res := s1.SetLaunchAtBoot(body.Enabled, s.s1ManagerOptions())
		tel := s.GetFullS1Telemetry()
		res.Telemetry = &tel
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/s1/ping", func(w http.ResponseWriter, _ *http.Request) {
		active := s1.GetActiveModel()
		s.mu.Lock()
		ep := s.settings.S1Endpoint
		s.mu.Unlock()
		model := "clef-flash"
		bank := s1.DefaultProbeBank
		if active != nil {
			if active.Endpoint != "" {
				ep = active.Endpoint
			}
			if active.APIModel != "" {
				model = active.APIModel
			}
			if active.ProbeBank != "" {
				bank = active.ProbeBank
			}
		}
		res, err := s1.PingSystemOne(s1.ProbeOptions{
			Endpoint:  ep,
			Model:     model,
			ProbeBank: bank,
		})
		tel := s.GetFullS1Telemetry()
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "telemetry": tel})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res, "telemetry": tel})
	})

	mux.HandleFunc("/api/s1/models", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s1.GetRegistrySnapshot(nil, false))
	})

	mux.HandleFunc("/api/s1/models/hot-swap", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ModelID string `json:"modelId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		sleep := s.settings.S1SleepIdleSec
		s.mu.Unlock()
		res := s1.HotSwapModel(body.ModelID, sleep)
		if res.OK && res.Model != nil && res.Model.Endpoint != "" {
			s.mu.Lock()
			s.settings.S1Endpoint = res.Model.Endpoint
			next := s.settings
			s.mu.Unlock()
			SaveSettings(next)
		}
		tel := s.GetFullS1Telemetry()
		res.Telemetry = &tel
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/s1/models/add", func(w http.ResponseWriter, r *http.Request) {
		var input types.ModelEntry
		_ = json.NewDecoder(r.Body).Decode(&input)
		writeJSON(w, http.StatusOK, s1.AddModel(input))
	})

	mux.HandleFunc("/api/s1/models/remove", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ModelID string `json:"modelId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		writeJSON(w, http.StatusOK, s1.RemoveModel(body.ModelID))
	})

	mux.HandleFunc("/api/s1/explain-why", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AgentID string `json:"agentId"`
			Force   bool   `json:"force"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		payload := s.GetCurrentPayload()
		var target *types.AgentCard
		for i := range payload.Agents {
			if payload.Agents[i].ID == body.AgentID {
				a := payload.Agents[i]
				target = &a
				break
			}
		}
		if target == nil && len(payload.Agents) > 0 {
			a := payload.Agents[0]
			target = &a
		}
		if target == nil {
			writeJSON(w, http.StatusOK, types.WhyExplanationResult{
				OK:       false,
				Question: s1.WhyQuestion,
				Error:    "No live agent context selected.",
			})
			return
		}
		writeJSON(w, http.StatusOK, s1.ExplainWhyIncomplete(*target, s1.ExplainOptions{
			Endpoint: payload.Settings.LLMEndpoint,
			Model:    payload.Settings.LLMModel,
			Force:    body.Force,
		}))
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

	return mux
}
