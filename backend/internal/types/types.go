package types

// ImpulseResult is the output of a single System One Godspeed readiness probe.
type ImpulseResult struct {
	PConfidence  float64 `json:"pConfidence"`
	PPercent     int     `json:"pPercent"`
	Instructions string  `json:"instructions,omitempty"`
	Model        string  `json:"model"`
	InputTokens  *int    `json:"inputTokens"`
	LatencyMs    *int64  `json:"latencyMs"`
	EvaluatedAt  string  `json:"evaluatedAt"`
}

// HistoryPoint tracks confidence as context grows for the Confidence-vs-Context monitor.
type HistoryPoint struct {
	Turn          int `json:"turn"`
	P             int `json:"p"`
	ContextTokens int `json:"contextTokens"`
}

// AgentMetrics holds token, cache, step, and signal telemetry rendered in an agent card.
type AgentMetrics struct {
	Steps            int  `json:"steps"`
	CacheHitPct      *int `json:"cacheHitPct"`
	ContextTokens    int  `json:"contextTokens"`
	HumanPhraseCount int  `json:"humanPhraseCount"`
	AgentSignalChars int  `json:"agentSignalChars"`
	FilesTouched     int  `json:"filesTouched"`
	ErrorCount       int  `json:"errorCount"`
}

// AgentCard is the canonical per-agent payload rendered by the HUD.
type AgentCard struct {
	OK               bool           `json:"ok"`
	ID               string         `json:"id"`
	PID              *int           `json:"pid"`
	IsLive           bool           `json:"isLive"`
	Kind             string         `json:"kind"`
	ModelProvider    string         `json:"modelProvider"`
	ConversationID   string         `json:"conversationId,omitempty"`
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
	PPercent         *int           `json:"pPercent"`
	CTAReady         bool           `json:"ctaReady"`
	Impulse          *ImpulseResult `json:"impulse"`
	S1Status         string         `json:"s1Status"`
	S1Error          *string        `json:"s1Error"`
	History          []HistoryPoint `json:"history"`
	LastActiveMs     int64          `json:"lastActiveMs"`
	ContextTokens    int            `json:"contextTokens"`
	Metrics          AgentMetrics   `json:"metrics"`
	UpdatedAt        string         `json:"updatedAt"`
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
	Status          string  `json:"status"`
	Running         bool    `json:"running"`
	Endpoint        string  `json:"endpoint"`
	Model           string  `json:"model"`
	ActiveModelID   *string `json:"activeModelId"`
	ActiveModelName *string `json:"activeModelName"`
	LastLatencyMs   *int64  `json:"lastLatencyMs"`
	QueueDepth      int     `json:"queueDepth"`
	LastError       *string `json:"lastError"`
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
	BatchSize        int     `json:"batchSize"`
	SleepIdleSeconds int     `json:"sleepIdleSeconds"`
	Builtin          bool    `json:"builtin"`
}

// ModelEntryView enriches ModelEntry with live swapMode and disk status.
type ModelEntryView struct {
	ModelEntry
	IsActive     bool   `json:"isActive"`
	SwapMode     string `json:"swapMode"` // "instant" | "reload" | "start"
	ExistsOnDisk bool   `json:"existsOnDisk"`
}

// RegistrySnapshot is the model registry state sent to the HUD model selector.
type RegistrySnapshot struct {
	ActiveID     string           `json:"activeId"`
	Models       []ModelEntryView `json:"models"`
	ModelsDir    string           `json:"modelsDir"`
	RegistryPath string           `json:"registryPath"`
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

// SwarmMessage is a single agent-to-agent message stored in ~/.illuminate/swarms/<swarm-id>/bus.jsonl.
type SwarmMessage struct {
	ID        string   `json:"id"`
	SwarmID   string   `json:"swarmId"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	Kind      string   `json:"kind"` // contract | handoff | blocker | done | note
	Body      string   `json:"body"`
	Artifacts []string `json:"artifacts,omitempty"`
	Timestamp string   `json:"ts"`
}

// ConversationGroup groups completed tasks by originating agent conversation for time-travel browsing.
type ConversationGroup struct {
	ConversationID string          `json:"conversationId"`
	AgentKind      string          `json:"agentKind"`
	Repo           string          `json:"repo"`
	LastCompleted  string          `json:"lastCompleted"`
	Tasks          []CompletedTask `json:"tasks"`
}

// HudStatePayload is the top-level state object pushed to the HUD on every poll.
type HudStatePayload struct {
	OK             bool                `json:"ok"`
	Agents         []AgentCard         `json:"agents"`
	CompletedTasks []CompletedTask     `json:"completedTasks"`
	Conversations  []ConversationGroup `json:"conversations"`
	SwarmMessages  []SwarmMessage      `json:"swarmMessages"`
	LiveCount      int                 `json:"liveCount"`
	S1Server       S1ServerBadgeStatus `json:"s1Server"`
	S1Models       RegistrySnapshot    `json:"s1Models"`
	UpdatedAt      string              `json:"updatedAt"`
}
