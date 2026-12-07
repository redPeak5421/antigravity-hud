package core

import "time"

// DrawerKind identifies expandable inspector drawers in `dock` and `dashboard`.
type DrawerKind string

const (
	DrawerNone        DrawerKind = "none"
	DrawerQuota       DrawerKind = "quota"
	DrawerContext     DrawerKind = "context"
	DrawerMedia       DrawerKind = "media"
	DrawerGit         DrawerKind = "git"
	DrawerAgents      DrawerKind = "agents"
	DrawerTools       DrawerKind = "tools"
	DrawerTheme       DrawerKind = "theme"
	DrawerCheckpoints DrawerKind = "checkpoints"
)

// AllDrawerKinds lists all non-empty expandable drawers in tab order.
var AllDrawerKinds = []DrawerKind{
	DrawerQuota,
	DrawerContext,
	DrawerMedia,
	DrawerGit,
	DrawerAgents,
	DrawerTools,
	DrawerCheckpoints,
	DrawerTheme,
}

// IsValid reports whether d is a recognized DrawerKind.
func (d DrawerKind) IsValid() bool {
	switch d {
	case DrawerNone, DrawerQuota, DrawerContext, DrawerMedia, DrawerGit, DrawerAgents, DrawerTools, DrawerTheme, DrawerCheckpoints:
		return true
	default:
		return false
	}
}

// Rect records spatial bounding-box coordinates (0-indexed terminal cells) for
// grokbuild-style mouse click & hover hit-testing in `render`, `dock`, and `dashboard`.
type Rect struct {
	X         int    `json:"x"`
	Y         int    `json:"y"`
	W         int    `json:"w"`
	H         int    `json:"h"`
	ID        string `json:"id"`
	ActionURI string `json:"action_uri,omitempty"`
	RightURI  string `json:"right_uri,omitempty"`
	Tooltip   string `json:"tooltip,omitempty"`
}

// Contains reports whether cell coordinate (x, y) falls inside r.
func (r Rect) Contains(x, y int) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// RenderOutput holds ANSI-rendered status lines plus spatial hit-target Rects.
type RenderOutput struct {
	Lines []string `json:"lines"`
	Text  string   `json:"text"`
	Rects []Rect   `json:"rects,omitempty"`
	Width int      `json:"width"`
}

// PtyHitmap records rendered HUD dimensions and spatial hit-target Rects for the pure-Go PTY supervisor.
type PtyHitmap struct {
	SessionID   string    `json:"session_id"`
	WrapID      string    `json:"wrap_id,omitempty"`
	Width       int       `json:"width"`
	LineCount   int       `json:"line_count"`
	PlainLines  []string  `json:"plain_lines,omitempty"`
	StyledLines []string  `json:"styled_lines,omitempty"`
	Rects       []Rect    `json:"rects,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// HudSnapshot is the unified read-only view-model passed into `render`, `dock`, and `dashboard`.
type HudSnapshot struct {
	GeneratedAt      time.Time           `json:"generated_at"`
	SessionID        string              `json:"session_id"`
	ConversationID   string              `json:"conversation_id"`
	TerminalWidth    int                 `json:"terminal_width"`
	Status           *StatusLineData     `json:"status,omitempty"`
	Config           Config              `json:"config"`
	Transcript       TranscriptSummary   `json:"transcript"`
	Swarm            SwarmSummary        `json:"swarm"`
	Git              GitSummary          `json:"git"`
	EnvCounts        CustomizationCounts `json:"env_counts"`
	Clipboard        *ClipboardMedia     `json:"clipboard,omitempty"`
	RecentScreenshot *SessionMediaItem   `json:"recent_screenshot,omitempty"`
	StagedMedia      []StagedMediaItem   `json:"staged_media,omitempty"`
	SessionMedia     []SessionMediaItem  `json:"session_media,omitempty"`
	Checkpoints      []CheckpointEntry   `json:"checkpoints,omitempty"`
	Stashes          []StashEntry        `json:"stashes,omitempty"`
	UI               SessionUIState      `json:"ui"`
}

// SessionUIState persists per-conversation interactive HUD state across `render`,
// `dock`, `actions`, and `dashboard` via SessionStatePath(convID).
type SessionUIState struct {
	ConversationID string     `json:"conversation_id,omitempty"`
	ActivePreset   Preset     `json:"active_preset,omitempty"`
	ActiveTheme    string     `json:"active_theme,omitempty"`
	ActiveLanguage string     `json:"active_language,omitempty"`
	OpenDrawer     DrawerKind `json:"open_drawer,omitempty"`
	PreviewMediaID string     `json:"preview_media_id,omitempty"`
	HoveredID      string     `json:"hovered_id,omitempty"`
	DockActive     bool       `json:"dock_active,omitempty"`
	DockPID        int        `json:"dock_pid,omitempty"`
	HostPID        int        `json:"host_pid,omitempty"`
	DockPaneID     string     `json:"dock_pane_id,omitempty"`
	AgyPaneID      string     `json:"agy_pane_id,omitempty"`
	ToastMessage   string     `json:"toast_message,omitempty"`
	ToastExpiresAt *time.Time `json:"toast_expires_at,omitempty"`
	CompactWarned  bool       `json:"compact_warned,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// LatestSessionPointer tracks the most recently updated conversation so standalone
// `dock` and `dashboard` invocations auto-attach without requiring `--session`.
type LatestSessionPointer struct {
	ConversationID string    `json:"conversation_id"`
	SessionID      string    `json:"session_id,omitempty"`
	ProjectDir     string    `json:"project_dir,omitempty"`
	TranscriptPath string    `json:"transcript_path,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// TranscriptSummary holds metrics extracted via O(delta) byte-offset tailing of transcript.jsonl.
type TranscriptSummary struct {
	StepCount               int            `json:"step_count"`
	SessionStart            *time.Time     `json:"session_start,omitempty"`
	DurationSeconds         int64          `json:"duration_seconds"`
	ActiveTools             []ToolActivity `json:"active_tools,omitempty"`
	RecentTools             []ToolActivity `json:"recent_tools,omitempty"`
	ToolCounts              map[string]int `json:"tool_counts,omitempty"`
	ToolErrors              map[string]int `json:"tool_errors,omitempty"`
	UpdateSteps             []StepItem     `json:"update_steps,omitempty"`
	StepsDone               int            `json:"steps_done"`
	StepsTotal              int            `json:"steps_total"`
	AttachedMediaURIs       []MediaRef     `json:"attached_media_uris,omitempty"`
	TokPerSec               float64        `json:"tok_per_sec"`
	TurnTokenHistory        []int          `json:"turn_token_history,omitempty"`
	AvgTurnDelta            int            `json:"avg_turn_delta"`
	AutoCompactThresholdPct float64        `json:"auto_compact_threshold_pct,omitempty"`
	EstTurnsToCompact       int            `json:"est_turns_to_compact"` // -1 when unknown or idle
	TopTokenHogs            []TokenHogItem `json:"top_token_hogs,omitempty"`
	DaemonPorts             []DaemonPort   `json:"daemon_ports,omitempty"`
}

type ToolActivity struct {
	ID         string     `json:"id,omitempty"`
	StepIndex  int        `json:"step_index,omitempty"`
	Name       string     `json:"name"`
	Target     string     `json:"target,omitempty"`
	Line       int        `json:"line,omitempty"`
	Status     string     `json:"status"` // "running" | "done" | "error"
	ExitCode   *int       `json:"exit_code,omitempty"`
	Error      string     `json:"error,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	DurationMs int64      `json:"duration_ms,omitempty"`
}

type StepItem struct {
	Title  string `json:"title"`
	Status string `json:"status"` // "pending" | "in_progress" | "done" | "skipped" | "failed"
}

type MediaRef struct {
	StepIndex int    `json:"step_index,omitempty"`
	MimeType  string `json:"mime_type,omitempty"`
	URI       string `json:"uri"`
	CreatedAt string `json:"created_at,omitempty"`
}

type TokenHogItem struct {
	StepIndex int    `json:"step_index,omitempty"`
	Kind      string `json:"kind"` // "tool" | "media" | "prompt" | "system"
	Label     string `json:"label"`
	Path      string `json:"path,omitempty"`
	Tokens    int    `json:"tokens"`
}

type DaemonPort struct {
	TaskID  string `json:"task_id,omitempty"`
	Port    int    `json:"port"`
	URL     string `json:"url"`
	Command string `json:"command,omitempty"`
	PID     int    `json:"pid,omitempty"`
}

type CustomizationCounts struct {
	Rules      int `json:"rules"`
	Skills     int `json:"skills"`
	Plugins    int `json:"plugins"`
	Hooks      int `json:"hooks"`
	MCPServers int `json:"mcp_servers"`
}

// SwarmSummary aggregates passive `/swarm` state (`members.json`, `board.jsonl`, `plan.json`).
type SwarmSummary struct {
	Active         bool                `json:"active"`
	Title          string              `json:"title,omitempty"`
	Goal           string              `json:"goal,omitempty"`
	Workers        []SwarmWorkerStatus `json:"workers,omitempty"`
	WorkingCount   int                 `json:"working_count"`
	WaitingCount   int                 `json:"waiting_count"`
	DoneCount      int                 `json:"done_count"`
	RecentBoardSeq int                 `json:"recent_board_seq"`
	RecentMessages []SwarmBoardPreview `json:"recent_messages,omitempty"`
}

type SwarmWorkerStatus struct {
	Name           string `json:"name"`
	Role           string `json:"role,omitempty"`
	Model          string `json:"model,omitempty"`
	State          string `json:"state"` // "working" | "waiting" | "done" | "stopped" | "killed"
	WorkspaceMode  string `json:"workspace_mode,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
	LastReadSeq    int    `json:"last_read_seq,omitempty"`
	Task           string `json:"task,omitempty"`
	ElapsedSeconds int64  `json:"elapsed_seconds,omitempty"`
}

type SwarmBoardPreview struct {
	Seq    int    `json:"seq"`
	Agent  string `json:"agent"`
	Text   string `json:"text"`
	Time   string `json:"time,omitempty"`
	IsDone bool   `json:"is_done,omitempty"`
}

// GitSummary combines 0ms stdin VCS telemetry with mtime-cached git porcelain/diff enrichment.
type GitSummary struct {
	Available      bool            `json:"available"`
	VCSType        string          `json:"vcs_type,omitempty"`
	RepoRoot       string          `json:"repo_root,omitempty"`
	HeadSHA        string          `json:"head_sha,omitempty"`
	Branch         string          `json:"branch,omitempty"`
	Dirty          bool            `json:"dirty"`
	Ahead          int             `json:"ahead"`
	Behind         int             `json:"behind"`
	AddedLines     int             `json:"added_lines"`
	DeletedLines   int             `json:"deleted_lines"`
	ChangedFiles   int             `json:"changed_files"`
	UntrackedFiles int             `json:"untracked_files"`
	ModifiedPaths  []GitFileChange `json:"modified_paths,omitempty"`
	StashCount     int             `json:"stash_count"`
	IsWorktree     bool            `json:"is_worktree"`
	WorktreeName   string          `json:"worktree_name,omitempty"`
	RemoteURL      string          `json:"remote_url,omitempty"`
}

type GitFileChange struct {
	Path      string `json:"path"`
	Status    string `json:"status"` // "M" | "A" | "D" | "R" | "?"
	Added     int    `json:"added,omitempty"`
	Deleted   int    `json:"deleted,omitempty"`
	FirstLine int    `json:"first_line,omitempty"`
}

// ClipboardMedia describes an image/media item currently on the OS clipboard.
type ClipboardMedia struct {
	HasImage    bool      `json:"has_image"`
	HasText     bool      `json:"has_text"`
	ChangeCount int64     `json:"change_count,omitempty"`
	ID          string    `json:"id,omitempty"`
	Name        string    `json:"name,omitempty"`
	Path        string    `json:"path,omitempty"`
	URI         string    `json:"uri,omitempty"`
	Mime        string    `json:"mime,omitempty"`
	Width       int       `json:"width,omitempty"`
	Height      int       `json:"height,omitempty"`
	Bytes       int64     `json:"bytes,omitempty"`
	EstTokens   int       `json:"est_tokens,omitempty"`
	SHA256      string    `json:"sha256,omitempty"`
	Source      string    `json:"source,omitempty"` // "clipboard" | "file-url"
	CreatedAt   time.Time `json:"created_at,omitempty"`
}

// StagedMediaItem describes an image or attachment in the HUD pre-send staging tray.
type StagedMediaItem struct {
	ID        string    `json:"id"`
	Index     int       `json:"index"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	URI       string    `json:"uri,omitempty"`
	Mime      string    `json:"mime"`
	Width     int       `json:"width,omitempty"`
	Height    int       `json:"height,omitempty"`
	Bytes     int64     `json:"bytes"`
	EstTokens int       `json:"est_tokens"`
	SHA256    string    `json:"sha256"`
	Source    string    `json:"source,omitempty"` // "clipboard" | "screenshot" | "file" | "stash"
	Pinned    bool      `json:"pinned,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// SessionMediaItem describes media already attached to the conversation or brain artifacts.
type SessionMediaItem struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Path      string    `json:"path,omitempty"`
	URI       string    `json:"uri,omitempty"`
	Mime      string    `json:"mime"`
	Width     int       `json:"width,omitempty"`
	Height    int       `json:"height,omitempty"`
	Bytes     int64     `json:"bytes"`
	EstTokens int       `json:"est_tokens"`
	SHA256    string    `json:"sha256,omitempty"`
	Source    string    `json:"source,omitempty"` // "transcript" | "uploaded" | "artifact" | "scratch" | "screenshot"
	StepIndex int       `json:"step_index,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// CheckpointEntry records a zero-index-touch `git stash create` turn snapshot for `/undo`.
type CheckpointEntry struct {
	ID                 string    `json:"id,omitempty"`
	Turn               int       `json:"turn"`
	CommitSHA          string    `json:"commit_sha"`
	HeadSHA            string    `json:"head_sha,omitempty"`
	Branch             string    `json:"branch,omitempty"`
	CleanTree          bool      `json:"clean_tree,omitempty"`
	Timestamp          time.Time `json:"timestamp"`
	PromptPreview      string    `json:"prompt_preview,omitempty"`
	FilesChanged       []string  `json:"files_changed,omitempty"`
	UntrackedBackupDir string    `json:"untracked_backup_dir,omitempty"`
}

// StashEntry stores a parked prompt draft + staged media bundle in the `/stash` vault.
type StashEntry struct {
	ID             string            `json:"id"`
	Title          string            `json:"title,omitempty"`
	ConversationID string            `json:"conversation_id,omitempty"`
	ProjectDir     string            `json:"project_dir,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	Text           string            `json:"text"`
	MediaItems     []StagedMediaItem `json:"media_items,omitempty"`
}
