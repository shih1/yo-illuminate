package types

// ProbeDef defines one noul impulse question in a probe bank.
type ProbeDef struct {
	Key          string `json:"key"`
	Short        string `json:"short"`
	Label        string `json:"label"`
	Polarity     int    `json:"polarity"` // +1 signal, -1 entropy
	Instructions string `json:"instructions"`
}

// ProbeGate defines a Stage-1 binary gate that must pass before Stage-2 probes run.
type ProbeGate struct {
	Probe     ProbeDef `json:"probe"`
	Threshold float64  `json:"threshold"`
}

// ProbeBank groups orthogonal noul probes (with optional Stage-1 gate).
type ProbeBank struct {
	ID     string     `json:"id"`
	Label  string     `json:"label"`
	Desc   string     `json:"desc"`
	Gate   *ProbeGate `json:"gate,omitempty"`
	Probes []ProbeDef `json:"probes"`
}

// ProbeBankSummary is the lightweight metadata exposed to the HUD.
type ProbeBankSummary struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
	Count int    `json:"count"`
}

// ChannelScore holds raw and polarity-aligned scores for one probe channel.
type ChannelScore struct {
	Key          string  `json:"key"`
	Short        string  `json:"short"`
	Label        string  `json:"label"`
	Polarity     int     `json:"polarity"`
	Instructions string  `json:"instructions"`
	Raw          float64 `json:"raw"`
	Aligned      float64 `json:"aligned"`
	Pct          int     `json:"pct"`
	AlignedPct   int     `json:"alignedPct"`
}

// ImpulseResult is the calibrated output of System One probing.
type ImpulseResult struct {
	PConfidence float64            `json:"pConfidence"`
	PPercent    int                `json:"pPercent"`
	SignalMean  float64            `json:"signalMean"`
	EntropyMean float64            `json:"entropyMean"`
	Channels    []ChannelScore     `json:"channels"`
	Probes      map[string]float64 `json:"probes"`
	ProbeBank   string             `json:"probeBank"`
	GatePassed  *bool              `json:"gatePassed,omitempty"`
	GateChannel *ChannelScore      `json:"gateChannel,omitempty"`
	Callout     string             `json:"callout"`
	Tone        string             `json:"tone"`
	Fault       *string            `json:"fault"`
	Model       string             `json:"model"`
	InputTokens *int               `json:"inputTokens"`
	LatencyMs   *int64             `json:"latencyMs"`
	EvaluatedAt string             `json:"evaluatedAt"`
}

// HistoryPoint tracks confidence as context grows for the Confidence-vs-Context monitor.
type HistoryPoint struct {
	Turn          int `json:"turn"`
	P             int `json:"p"`
	Signal        int `json:"signal"`
	Entropy       int `json:"entropy"`
	ContextTokens int `json:"contextTokens"`
	StateChars    int `json:"stateChars"`
}

// AgentMetrics holds token, cache, and step telemetry for an agent pane.
type AgentMetrics struct {
	Steps         int  `json:"steps"`
	ToolCalls     int  `json:"toolCalls"`
	Errors        int  `json:"errors"`
	RepeatedCmds  int  `json:"repeatedCmds"`
	CacheHitPct   *int `json:"cacheHitPct"`
	ContextTokens int  `json:"contextTokens"`
	TotalTokens   int  `json:"totalTokens"`
}

// AgentCard is the canonical per-agent payload rendered by the HUD.
type AgentCard struct {
	OK               bool           `json:"ok"`
	ID               string         `json:"id"`
	PID              *int           `json:"pid"`
	IsLive           bool           `json:"isLive"`
	Category         string         `json:"category,omitempty"`
	Kind             string         `json:"kind"`
	FilePath         *string        `json:"filePath"`
	FileName         string         `json:"fileName"`
	Repo             string         `json:"repo"`
	Header           string         `json:"header"`
	SidebarLabel     string         `json:"sidebarLabel"`
	Summary          string         `json:"summary"`
	PWD              string         `json:"pwd"`
	CWDFull          *string        `json:"cwdFull"`
	CurrentCmd       string         `json:"currentCmd"`
	ImpliedObjective string         `json:"impliedObjective"`
	Role             string         `json:"role"`
	POneShot         *float64       `json:"pOneShot"`
	PPercent         *int           `json:"pPercent"`
	Impulse          *ImpulseResult `json:"impulse"`
	S1Status         string         `json:"s1Status"`
	S1Error          *string        `json:"s1Error"`
	History          []HistoryPoint `json:"history"`
	StateText        string         `json:"stateText,omitempty"`
	S1BState         string         `json:"s1bState"`
	Callout          string         `json:"callout"`
	Tone             string         `json:"tone"`
	LastActiveMs     int64          `json:"lastActiveMs"`
	ContextTokens    int            `json:"contextTokens"`
	Metrics          AgentMetrics   `json:"metrics"`
	UpdatedAt        string         `json:"updatedAt"`
}

// RecentProbeLog records one recent S1 probe invocation.
type RecentProbeLog struct {
	TS          string  `json:"ts"`
	AgentID     string  `json:"agentId"`
	OK          bool    `json:"ok"`
	PPercent    *int    `json:"pPercent"`
	Callout     string  `json:"callout"`
	Tone        string  `json:"tone"`
	InputTokens *int    `json:"inputTokens"`
	LatencyMs   *int64  `json:"latencyMs"`
	Error       *string `json:"error"`
}

// ProbeTelemetrySnapshot summarizes probe queue & latency stats.
type ProbeTelemetrySnapshot struct {
	TotalRequests    int              `json:"totalRequests"`
	SuccessCount     int              `json:"successCount"`
	ErrorCount       int              `json:"errorCount"`
	TotalInputTokens int              `json:"totalInputTokens"`
	LastLatencyMs    *int64           `json:"lastLatencyMs"`
	AvgLatencyMs     *int64           `json:"avgLatencyMs"`
	P95LatencyMs     *int64           `json:"p95LatencyMs"`
	QueueDepth       int              `json:"queueDepth"`
	ActiveAgentID    *string          `json:"activeAgentId"`
	RecentProbes     []RecentProbeLog `json:"recentProbes"`
}

// HealthStatus reports `/health` status of the S1 server.
type HealthStatus struct {
	Reachable  bool    `json:"reachable"`
	HTTPStatus int     `json:"httpStatus"`
	State      string  `json:"state"`
	StatusText string  `json:"statusText"`
	Error      *string `json:"error"`
}

// S1ServerBadgeStatus is the compact S1 status summary included in every HUD state poll.
type S1ServerBadgeStatus struct {
	Status           string  `json:"status"`
	Running          bool    `json:"running"`
	Endpoint         string  `json:"endpoint"`
	Model            string  `json:"model"`
	ActiveModelID    *string `json:"activeModelId"`
	ActiveModelName  *string `json:"activeModelName"`
	ActiveProbeBank  string  `json:"activeProbeBank"`
	LastLatencyMs    *int64  `json:"lastLatencyMs"`
	AvgLatencyMs     *int64  `json:"avgLatencyMs,omitempty"`
	P95LatencyMs     *int64  `json:"p95LatencyMs,omitempty"`
	TotalRequests    int     `json:"totalRequests,omitempty"`
	SuccessCount     int     `json:"successCount,omitempty"`
	ErrorCount       int     `json:"errorCount,omitempty"`
	TotalInputTokens int     `json:"totalInputTokens,omitempty"`
	QueueDepth       int     `json:"queueDepth"`
	LastError        *string `json:"lastError"`
}

// ModelEntry represents one registered System One model profile in ~/.illuminate/s1-models.json.
type ModelEntry struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Source           string  `json:"source"` // "local_gguf" | "hf_repo" | "external_http"
	ModelPath        *string `json:"modelPath"`
	HFRepo           *string `json:"hfRepo"`
	LoraPath         *string `json:"loraPath"`
	Endpoint         string  `json:"endpoint"`
	APIModel         string  `json:"apiModel"`
	ProbeBank        string  `json:"probeBank"`
	BatchSize        int     `json:"batchSize"`
	SleepIdleSeconds int     `json:"sleepIdleSeconds"`
	Builtin          bool    `json:"builtin"`
}

// ModelEntryView enriches ModelEntry with live swapMode and disk status.
type ModelEntryView struct {
	ModelEntry
	IsActive       bool   `json:"isActive"`
	SwapMode       string `json:"swapMode"` // "instant" | "reload" | "start"
	ProbeBankLabel string `json:"probeBankLabel"`
	ExistsOnDisk   bool   `json:"existsOnDisk"`
}

// RegistrySnapshot is the full model registry state sent to the HUD model selector.
type RegistrySnapshot struct {
	ActiveID     string             `json:"activeId"`
	Models       []ModelEntryView   `json:"models"`
	ProbeBanks   []ProbeBankSummary `json:"probeBanks"`
	ModelsDir    string             `json:"modelsDir"`
	RegistryPath string             `json:"registryPath"`
}

// ProcessInfo represents a classified live OS process from `ps aux` + `lsof`.
type ProcessInfo struct {
	Category    string  `json:"category"`
	Kind        string  `json:"kind"`
	Bin         string  `json:"bin"`
	User        string  `json:"user"`
	PID         int     `json:"pid"`
	CPUPct      float64 `json:"cpuPct"`
	MemPct      float64 `json:"memPct"`
	VSZKb       int     `json:"vszKb"`
	RSSKb       int     `json:"rssKb"`
	RSSMb       int     `json:"rssMb"`
	TTY         string  `json:"tty"`
	Stat        string  `json:"stat"`
	Started     string  `json:"started"`
	Elapsed     string  `json:"elapsed"`
	Command     string  `json:"command"`
	IsS1Server  bool    `json:"isS1Server,omitempty"`
	ModelPath   *string `json:"modelPath,omitempty"`
	Port        *int    `json:"port,omitempty"`
	CWD         *string `json:"cwd,omitempty"`
	RepoFromCWD *string `json:"repoFromCwd,omitempty"`
}

// CompletedTaskAgent links a completed task to the originating agent session.
type CompletedTaskAgent struct {
	Kind           string `json:"kind"`
	ConversationID string `json:"conversationId,omitempty"`
	TranscriptPath string `json:"transcriptPath,omitempty"`
}

// CompletedTaskPlan links a completed task to its implementation plan markdown.
type CompletedTaskPlan struct {
	Path    string `json:"path,omitempty"`
	Title   string `json:"title,omitempty"`
	Excerpt string `json:"excerpt,omitempty"`
}

// CompletedTaskGit captures the git commit and diff stats for a completed task.
type CompletedTaskGit struct {
	Branch       string `json:"branch,omitempty"`
	Commit       string `json:"commit,omitempty"`
	ShortSha     string `json:"shortSha,omitempty"`
	FilesChanged int    `json:"filesChanged,omitempty"`
	Insertions   int    `json:"insertions,omitempty"`
	Deletions    int    `json:"deletions,omitempty"`
}

// CompletedTask is an append-only record stored in ~/.illuminate/completed-tasks.jsonl.
type CompletedTask struct {
	ID           string             `json:"id"`
	CompletedAt  string             `json:"completedAt"`
	Status       string             `json:"status"`
	Repo         string             `json:"repo"`
	CWD          string             `json:"cwd"`
	Title        string             `json:"title"`
	Summary      string             `json:"summary"`
	Verification []string           `json:"verification"`
	Agent        CompletedTaskAgent `json:"agent"`
	Plan         CompletedTaskPlan  `json:"plan"`
	Git          CompletedTaskGit   `json:"git"`
}

// CompletedTaskPlanResponse is returned by GET /api/tasks/plan?id=<taskId>.
type CompletedTaskPlanResponse struct {
	OK      bool   `json:"ok"`
	TaskID  string `json:"taskId"`
	Path    string `json:"path,omitempty"`
	Title   string `json:"title,omitempty"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
}

// HudStatePayload is the top-level state object pushed to the HUD on every poll.
type HudStatePayload struct {
	OK             bool                `json:"ok"`
	Agents         []AgentCard         `json:"agents"`
	CompletedTasks []CompletedTask     `json:"completedTasks"`
	LiveCount      int                 `json:"liveCount"`
	S1Server       S1ServerBadgeStatus `json:"s1Server"`
	S1Models       RegistrySnapshot    `json:"s1Models"`
	UpdatedAt      string              `json:"updatedAt"`
}
