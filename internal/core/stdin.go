package core

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
)

// AgentState values emitted by Antigravity CLI in StatusLineData.AgentState.
const (
	AgentStateAuthenticating = "authenticating"
	AgentStateInitializing   = "initializing"
	AgentStateIdle           = "idle"
	AgentStateWorking        = "working"
	AgentStateToolUse        = "tool_use"
	AgentStateReviewing      = "reviewing"
	AgentStateMerging        = "merging"
	AgentStateError          = "error"
)

// CycleMode values emitted by Antigravity CLI in StatusLineData.CycleMode.
const (
	CycleModeDefault     = ""
	CycleModeAuto        = "auto"
	CycleModeAcceptEdits = "accept-edits"
	CycleModePlan        = "plan"
)

// HookEventName values received in HookInput.HookEventName and CLI hook subcommands.
const (
	HookSessionStart     = "SessionStart"
	HookPreInvocation    = "PreInvocation"
	HookPostInvocation   = "PostInvocation"
	HookPreToolUse       = "PreToolUse"
	HookPostToolUse      = "PostToolUse"
	HookStop             = "Stop"
	HookUserPromptSubmit = "UserPromptSubmit"
)

// StatusLineData is the exact ground-truth JSON payload piped to stdin of a
// custom statusLine command by Antigravity CLI (`agy` v1.5.23+).
type StatusLineData struct {
	CWD                     string                           `json:"cwd"`
	SessionID               string                           `json:"session_id"`
	ConversationID          string                           `json:"conversation_id"`
	ConversationTitle       string                           `json:"conversation_title,omitempty"`
	TranscriptPath          string                           `json:"transcript_path,omitempty"`
	Model                   *StatusLineModelInfo             `json:"model,omitempty"`
	Workspace               *StatusLineWorkspace             `json:"workspace,omitempty"`
	Version                 string                           `json:"version,omitempty"`
	ContextWindow           *StatusLineContext               `json:"context_window,omitempty"`
	Exceeds200kTokens       *bool                            `json:"exceeds_200k_tokens,omitempty"`
	Agent                   *StatusLineAgent                 `json:"agent,omitempty"`
	Product                 string                           `json:"product,omitempty"`
	Quota                   map[string]StatusLineQuotaBucket `json:"quota,omitempty"`
	BankedResets            *StatusLineBankedResets          `json:"banked_resets,omitempty"`
	AgentState              string                           `json:"agent_state,omitempty"`
	VCS                     *StatusLineVCS                   `json:"vcs,omitempty"`
	CycleMode               string                           `json:"cycle_mode,omitempty"`
	Sandbox                 *StatusLineSandbox               `json:"sandbox,omitempty"`
	Subagents               []StatusLineSubagent             `json:"subagents,omitempty"`
	ArtifactCount           int                              `json:"artifact_count,omitempty"`
	PlanTier                string                           `json:"plan_tier,omitempty"`
	Email                   string                           `json:"email,omitempty"`
	PendingInputCount       int                              `json:"pending_input_count,omitempty"`
	ToolConfirmationPending bool                             `json:"tool_confirmation_pending,omitempty"`
	TaskCount               int                              `json:"task_count,omitempty"`
	TerminalWidth           int                              `json:"terminal_width,omitempty"`
	Battle                  *StatusLineBattle                `json:"battle,omitempty"`
	Vim                     *StatusLineVim                   `json:"vim,omitempty"`
	Cost                    *StatusLineCost                  `json:"cost,omitempty"`
}

// EffectiveSessionID returns ConversationID if non-empty, falling back to SessionID.
func (s *StatusLineData) EffectiveSessionID() string {
	if s == nil {
		return ""
	}
	if id := strings.TrimSpace(s.ConversationID); id != "" {
		return id
	}
	return strings.TrimSpace(s.SessionID)
}

// EffectiveProjectDir returns the best available workspace project root path.
func (s *StatusLineData) EffectiveProjectDir() string {
	if s == nil {
		return ""
	}
	if s.Workspace != nil {
		if dir := strings.TrimSpace(s.Workspace.ProjectDir); dir != "" {
			return dir
		}
		if dir := strings.TrimSpace(s.Workspace.CurrentDir); dir != "" {
			return dir
		}
	}
	return strings.TrimSpace(s.CWD)
}

// EffectiveCurrentDir returns the active working directory inside the workspace.
func (s *StatusLineData) EffectiveCurrentDir() string {
	if s == nil {
		return ""
	}
	if s.Workspace != nil {
		if dir := strings.TrimSpace(s.Workspace.CurrentDir); dir != "" {
			return dir
		}
	}
	if dir := strings.TrimSpace(s.CWD); dir != "" {
		return dir
	}
	if s.Workspace != nil {
		return strings.TrimSpace(s.Workspace.ProjectDir)
	}
	return ""
}

// IsActiveTurn reports whether the agent is actively executing or streaming.
func (s *StatusLineData) IsActiveTurn() bool {
	if s == nil {
		return false
	}
	switch s.AgentState {
	case AgentStateWorking, AgentStateToolUse, AgentStateReviewing, AgentStateMerging, AgentStateInitializing:
		return true
	default:
		return false
	}
}

type StatusLineModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Effort      string `json:"effort,omitempty"` // "low" | "medium" | "high" | "xhigh" | "max"
}

type StatusLineWorkspace struct {
	CurrentDir string `json:"current_dir"`
	ProjectDir string `json:"project_dir"`
}

type StatusLineContext struct {
	TotalInputTokens    int                     `json:"total_input_tokens"`
	TotalOutputTokens   int                     `json:"total_output_tokens"`
	ContextWindowSize   int                     `json:"context_window_size"`
	UsedPercentage      *float64                `json:"used_percentage,omitempty"`
	RemainingPercentage *float64                `json:"remaining_percentage,omitempty"`
	CurrentUsage        *StatusLineCurrentUsage `json:"current_usage,omitempty"`
}

type StatusLineCurrentUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

type StatusLineQuotaBucket struct {
	RemainingFraction *float32   `json:"remaining_fraction,omitempty"`
	RemainingAmount   *int64     `json:"remaining_amount,omitempty"`
	ResetTime         *time.Time `json:"reset_time,omitempty"`
	ResetInSeconds    *int64     `json:"reset_in_seconds,omitempty"`
	Disabled          bool       `json:"disabled,omitempty"`
}

type StatusLineBankedResets struct {
	TotalRemaining    int        `json:"total_remaining"`
	ClaimableCount    int        `json:"claimable_count"`
	SoonestExpireTime *time.Time `json:"soonest_expire_time,omitempty"`
}

type StatusLineVCS struct {
	Type   string `json:"type"`             // "git" | "jj" | "hg" | "citc" | "p4"
	Branch string `json:"branch,omitempty"` // Active branch / bookmark
	Client string `json:"client,omitempty"` // CitC/Perforce client name if applicable
	Dirty  bool   `json:"dirty,omitempty"`  // Working tree has uncommitted modifications
}

type StatusLineSandbox struct {
	Enabled      bool `json:"enabled"`
	AllowNetwork bool `json:"allow_network,omitempty"`
}

type StatusLineSubagent struct {
	Name   string `json:"name"`
	Role   string `json:"role,omitempty"`
	Model  string `json:"model,omitempty"`
	Status string `json:"status"` // "running" | "completed" | "error" | ...
}

type StatusLineBattle struct {
	Status     string `json:"status"`
	FocusedArm int    `json:"focused_arm"`
}

type StatusLineVim struct {
	Mode string `json:"mode"` // "NORMAL" | "INSERT" | "VISUAL" | "V-LINE"
}

type StatusLineCost struct {
	TotalUSD    float64 `json:"total_usd"`
	SubagentUSD float64 `json:"subagent_usd"`
	Estimated   bool    `json:"estimated"`
}

type StatusLineAgent struct {
	Name string `json:"name"`
}

// MaxStdinBytes caps statusLine and hook stdin payloads at 4 MiB for OOM safety.
const MaxStdinBytes = 4 << 20

// ParseStatusLineStdin decodes a StatusLineData JSON payload from r.
// An empty stream returns an empty non-nil StatusLineData without error.
func ParseStatusLineStdin(r io.Reader) (*StatusLineData, error) {
	if r == nil {
		return &StatusLineData{}, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r, MaxStdinBytes))
	if err != nil {
		return &StatusLineData{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return &StatusLineData{}, nil
	}
	// Strip optional UTF-8 BOM.
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	var data StatusLineData
	if err := json.Unmarshal(trimmed, &data); err != nil {
		return &StatusLineData{}, err
	}
	return &data, nil
}

// HookInput represents the camelCase protojson payload piped to lifecycle hooks
// defined in hooks.json (HookArgsCommon + event-specific fields).
type HookInput struct {
	ConversationID        string        `json:"conversationId,omitempty"`
	RootConversationID    string        `json:"rootConversationId,omitempty"`
	ParentConversationID  string        `json:"parentConversationId,omitempty"`
	WorkspacePaths        []string      `json:"workspacePaths,omitempty"`
	TranscriptPath        string        `json:"transcriptPath,omitempty"`
	ArtifactDirectoryPath string        `json:"artifactDirectoryPath,omitempty"`
	ExecutionID           string        `json:"executionId,omitempty"`
	ModelName             string        `json:"modelName,omitempty"`
	IsBattleMode          bool          `json:"isBattleMode,omitempty"`
	LastUserInput         string        `json:"lastUserInput,omitempty"`
	AgentName             string        `json:"agentName,omitempty"`
	CallerContext         string        `json:"callerContext,omitempty"`
	HookEventName         string        `json:"hookEventName,omitempty"`
	CWD                   string        `json:"cwd,omitempty"`
	TrajectorySource      string        `json:"trajectorySource,omitempty"`

	// PreToolUse & PostToolUse fields
	ToolCall  *HookToolCall `json:"toolCall,omitempty"`
	StepIdx   int           `json:"stepIdx,omitempty"`
	InvokedBy string        `json:"invokedBy,omitempty"`
	Result    string        `json:"result,omitempty"`
	Error     string        `json:"error,omitempty"`

	// PreInvocation & PostInvocation fields
	InvocationNum   int    `json:"invocationNum,omitempty"`
	InitialNumSteps int    `json:"initialNumSteps,omitempty"`
	ModelOutput     string `json:"modelOutput,omitempty"`
	ModelThinking   string `json:"modelThinking,omitempty"`

	// Stop fields
	ExecutionNum       int    `json:"executionNum,omitempty"`
	TerminationReason  string `json:"terminationReason,omitempty"`
	FullyIdle          bool   `json:"fullyIdle,omitempty"`
	FinalModelOutput   string `json:"finalModelOutput,omitempty"`
	ContinuationActive bool   `json:"continuationActive,omitempty"`
}

// EffectiveConversationID returns ConversationID or RootConversationID.
func (h *HookInput) EffectiveConversationID() string {
	if h == nil {
		return ""
	}
	if id := strings.TrimSpace(h.ConversationID); id != "" {
		return id
	}
	return strings.TrimSpace(h.RootConversationID)
}

// EffectiveProjectDir returns the primary workspace path or CWD.
func (h *HookInput) EffectiveProjectDir() string {
	if h == nil {
		return ""
	}
	for _, p := range h.WorkspacePaths {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			return trimmed
		}
	}
	return strings.TrimSpace(h.CWD)
}

type HookToolCall struct {
	ID   string         `json:"id,omitempty"`
	Name string         `json:"name,omitempty"`
	Args map[string]any `json:"args,omitempty"`
}

// ParseHookStdin decodes a HookInput JSON payload from r.
func ParseHookStdin(r io.Reader) (*HookInput, error) {
	if r == nil {
		return &HookInput{}, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r, MaxStdinBytes))
	if err != nil {
		return &HookInput{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return &HookInput{}, nil
	}
	trimmed = bytes.TrimPrefix(trimmed, []byte{0xEF, 0xBB, 0xBF})
	var in HookInput
	if err := json.Unmarshal(trimmed, &in); err != nil {
		return &HookInput{}, err
	}
	return &in, nil
}

// HookOutput represents the JSON response emitted on stdout by a lifecycle hook.
type HookOutput struct {
	Decision            string             `json:"decision,omitempty"`
	Overwrite           map[string]any     `json:"overwrite,omitempty"`
	OverwriteResult     string             `json:"overwriteResult,omitempty"`
	PermissionOverrides []any              `json:"permissionOverrides,omitempty"`
	TerminationBehavior string             `json:"terminationBehavior,omitempty"`
	InjectSteps         []HookInjectedStep `json:"injectSteps,omitempty"`
}

type HookInjectedStep struct {
	SystemMessage *HookSystemMessage `json:"systemMessage,omitempty"`
}

// HookSystemMessage intentionally serializes SystemMessage without omitempty so
// an empty string ("") renders zero-token inline UI banners via Metadata["user_markdown"].
type HookSystemMessage struct {
	SystemMessage string            `json:"systemMessage"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

// NewEmptyHookOutput returns an empty JSON object response `{}`.
func NewEmptyHookOutput() HookOutput {
	return HookOutput{}
}

// NewAllowHookOutput returns `{"decision":"allow"}` for PreToolUse hooks.
func NewAllowHookOutput() HookOutput {
	return HookOutput{Decision: "allow"}
}

// NewStopHookOutput returns `{"decision":"stop"}` for Stop hooks.
func NewStopHookOutput() HookOutput {
	return HookOutput{Decision: "stop"}
}

// NewUserMarkdownHookOutput builds a HookOutput that renders rich userMarkdown
// inline in the Antigravity TUI while injecting promptMessage to the LLM
// (pass promptMessage == "" for 100% zero-token UI-only banners).
func NewUserMarkdownHookOutput(userMarkdown string, promptMessage string) HookOutput {
	meta := map[string]string{}
	if userMarkdown != "" {
		meta["user_markdown"] = userMarkdown
	}
	var metaOut map[string]string
	if len(meta) > 0 {
		metaOut = meta
	}
	return HookOutput{
		InjectSteps: []HookInjectedStep{
			{
				SystemMessage: &HookSystemMessage{
					SystemMessage: promptMessage,
					Metadata:      metaOut,
				},
			},
		},
	}
}

// TranscriptStepLine matches `chatconverters.stepSummary` in transcript.jsonl.
type TranscriptStepLine struct {
	StepIndex       *uint32              `json:"step_index,omitempty"`
	Source          string               `json:"source,omitempty"` // "USER_EXPLICIT" | "SYSTEM" | "MODEL"
	Type            string               `json:"type,omitempty"`   // "USER_INPUT" | "SYSTEM_MESSAGE" | "PLANNER_RESPONSE" | "GENERIC"
	Status          string               `json:"status,omitempty"` // "DONE" | "RUNNING" | "ERROR" | "CANCELED"
	ExitCode        *int32               `json:"exit_code,omitempty"`
	Error           string               `json:"error,omitempty"`
	ErrorCode       uint32               `json:"error_code,omitempty"`
	CreatedAt       string               `json:"created_at,omitempty"`
	Model           string               `json:"model,omitempty"`
	InputTokens     *uint64              `json:"input_tokens,omitempty"`
	CacheReadTokens *uint64              `json:"cache_read_tokens,omitempty"`
	OutputTokens    *uint64              `json:"output_tokens,omitempty"`
	Content         string               `json:"content,omitempty"`
	Thinking        string               `json:"thinking,omitempty"`
	ToolCalls       []TranscriptToolCall `json:"tool_calls,omitempty"`
	Media           []TranscriptMedia    `json:"media,omitempty"`
	TruncatedFields []string             `json:"truncated_fields,omitempty"`
}

type TranscriptToolCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

type TranscriptMedia struct {
	MimeType string `json:"mime_type,omitempty"`
	URI      string `json:"uri,omitempty"`
}

// SwarmRosterFile matches `.system_generated/swarm/members.json`.
type SwarmRosterFile struct {
	Title    string                      `json:"title,omitempty"`
	Members  map[string]SwarmMemberEntry `json:"members,omitempty"`
	Channels map[string]any              `json:"channels,omitempty"`
}

type SwarmMemberEntry struct {
	ConversationID string `json:"conversation_id,omitempty"`
	Role           string `json:"role,omitempty"`
	AddedBy        string `json:"added_by,omitempty"`
	DesiredState   string `json:"desired_state,omitempty"`
	DesiredModel   string `json:"desired_model,omitempty"`
	AppliedModel   string `json:"applied_model,omitempty"`
	WorkspaceMode  string `json:"workspace_mode,omitempty"`
	WakeMode       string `json:"wake_mode,omitempty"`
	WaitSince      int    `json:"wait_since,omitempty"`
	LastReadSeq    int    `json:"last_read_seq,omitempty"`
}

// SwarmBoardLine matches lines in `.system_generated/swarm/board.jsonl`.
type SwarmBoardLine struct {
	Seq       int    `json:"seq"`
	Agent     string `json:"agent"`
	Text      string `json:"text"`
	Time      string `json:"time,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Channel   string `json:"channel,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// SwarmPlanFile matches `.system_generated/swarm/plan.json`.
type SwarmPlanFile struct {
	Goal struct {
		Title string `json:"title,omitempty"`
		Line  string `json:"line,omitempty"`
	} `json:"goal"`
	Tasks   map[string]string `json:"tasks,omitempty"`
	Threads []struct {
		ID    string   `json:"id,omitempty"`
		Title string   `json:"title,omitempty"`
		Goal  string   `json:"goal,omitempty"`
		Tasks []string `json:"tasks,omitempty"`
	} `json:"threads,omitempty"`
}

