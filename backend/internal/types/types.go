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
	TTY              string         `json:"tty,omitempty"`
	Elapsed          string         `json:"elapsed,omitempty"`
	CurrentCmd       string         `json:"currentCmd"`
	ImpliedObjective string         `json:"impliedObjective"`
	PPercent         *int           `json:"pPercent"`
	InPray           bool           `json:"inPray"`
	CTAReady         bool           `json:"ctaReady"`
	IsCompleted      bool           `json:"isCompleted"`
	CompletedAt      string         `json:"completedAt,omitempty"`
	CompletedTaskID  string         `json:"completedTaskId,omitempty"`
	ResultURL        string         `json:"resultUrl,omitempty"`
	Workspace        *Workspace     `json:"workspace,omitempty"`
	LastUserPromptMs int64          `json:"lastUserPromptMs,omitempty"`
	Impulse          *ImpulseResult `json:"impulse"`
	S1Status         string         `json:"s1Status"`
	S1Error          *string        `json:"s1Error"`
	History          []HistoryPoint `json:"history"`
	LastActiveMs     int64          `json:"lastActiveMs"`
	ContextTokens    int            `json:"contextTokens"`
	Metrics          AgentMetrics   `json:"metrics"`
	UpdatedAt        string         `json:"updatedAt"`
}

// S1ServerBadgeStatus is the compact Clef-Flash status summary included in every HUD state poll.
type S1ServerBadgeStatus struct {
	Status        string  `json:"status"`
	Running       bool    `json:"running"`
	Endpoint      string  `json:"endpoint"`
	Model         string  `json:"model"`
	LastLatencyMs *int64  `json:"lastLatencyMs"`
	QueueDepth    int     `json:"queueDepth"`
	LastError     *string `json:"lastError"`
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
	Port        *int    `json:"port,omitempty"`
	CWD                  *string `json:"cwd,omitempty"`
	RepoFromCWD          *string `json:"repoFromCwd,omitempty"`
	ActiveConversationID string  `json:"activeConversationId,omitempty"`
	LsofInspected        bool    `json:"-"`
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
	Workspace    *Workspace         `json:"workspace,omitempty"`
}

// Workspace represents a managed per-task git worktree abstracting away raw git operations.
type Workspace struct {
	ID             string `json:"id"`
	Repo           string `json:"repo"`
	RepoRoot       string `json:"repoRoot"`
	WorktreePath   string `json:"worktreePath"`
	Branch         string `json:"branch"`
	BaseBranch     string `json:"baseBranch"`
	ConversationID string `json:"conversationId,omitempty"`
	Slug           string `json:"slug,omitempty"`
	Status         string `json:"status"` // "isolated" | "shipped" | "discarded" | "conflict"
	FilesChanged   int    `json:"filesChanged,omitempty"`
	Insertions     int    `json:"insertions,omitempty"`
	Deletions      int    `json:"deletions,omitempty"`
	HasChanges     bool   `json:"hasChanges,omitempty"`
	ShippedCommit  string `json:"shippedCommit,omitempty"`
	LastError      string `json:"lastError,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// DiffLine is a single line inside a unified diff hunk.
type DiffLine struct {
	Type   string `json:"type"` // "ctx" | "add" | "del"
	OldNum int    `json:"oldNum,omitempty"`
	NewNum int    `json:"newNum,omitempty"`
	Text   string `json:"text"`
}

// DiffHunk is a contiguous changed region within a DiffFile.
type DiffHunk struct {
	Header   string     `json:"header"`
	OldStart int        `json:"oldStart"`
	OldLines int        `json:"oldLines"`
	NewStart int        `json:"newStart"`
	NewLines int        `json:"newLines"`
	Lines    []DiffLine `json:"lines"`
}

// DiffFile is a structured file entry returned by GET /api/diff.
type DiffFile struct {
	Path       string     `json:"path"`
	OldPath    string     `json:"oldPath,omitempty"`
	Status     string     `json:"status"` // "A" | "M" | "D" | "R"
	Binary     bool       `json:"binary,omitempty"`
	Truncated  bool       `json:"truncated,omitempty"`
	Untracked  bool       `json:"untracked,omitempty"`
	Insertions int        `json:"insertions"`
	Deletions  int        `json:"deletions"`
	Hunks      []DiffHunk `json:"hunks"`
}

// DiffResponse is returned by GET /api/diff for the expandable GitHub-style Diff tab.
type DiffResponse struct {
	OK              bool       `json:"ok"`
	Source          string     `json:"source"` // "workspace" | "commit" | "working_tree" | "none"
	Repo            string     `json:"repo,omitempty"`
	BaseRef         string     `json:"baseRef,omitempty"`
	HeadRef         string     `json:"headRef,omitempty"`
	WorkspaceID     string     `json:"workspaceId,omitempty"`
	WorkspaceStatus string     `json:"workspaceStatus,omitempty"`
	TotalFiles      int        `json:"totalFiles"`
	TotalAdd        int        `json:"totalAdd"`
	TotalDel        int        `json:"totalDel"`
	Truncated       bool       `json:"truncated,omitempty"`
	Files           []DiffFile `json:"files"`
	Error           string     `json:"error,omitempty"`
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

// TraceToolSpan is a single tool call + output preview inside a turn (local Braintrust-style trace).
type TraceToolSpan struct {
	Name          string `json:"name"`
	Summary       string `json:"summary"`
	ArgsPreview   string `json:"argsPreview,omitempty"`
	OutputPreview string `json:"outputPreview,omitempty"`
	Status        string `json:"status"`
	StartedAt     string `json:"startedAt,omitempty"`
	CompletedAt   string `json:"completedAt,omitempty"`
}

// TraceTurn groups one user prompt, model response(s), tool spans, and token usage.
type TraceTurn struct {
	TurnIndex       int             `json:"turnIndex"`
	Timestamp       string          `json:"timestamp,omitempty"`
	UserPrompt      string          `json:"userPrompt"`
	Model           string          `json:"model,omitempty"`
	InputTokens     int             `json:"inputTokens"`
	CacheReadTokens int             `json:"cacheReadTokens"`
	OutputTokens    int             `json:"outputTokens"`
	ToolSpans       []TraceToolSpan `json:"toolSpans"`
	AssistantOutput string          `json:"assistantOutput"`
	ErrorCount      int             `json:"errorCount"`
}

// TraceResponse is returned by GET /api/trace?pid=<pid>|conversation=<id>.
type TraceResponse struct {
	OK             bool        `json:"ok"`
	PID            *int        `json:"pid,omitempty"`
	ConversationID string      `json:"conversationId,omitempty"`
	TranscriptPath string      `json:"transcriptPath,omitempty"`
	Repo           string      `json:"repo,omitempty"`
	Turns          []TraceTurn `json:"turns"`
	Error          string      `json:"error,omitempty"`
}

// PIDScoreResult is returned by `illuminate <pid>` synchronous local Clef-Flash evaluation.
type PIDScoreResult struct {
	OK               bool    `json:"ok"`
	PID              int     `json:"pid"`
	Repo             string  `json:"repo"`
	ConversationID   string  `json:"conversationId,omitempty"`
	PPercent         int     `json:"pPercent"`
	PConfidence      float64 `json:"pConfidence"`
	CTAReady         bool    `json:"ctaReady"`
	Model            string  `json:"model"`
	InputTokens      *int    `json:"inputTokens,omitempty"`
	LatencyMs        *int64  `json:"latencyMs,omitempty"`
	StateChars       int     `json:"stateChars"`
	HumanPhraseCount int     `json:"humanPhraseCount"`
	Error            string  `json:"error,omitempty"`
}

// ConversationGroup groups completed tasks by originating agent conversation for time-travel browsing.
type ConversationGroup struct {
	ConversationID string          `json:"conversationId"`
	AgentKind      string          `json:"agentKind"`
	Repo           string          `json:"repo"`
	LastCompleted  string          `json:"lastCompleted"`
	Tasks          []CompletedTask `json:"tasks"`
}

// GodspeedRun tracks a launched `/godspeed` -> `/fin` run so the HUD can show View Results & Continue.
type GodspeedRun struct {
	ID             string `json:"id"`
	PID            int    `json:"pid,omitempty"`
	ConversationID string `json:"conversationId"`
	Repo           string `json:"repo"`
	CWD            string `json:"cwd,omitempty"`
	Status         string `json:"status"` // "running" | "fin" | "error"
	StartedAt      string `json:"startedAt"`
	FinishedAt     string `json:"finishedAt,omitempty"`
	ResultURL      string `json:"resultUrl,omitempty"`
	CommitSHA      string `json:"commitSha,omitempty"`
	Summary        string `json:"summary,omitempty"`
	Error          string `json:"error,omitempty"`
}

// S1FilterEvent records a single filter or overflow action applied while building S1 state.
type S1FilterEvent struct {
	Rule       string `json:"rule"` // "H1" | "H2" | "H3" | "A1" | "A2" | "A3" | "A4" | "A5" | "A6" | "OVERFLOW"
	Kind       string `json:"kind"` // "filtered" | "dropped"
	Summary    string `json:"summary"`
	SavedRunes int    `json:"savedRunes"`
}

// S1ContextDebug is returned by GET /api/s1/debug for diagnosing S1 kwargs in the HUD Telemetry tab.
type S1ContextDebug struct {
	OK                 bool            `json:"ok"`
	PID                *int            `json:"pid,omitempty"`
	ConversationID     string          `json:"conversationId,omitempty"`
	Repo               string          `json:"repo,omitempty"`
	Model              string          `json:"model"`
	QuestionKey        string          `json:"questionKey"`
	QuestionPrompt     string          `json:"questionPrompt"`
	StateText          string          `json:"stateText"`
	HumanTurns         int             `json:"humanTurns"`
	HumanRawChars      int             `json:"humanRawChars"`
	HumanKeptChars     int             `json:"humanKeptChars"`
	AgentRawChars      int             `json:"agentRawChars"`
	AgentKeptChars     int             `json:"agentKeptChars"`
	TotalChars         int             `json:"totalChars"`
	BudgetChars        int             `json:"budgetChars"`
	EstTokens          int             `json:"estTokens"`
	Truncated          bool            `json:"truncated"`
	DroppedTurns       int             `json:"droppedTurns"`
	PendingFilterCount int             `json:"pendingFilterCount,omitempty"`
	Events             []S1FilterEvent `json:"events"`
	PPercent           *int            `json:"pPercent,omitempty"`
	S1Status           string          `json:"s1Status"`
	InputTokens        *int            `json:"inputTokens,omitempty"`
	LatencyMs          *int64          `json:"latencyMs,omitempty"`
	Error              string          `json:"error,omitempty"`
}

// S2WhyResponse is returned by GET/POST /api/s2/why for the Telemetry System-2 Pray Bar diagnosis.
type S2WhyResponse struct {
	OK              bool   `json:"ok"`
	PID             *int   `json:"pid,omitempty"`
	ConversationID  string `json:"conversationId,omitempty"`
	Repo            string `json:"repo,omitempty"`
	Status          string `json:"status"` // "idle" | "running" | "ready" | "error" | "no_context"
	Question        string `json:"question"`
	Answer          string `json:"answer,omitempty"`
	PPercent        *int   `json:"pPercent,omitempty"`
	CurrentPPercent *int   `json:"currentPPercent,omitempty"`
	Stale           bool   `json:"stale"`
	Trigger         string `json:"trigger,omitempty"` // "periodic" | "manual"
	Agent           string `json:"agent,omitempty"`
	LatencyMs       *int64 `json:"latencyMs,omitempty"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
	NextAutoSec     int    `json:"nextAutoSec,omitempty"`
	Error           string `json:"error,omitempty"`
}

// HudStatePayload is the top-level state object pushed to the HUD on every poll.
type HudStatePayload struct {
	OK             bool                `json:"ok"`
	Agents         []AgentCard         `json:"agents"`
	CompletedTasks []CompletedTask     `json:"completedTasks"`
	Conversations  []ConversationGroup `json:"conversations"`
	GodspeedRuns   []GodspeedRun       `json:"godspeedRuns"`
	Workspaces     []Workspace         `json:"workspaces"`
	LiveCount      int                 `json:"liveCount"`
	S1Server       S1ServerBadgeStatus `json:"s1Server"`
	UpdatedAt      string              `json:"updatedAt"`
}
