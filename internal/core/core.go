package core
import ("bytes"; "encoding/json"; "errors"; "io"; "os"; "path/filepath"; "runtime"; "slices"; "strings"; "sync/atomic"; "time")
type (
	DrawerKind string; Preset string; LineLayout string; LineWrap string; IconMode string; BarStyle string
	Rect struct { X int `json:"x"`; Y int `json:"y"`; W int `json:"w"`; H int `json:"h"`; ID string `json:"id"`; ActionURI string `json:"action_uri,omitempty"`; RightURI string `json:"right_uri,omitempty"`; Tooltip string `json:"tooltip,omitempty"` }
	RenderOutput struct { Lines []string `json:"lines"`; Text string `json:"text"`; Rects []Rect `json:"rects,omitempty"`; Width int `json:"width"` }
	PtyHitmap struct { SessionID string `json:"session_id"`; WrapID string `json:"wrap_id,omitempty"`; Width int `json:"width"`; LineCount int `json:"line_count"`; PlainLines []string `json:"plain_lines,omitempty"`; StyledLines []string `json:"styled_lines,omitempty"`; Rects []Rect `json:"rects,omitempty"`; UpdatedAt time.Time `json:"updated_at"` }
	LatestSessionPointer struct { ConversationID string `json:"conversation_id"`; SessionID string `json:"session_id,omitempty"`; ProjectDir string `json:"project_dir,omitempty"`; TranscriptPath string `json:"transcript_path,omitempty"`; UpdatedAt time.Time `json:"updated_at"` }
	StepItem struct { Title string `json:"title"`; Status string `json:"status"` }
	MediaRef struct { StepIndex int `json:"step_index,omitempty"`; MimeType string `json:"mime_type,omitempty"`; URI string `json:"uri"`; CreatedAt string `json:"created_at,omitempty"` }
	TokenHogItem struct { StepIndex int `json:"step_index,omitempty"`; Kind string `json:"kind"`; Label string `json:"label"`; Path string `json:"path,omitempty"`; Tokens int `json:"tokens"` }
	DaemonPort struct { TaskID string `json:"task_id,omitempty"`; Port int `json:"port"`; URL string `json:"url"`; Command string `json:"command,omitempty"`; PID int `json:"pid,omitempty"` }
	CustomizationCounts struct { Rules int `json:"rules"`; Skills int `json:"skills"`; Plugins int `json:"plugins"`; Hooks int `json:"hooks"`; MCPServers int `json:"mcp_servers"` }
	ToolActivity struct { ID string `json:"id,omitempty"`; StepIndex int `json:"step_index,omitempty"`; Name string `json:"name"`; Target string `json:"target,omitempty"`; Line int `json:"line,omitempty"`; Status string `json:"status"`; ExitCode *int `json:"exit_code,omitempty"`; Error string `json:"error,omitempty"`; StartedAt *time.Time `json:"started_at,omitempty"`; DurationMs int64 `json:"duration_ms,omitempty"` }
	GitFileChange struct { Path string `json:"path"`; Status string `json:"status"`; Added int `json:"added,omitempty"`; Deleted int `json:"deleted,omitempty"`; FirstLine int `json:"first_line,omitempty"` }
	SwarmBoardPreview struct { Seq int `json:"seq"`; Agent string `json:"agent"`; Text string `json:"text"`; Time string `json:"time,omitempty"`; IsDone bool `json:"is_done,omitempty"` }
	SwarmWorkerStatus struct { Name string `json:"name"`; Role string `json:"role,omitempty"`; Model string `json:"model,omitempty"`; State string `json:"state"`; WorkspaceMode string `json:"workspace_mode,omitempty"`; ConversationID string `json:"conversation_id,omitempty"`; LastReadSeq int `json:"last_read_seq,omitempty"`; Task string `json:"task,omitempty"`; ElapsedSeconds int64 `json:"elapsed_seconds,omitempty"` }
	SwarmSummary struct { Active bool `json:"active"`; Title string `json:"title,omitempty"`; Goal string `json:"goal,omitempty"`; Workers []SwarmWorkerStatus `json:"workers,omitempty"`; WorkingCount int `json:"working_count"`; WaitingCount int `json:"waiting_count"`; DoneCount int `json:"done_count"`; RecentBoardSeq int `json:"recent_board_seq"`; RecentMessages []SwarmBoardPreview `json:"recent_messages,omitempty"` }
	GitSummary struct { Available bool `json:"available"`; VCSType string `json:"vcs_type,omitempty"`; RepoRoot string `json:"repo_root,omitempty"`; HeadSHA string `json:"head_sha,omitempty"`; Branch string `json:"branch,omitempty"`; Dirty bool `json:"dirty"`; Ahead int `json:"ahead"`; Behind int `json:"behind"`; AddedLines int `json:"added_lines"`; DeletedLines int `json:"deleted_lines"`; ChangedFiles int `json:"changed_files"`; UntrackedFiles int `json:"untracked_files"`; ModifiedPaths []GitFileChange `json:"modified_paths,omitempty"`; StashCount int `json:"stash_count"`; IsWorktree bool `json:"is_worktree"`; WorktreeName string `json:"worktree_name,omitempty"`; RemoteURL string `json:"remote_url,omitempty"` }
	ClipboardMedia struct { HasImage bool `json:"has_image"`; HasText bool `json:"has_text"`; ChangeCount int64 `json:"change_count,omitempty"`; ID string `json:"id,omitempty"`; Name string `json:"name,omitempty"`; Path string `json:"path,omitempty"`; URI string `json:"uri,omitempty"`; Mime string `json:"mime,omitempty"`; Width int `json:"width,omitempty"`; Height int `json:"height,omitempty"`; Bytes int64 `json:"bytes,omitempty"`; EstTokens int `json:"est_tokens,omitempty"`; SHA256 string `json:"sha256,omitempty"`; Source string `json:"source,omitempty"`; CreatedAt time.Time `json:"created_at,omitempty"` }
	StagedMediaItem struct { ID string `json:"id"`; Index int `json:"index"`; Name string `json:"name"`; Path string `json:"path"`; URI string `json:"uri,omitempty"`; Mime string `json:"mime"`; Width int `json:"width,omitempty"`; Height int `json:"height,omitempty"`; Bytes int64 `json:"bytes"`; EstTokens int `json:"est_tokens"`; SHA256 string `json:"sha256"`; Source string `json:"source,omitempty"`; Pinned bool `json:"pinned,omitempty"`; CreatedAt time.Time `json:"created_at"` }
	SessionMediaItem struct { ID string `json:"id"`; Name string `json:"name"`; Path string `json:"path,omitempty"`; URI string `json:"uri,omitempty"`; Mime string `json:"mime"`; Width int `json:"width,omitempty"`; Height int `json:"height,omitempty"`; Bytes int64 `json:"bytes"`; EstTokens int `json:"est_tokens"`; SHA256 string `json:"sha256,omitempty"`; Source string `json:"source,omitempty"`; StepIndex int `json:"step_index,omitempty"`; CreatedAt time.Time `json:"created_at"` }
	CheckpointEntry struct { ID string `json:"id,omitempty"`; Turn int `json:"turn"`; CommitSHA string `json:"commit_sha"`; HeadSHA string `json:"head_sha,omitempty"`; Branch string `json:"branch,omitempty"`; CleanTree bool `json:"clean_tree,omitempty"`; Timestamp time.Time `json:"timestamp"`; PromptPreview string `json:"prompt_preview,omitempty"`; FilesChanged []string `json:"files_changed,omitempty"`; UntrackedBackupDir string `json:"untracked_backup_dir,omitempty"` }
	StashEntry struct { ID string `json:"id"`; Title string `json:"title,omitempty"`; ConversationID string `json:"conversation_id,omitempty"`; ProjectDir string `json:"project_dir,omitempty"`; CreatedAt time.Time `json:"created_at"`; Text string `json:"text"`; MediaItems []StagedMediaItem `json:"media_items,omitempty"` }
	SessionUIState struct { ConversationID string `json:"conversation_id,omitempty"`; ActivePreset Preset `json:"active_preset,omitempty"`; ActiveTheme string `json:"active_theme,omitempty"`; ActiveLanguage string `json:"active_language,omitempty"`; OpenDrawer DrawerKind `json:"open_drawer,omitempty"`; PreviewMediaID string `json:"preview_media_id,omitempty"`; HoveredID string `json:"hovered_id,omitempty"`; DockActive bool `json:"dock_active,omitempty"`; DockPID int `json:"dock_pid,omitempty"`; HostPID int `json:"host_pid,omitempty"`; WrapID string `json:"wrap_id,omitempty"`; DockPaneID string `json:"dock_pane_id,omitempty"`; AgyPaneID string `json:"agy_pane_id,omitempty"`; ToastMessage string `json:"toast_message,omitempty"`; ToastExpiresAt *time.Time `json:"toast_expires_at,omitempty"`; CompactWarned bool `json:"compact_warned,omitempty"`; UpdatedAt time.Time `json:"updated_at"` }
	TranscriptSummary struct { StepCount int `json:"step_count"`; SessionStart *time.Time `json:"session_start,omitempty"`; DurationSeconds int64 `json:"duration_seconds"`; ActiveTools []ToolActivity `json:"active_tools,omitempty"`; RecentTools []ToolActivity `json:"recent_tools,omitempty"`; ToolCounts map[string]int `json:"tool_counts,omitempty"`; ToolErrors map[string]int `json:"tool_errors,omitempty"`; UpdateSteps []StepItem `json:"update_steps,omitempty"`; StepsDone int `json:"steps_done"`; StepsTotal int `json:"steps_total"`; AttachedMediaURIs []MediaRef `json:"attached_media_uris,omitempty"`; TokPerSec float64 `json:"tok_per_sec"`; TurnTokenHistory []int `json:"turn_token_history,omitempty"`; AvgTurnDelta int `json:"avg_turn_delta"`; AutoCompactThresholdPct float64 `json:"auto_compact_threshold_pct,omitempty"`; EstTurnsToCompact int `json:"est_turns_to_compact"`; TopTokenHogs []TokenHogItem `json:"top_token_hogs,omitempty"`; DaemonPorts []DaemonPort `json:"daemon_ports,omitempty"` }
	HudSnapshot struct { GeneratedAt time.Time `json:"generated_at"`; SessionID string `json:"session_id"`; ConversationID string `json:"conversation_id"`; TerminalWidth int `json:"terminal_width"`; Status *StatusLineData `json:"status,omitempty"`; Config Config `json:"config"`; Transcript TranscriptSummary `json:"transcript"`; Swarm SwarmSummary `json:"swarm"`; Git GitSummary `json:"git"`; EnvCounts CustomizationCounts `json:"env_counts"`; Clipboard *ClipboardMedia `json:"clipboard,omitempty"`; RecentScreenshot *SessionMediaItem `json:"recent_screenshot,omitempty"`; StagedMedia []StagedMediaItem `json:"staged_media,omitempty"`; SessionMedia []SessionMediaItem `json:"session_media,omitempty"`; Checkpoints []CheckpointEntry `json:"checkpoints,omitempty"`; Stashes []StashEntry `json:"stashes,omitempty"`; UI SessionUIState `json:"ui"` }
	Config struct { Preset Preset `json:"preset"`; LineLayout LineLayout `json:"lineLayout"`; LineWrap LineWrap `json:"lineWrap"`; ElementOrder []string `json:"elementOrder"`; Lines []string `json:"lines,omitempty"`; Separator string `json:"separator"`; PathLevels int `json:"pathLevels"`; IconMode IconMode `json:"iconMode"`; OSC8Links bool `json:"osc8Links"`; OSC8Actions bool `json:"osc8Actions"`; PreferredEditor string `json:"preferredEditor"`; Git GitConfig `json:"git"`; Display DisplayConfig `json:"display"`; Thresholds ThresholdsConfig `json:"thresholds"`; Checkpoints CheckpointsConfig `json:"checkpoints"`; Theme string `json:"theme"`; Language string `json:"language"`; Colors ColorsConfig `json:"colors"`; Icons IconsConfig `json:"icons,omitempty"` }
	GitConfig struct { Enabled bool `json:"enabled"`; ShowDirty bool `json:"showDirty"`; ShowAheadBehind bool `json:"showAheadBehind"`; ShowFileStats bool `json:"showFileStats"`; ShowStash bool `json:"showStash"`; ShowWorktree bool `json:"showWorktree"`; ShowCheckpoints bool `json:"showCheckpoints"`; UseIcon bool `json:"useIcon"`; TimeoutMs int `json:"timeoutMs"`; CacheTTLSeconds int `json:"cacheTtlSeconds"` }
	ThresholdsConfig struct { ContextWarning float64 `json:"contextWarning"`; ContextCompactSoon float64 `json:"contextCompactSoon"`; ContextCritical float64 `json:"contextCritical"`; QuotaLowWarning float64 `json:"quotaLowWarning"`; QuotaLowCritical float64 `json:"quotaLowCritical"`; UsageWarning float64 `json:"usageWarning"`; UsageCritical float64 `json:"usageCritical"`; MediaLargeBytes int64 `json:"mediaLargeBytes"`; CostMinUSD float64 `json:"costMinUsd"` }
	CheckpointsConfig struct { AutoCheckpoint bool `json:"autoCheckpoint"`; MaxCheckpoints int `json:"maxCheckpoints"`; MaxUntrackedFileBytes int64 `json:"maxUntrackedFileBytes"` }
	DisplayConfig struct { ShowModel bool `json:"showModel"`; ModelFormat string `json:"modelFormat"`; ShowProvider bool `json:"showProvider"`; ShowPlanTier bool `json:"showPlanTier"`; ShowEffort bool `json:"showEffort"`; ShowProject bool `json:"showProject"`; ShowSessionName bool `json:"showSessionName"`; ShowLaunchDir bool `json:"showLaunchDir"`; ShowContextBar bool `json:"showContextBar"`; BarWidth int `json:"barWidth"`; BarHeight int `json:"barHeight"`; BarStyle BarStyle `json:"barStyle"`; ContextValue string `json:"contextValue"`; ShowTokenBreakdown bool `json:"showTokenBreakdown"`; ShowCompactionForecast bool `json:"showCompactionForecast"`; ShowQuota bool `json:"showQuota"`; QuotaBarEnabled bool `json:"quotaBarEnabled"`; QuotaBarWidth int `json:"quotaBarWidth"`; QuotaBarStyle BarStyle `json:"quotaBarStyle,omitempty"`; QuotaDisplay string `json:"quotaDisplay"`; ShowResetTimer bool `json:"showResetTimer"`; ShowQuotaPace bool `json:"showQuotaPace"`; ShowBankedResets bool `json:"showBankedResets"`; ShowCost bool `json:"showCost"`; ShowSpeed bool `json:"showSpeed"`; ShowSparkline bool `json:"showSparkline"`; ShowDuration bool `json:"showDuration"`; ShowConfigCounts bool `json:"showConfigCounts"`; ShowSandbox bool `json:"showSandbox"`; ShowCycleMode bool `json:"showCycleMode"`; ShowVimMode bool `json:"showVimMode"`; ShowTools bool `json:"showTools"`; ShowAgents bool `json:"showAgents"`; ShowSwarm bool `json:"showSwarm"`; ShowTodos bool `json:"showTodos"`; ShowMedia bool `json:"showMedia"`; ShowClipboard bool `json:"showClipboard"`; ShowRecentScreenshots bool `json:"showRecentScreenshots"`; ShowCheckpoints bool `json:"showCheckpoints"`; ShowStash bool `json:"showStash"`; ShowPorts bool `json:"showPorts"`; ShowPresetPill bool `json:"showPresetPill"`; ShowThemePill bool `json:"showThemePill"`; ShowToast bool `json:"showToast"`; ToastStyle string `json:"toastStyle"` }
	ColorsConfig struct { Model string `json:"model,omitempty"`; Effort string `json:"effort,omitempty"`; Project string `json:"project,omitempty"`; GitBranch string `json:"gitBranch,omitempty"`; GitDirty string `json:"gitDirty,omitempty"`; GitAdded string `json:"gitAdded,omitempty"`; GitDeleted string `json:"gitDeleted,omitempty"`; OK string `json:"ok,omitempty"`; Warning string `json:"warning,omitempty"`; CompactSoon string `json:"compactSoon,omitempty"`; Critical string `json:"critical,omitempty"`; Muted string `json:"muted,omitempty"`; Border string `json:"border,omitempty"`; Accent string `json:"accent,omitempty"`; PillBg string `json:"pillBg,omitempty"`; PillFg string `json:"pillFg,omitempty"`; HoverBg string `json:"hoverBg,omitempty"`; HoverFg string `json:"hoverFg,omitempty"`; ToolRunning string `json:"toolRunning,omitempty"`; ToolDone string `json:"toolDone,omitempty"`; ToolError string `json:"toolError,omitempty"`; Agent string `json:"agent,omitempty"`; Media string `json:"media,omitempty"`; Stash string `json:"stash,omitempty"` }
	IconsConfig struct { Model string `json:"model,omitempty"`; Project string `json:"project,omitempty"`; Git string `json:"git,omitempty"`; Worktree string `json:"worktree,omitempty"`; Context string `json:"context,omitempty"`; Quota string `json:"quota,omitempty"`; Speed string `json:"speed,omitempty"`; Cost string `json:"cost,omitempty"`; Timer string `json:"timer,omitempty"`; Sandbox string `json:"sandbox,omitempty"`; ToolRunning string `json:"toolRunning,omitempty"`; ToolDone string `json:"toolDone,omitempty"`; ToolError string `json:"toolError,omitempty"`; Agent string `json:"agent,omitempty"`; Swarm string `json:"swarm,omitempty"`; StepActive string `json:"stepActive,omitempty"`; StepDone string `json:"stepDone,omitempty"`; Media string `json:"media,omitempty"`; Clipboard string `json:"clipboard,omitempty"`; Screenshot string `json:"screenshot,omitempty"`; Checkpoint string `json:"checkpoint,omitempty"`; Stash string `json:"stash,omitempty"`; Port string `json:"port,omitempty"`; Preset string `json:"preset,omitempty"`; Theme string `json:"theme,omitempty"`; Dashboard string `json:"dashboard,omitempty"`; Warning string `json:"warning,omitempty"`; CompactBolt string `json:"compactBolt,omitempty"`; Ahead string `json:"ahead,omitempty"`; Behind string `json:"behind,omitempty"`; Reset string `json:"reset,omitempty"`; PaceSafe string `json:"paceSafe,omitempty"`; PaceFast string `json:"paceFast,omitempty"` }
	StatusLineModelInfo struct { ID string `json:"id"`; DisplayName string `json:"display_name"`; Effort string `json:"effort,omitempty"` }
	StatusLineWorkspace struct { CurrentDir string `json:"current_dir"`; ProjectDir string `json:"project_dir"` }
	StatusLineCurrentUsage struct { InputTokens int `json:"input_tokens"`; OutputTokens int `json:"output_tokens"`; CacheCreationInputTokens int `json:"cache_creation_input_tokens"`; CacheReadInputTokens int `json:"cache_read_input_tokens"` }
	StatusLineContext struct { TotalInputTokens int `json:"total_input_tokens"`; TotalOutputTokens int `json:"total_output_tokens"`; ContextWindowSize int `json:"context_window_size"`; UsedPercentage *float64 `json:"used_percentage,omitempty"`; RemainingPercentage *float64 `json:"remaining_percentage,omitempty"`; CurrentUsage *StatusLineCurrentUsage `json:"current_usage,omitempty"` }
	StatusLineQuotaBucket struct { RemainingFraction *float32 `json:"remaining_fraction,omitempty"`; RemainingAmount *int64 `json:"remaining_amount,omitempty"`; ResetTime *time.Time `json:"reset_time,omitempty"`; ResetInSeconds *int64 `json:"reset_in_seconds,omitempty"`; Disabled bool `json:"disabled,omitempty"` }
	StatusLineBankedResets struct { TotalRemaining int `json:"total_remaining"`; ClaimableCount int `json:"claimable_count"`; SoonestExpireTime *time.Time `json:"soonest_expire_time,omitempty"` }
	StatusLineVCS struct { Type string `json:"type"`; Branch string `json:"branch,omitempty"`; Client string `json:"client,omitempty"`; Dirty bool `json:"dirty,omitempty"` }
	StatusLineSandbox struct { Enabled bool `json:"enabled"`; AllowNetwork bool `json:"allow_network,omitempty"` }
	StatusLineSubagent struct { Name string `json:"name"`; Role string `json:"role,omitempty"`; Model string `json:"model,omitempty"`; Status string `json:"status"` }
	StatusLineBattle struct { Status string `json:"status"`; FocusedArm int `json:"focused_arm"` }
	StatusLineVim struct { Mode string `json:"mode"` }
	StatusLineCost struct { TotalUSD float64 `json:"total_usd"`; SubagentUSD float64 `json:"subagent_usd"`; Estimated bool `json:"estimated"` }
	StatusLineAgent struct { Name string `json:"name"` }
	StatusLineData struct { CWD string `json:"cwd"`; SessionID string `json:"session_id"`; ConversationID string `json:"conversation_id"`; ConversationTitle string `json:"conversation_title,omitempty"`; TranscriptPath string `json:"transcript_path,omitempty"`; Model *StatusLineModelInfo `json:"model,omitempty"`; Workspace *StatusLineWorkspace `json:"workspace,omitempty"`; Version string `json:"version,omitempty"`; ContextWindow *StatusLineContext `json:"context_window,omitempty"`; Exceeds200kTokens *bool `json:"exceeds_200k_tokens,omitempty"`; Agent *StatusLineAgent `json:"agent,omitempty"`; Product string `json:"product,omitempty"`; Quota map[string]StatusLineQuotaBucket `json:"quota,omitempty"`; BankedResets *StatusLineBankedResets `json:"banked_resets,omitempty"`; AgentState string `json:"agent_state,omitempty"`; VCS *StatusLineVCS `json:"vcs,omitempty"`; CycleMode string `json:"cycle_mode,omitempty"`; Sandbox *StatusLineSandbox `json:"sandbox,omitempty"`; Subagents []StatusLineSubagent `json:"subagents,omitempty"`; ArtifactCount int `json:"artifact_count,omitempty"`; PlanTier string `json:"plan_tier,omitempty"`; Email string `json:"email,omitempty"`; PendingInputCount int `json:"pending_input_count,omitempty"`; ToolConfirmationPending bool `json:"tool_confirmation_pending,omitempty"`; TaskCount int `json:"task_count,omitempty"`; TerminalWidth int `json:"terminal_width,omitempty"`; Battle *StatusLineBattle `json:"battle,omitempty"`; Vim *StatusLineVim `json:"vim,omitempty"`; Cost *StatusLineCost `json:"cost,omitempty"` }
	HookToolCall struct { ID string `json:"id,omitempty"`; Name string `json:"name,omitempty"`; Args map[string]any `json:"args,omitempty"` }
	HookInjectedStep struct { SystemMessage *HookSystemMessage `json:"systemMessage,omitempty"` }
	HookSystemMessage struct { SystemMessage string `json:"systemMessage"`; Metadata map[string]string `json:"metadata,omitempty"` }
	HookOutput struct { Decision string `json:"decision,omitempty"`; Overwrite map[string]any `json:"overwrite,omitempty"`; OverwriteResult string `json:"overwriteResult,omitempty"`; PermissionOverrides []any `json:"permissionOverrides,omitempty"`; TerminationBehavior string `json:"terminationBehavior,omitempty"`; InjectSteps []HookInjectedStep `json:"injectSteps,omitempty"` }
	HookInput struct { ConversationID string `json:"conversationId,omitempty"`; RootConversationID string `json:"rootConversationId,omitempty"`; ParentConversationID string `json:"parentConversationId,omitempty"`; WorkspacePaths []string `json:"workspacePaths,omitempty"`; TranscriptPath string `json:"transcriptPath,omitempty"`; ArtifactDirectoryPath string `json:"artifactDirectoryPath,omitempty"`; ExecutionID string `json:"executionId,omitempty"`; ModelName string `json:"modelName,omitempty"`; IsBattleMode bool `json:"isBattleMode,omitempty"`; LastUserInput string `json:"lastUserInput,omitempty"`; AgentName string `json:"agentName,omitempty"`; CallerContext string `json:"callerContext,omitempty"`; HookEventName string `json:"hookEventName,omitempty"`; CWD string `json:"cwd,omitempty"`; TrajectorySource string `json:"trajectorySource,omitempty"`; ToolCall *HookToolCall `json:"toolCall,omitempty"`; StepIdx int `json:"stepIdx,omitempty"`; InvokedBy string `json:"invokedBy,omitempty"`; Result string `json:"result,omitempty"`; Error string `json:"error,omitempty"`; InvocationNum int `json:"invocationNum,omitempty"`; InitialNumSteps int `json:"initialNumSteps,omitempty"`; ModelOutput string `json:"modelOutput,omitempty"`; ModelThinking string `json:"modelThinking,omitempty"`; ExecutionNum int `json:"executionNum,omitempty"`; TerminationReason string `json:"terminationReason,omitempty"`; FullyIdle bool `json:"fullyIdle,omitempty"`; FinalModelOutput string `json:"finalModelOutput,omitempty"`; ContinuationActive bool `json:"continuationActive,omitempty"` }
	TranscriptToolCall struct { Name string `json:"name"`; Args map[string]any `json:"args,omitempty"` }
	TranscriptMedia struct { MimeType string `json:"mime_type,omitempty"`; URI string `json:"uri,omitempty"` }
	TranscriptStepLine struct { StepIndex *uint32 `json:"step_index,omitempty"`; Source string `json:"source,omitempty"`; Type string `json:"type,omitempty"`; Status string `json:"status,omitempty"`; ExitCode *int32 `json:"exit_code,omitempty"`; Error string `json:"error,omitempty"`; ErrorCode uint32 `json:"error_code,omitempty"`; CreatedAt string `json:"created_at,omitempty"`; Model string `json:"model,omitempty"`; InputTokens *uint64 `json:"input_tokens,omitempty"`; CacheReadTokens *uint64 `json:"cache_read_tokens,omitempty"`; OutputTokens *uint64 `json:"output_tokens,omitempty"`; Content string `json:"content,omitempty"`; Thinking string `json:"thinking,omitempty"`; ToolCalls []TranscriptToolCall `json:"tool_calls,omitempty"`; Media []TranscriptMedia `json:"media,omitempty"`; TruncatedFields []string `json:"truncated_fields,omitempty"` }
	SwarmMemberEntry struct { ConversationID string `json:"conversation_id,omitempty"`; Role string `json:"role,omitempty"`; AddedBy string `json:"added_by,omitempty"`; DesiredState string `json:"desired_state,omitempty"`; DesiredModel string `json:"desired_model,omitempty"`; AppliedModel string `json:"applied_model,omitempty"`; WorkspaceMode string `json:"workspace_mode,omitempty"`; WakeMode string `json:"wake_mode,omitempty"`; WaitSince int `json:"wait_since,omitempty"`; LastReadSeq int `json:"last_read_seq,omitempty"` }
	SwarmRosterFile struct { Title string `json:"title,omitempty"`; Members map[string]SwarmMemberEntry `json:"members,omitempty"`; Channels map[string]any `json:"channels,omitempty"` }
	SwarmBoardLine struct { Seq int `json:"seq"`; Agent string `json:"agent"`; Text string `json:"text"`; Time string `json:"time,omitempty"`; Kind string `json:"kind,omitempty"`; Channel string `json:"channel,omitempty"`; RequestID string `json:"request_id,omitempty"` }
	SwarmPlanFile struct { Goal struct { Title string `json:"title,omitempty"`; Line string `json:"line,omitempty"` } `json:"goal"`; Tasks map[string]string `json:"tasks,omitempty"`; Threads []struct { ID string `json:"id,omitempty"`; Title string `json:"title,omitempty"`; Goal string `json:"goal,omitempty"`; Tasks []string `json:"tasks,omitempty"` } `json:"threads,omitempty"` }
	envPathState struct { raw [7]string; home, appData, gemini, data, plugin, primaryCfg, hudCfg, envCfg string }
)
const (
	DrawerNone, DrawerQuota, DrawerContext, DrawerMedia, DrawerGit, DrawerAgents, DrawerTools, DrawerTheme, DrawerCheckpoints DrawerKind = "none", "quota", "context", "media", "git", "agents", "tools", "theme", "checkpoints"
	PresetZen, PresetCompact, PresetStandard, PresetFull Preset = "zen", "compact", "standard", "full"
	LineLayoutExpanded, LineLayoutCompact LineLayout = "expanded", "compact"
	LineWrapFold, LineWrapShed, LineWrapHybrid LineWrap = "fold", "shed", "hybrid"
	IconModeUnicode, IconModeNerdFont, IconModeASCII IconMode = "unicode", "nerdfont", "ascii"
	BarStyleSmooth, BarStyleBlock, BarStyleShaded, BarStyleParallelogram, BarStylePill, BarStylePipe, BarStyleSegmented, BarStyleDiamond, BarStyleDot, BarStyleStar, BarStyleThin, BarStyleBraille, BarStyleASCII BarStyle = "smooth", "block", "shaded", "parallelogram", "pill", "pipe", "segmented", "diamond", "dot", "star", "thin", "braille", "ascii"
	ElementModel, ElementProject, ElementGit, ElementContext, ElementQuota, ElementSpeed, ElementEnvironment, ElementTools, ElementAgents, ElementTodos, ElementMedia, ElementStash, ElementPorts, ElementControls = "model", "project", "git", "context", "quota", "speed", "environment", "tools", "agents", "todos", "media", "stash", "ports", "controls"
	PluginName, ActionScheme, MaxStdinBytes, MaxJSONFileBytes = "antigravity-hud", "agy-hud", 4 << 20, 16 << 20
	AgentStateAuthenticating, AgentStateInitializing, AgentStateIdle, AgentStateWorking, AgentStateToolUse, AgentStateReviewing, AgentStateMerging, AgentStateError = "authenticating", "initializing", "idle", "working", "tool_use", "reviewing", "merging", "error"
	CycleModeDefault, CycleModeAuto, CycleModeAcceptEdits, CycleModePlan = "", "auto", "accept-edits", "plan"
	HookSessionStart, HookPreInvocation, HookPostInvocation, HookPreToolUse, HookPostToolUse, HookStop, HookUserPromptSubmit = "SessionStart", "PreInvocation", "PostInvocation", "PreToolUse", "PostToolUse", "Stop", "UserPromptSubmit"
)
var (
	Version          = "0.10.15"
	AllDrawerKinds   = []DrawerKind{DrawerQuota, DrawerContext, DrawerMedia, DrawerGit, DrawerAgents, DrawerTools, DrawerCheckpoints, DrawerTheme}
	PresetCycleOrder = []Preset{PresetCompact, PresetStandard, PresetFull}
	BuiltInThemes    = []string{"antigravity", "grok-neon", "catppuccin", "tokyo-night", "nord", "gruvbox", "zen-mono", "light"}
	BuiltInLanguages = []string{"en", "zh-CN", "zh-TW", "ja", "ko", "ru", "fr", "de"}
	BuiltInBarStyles = []BarStyle{BarStyleSmooth, BarStyleBlock, BarStyleShaded, BarStyleParallelogram, BarStylePill, BarStylePipe, BarStyleSegmented, BarStyleDiamond, BarStyleDot, BarStyleStar, BarStyleThin, BarStyleBraille, BarStyleASCII}
	defaultOrder     = []string{ElementModel, ElementProject, ElementGit, ElementContext, ElementQuota, ElementSpeed, ElementEnvironment, ElementTools, ElementAgents, ElementTodos, ElementMedia, ElementStash, ElementPorts, ElementControls}
	defaultCfg       = Config{Preset: PresetStandard, LineLayout: LineLayoutExpanded, LineWrap: LineWrapHybrid, Separator: " │ ", PathLevels: 2, IconMode: IconModeUnicode, PreferredEditor: "auto", Theme: "antigravity", Language: "en", Git: GitConfig{Enabled: true, ShowDirty: true, ShowAheadBehind: true, ShowFileStats: true, ShowWorktree: true, ShowCheckpoints: true, UseIcon: true, TimeoutMs: 150, CacheTTLSeconds: 2}, Display: DisplayConfig{ShowModel: true, ModelFormat: "compact", ShowPlanTier: true, ShowEffort: true, ShowProject: true, ShowLaunchDir: true, ShowContextBar: true, BarWidth: 8, BarHeight: 1, BarStyle: BarStyleSmooth, ContextValue: "both", ShowCompactionForecast: true, ShowQuota: true, QuotaBarEnabled: true, QuotaBarWidth: 5, QuotaDisplay: "summary", ShowResetTimer: true, ShowQuotaPace: true, ShowBankedResets: true, ShowCost: true, ShowSpeed: true, ShowSparkline: true, ShowDuration: true, ShowCycleMode: true, ShowVimMode: true, ShowTools: true, ShowAgents: true, ShowSwarm: true, ShowTodos: true, ShowMedia: true, ShowCheckpoints: true, ShowStash: true, ShowPorts: true, ShowPresetPill: true, ShowToast: true, ToastStyle: "bubble"}, Thresholds: ThresholdsConfig{ContextWarning: 60, ContextCompactSoon: 80, ContextCritical: 90, QuotaLowWarning: 30, QuotaLowCritical: 10, UsageWarning: 70, UsageCritical: 90, MediaLargeBytes: 1 << 20, CostMinUSD: 0.005}, Checkpoints: CheckpointsConfig{AutoCheckpoint: true, MaxCheckpoints: 25, MaxUntrackedFileBytes: 1 << 20}}
	langAliases      = map[string]string{"en": "en", "en-us": "en", "en-gb": "en", "english": "en", "zh": "zh-CN", "zh-cn": "zh-CN", "zh-hans": "zh-CN", "zh-hans-cn": "zh-CN", "cn": "zh-CN", "zh-sg": "zh-CN", "zh-hans-sg": "zh-CN", "chs": "zh-CN", "zh-tw": "zh-TW", "zh-hant": "zh-TW", "zh-hant-tw": "zh-TW", "tw": "zh-TW", "hk": "zh-TW", "zh-hk": "zh-TW", "zh-hant-hk": "zh-TW", "zh-mo": "zh-TW", "cht": "zh-TW", "ja": "ja", "jp": "ja", "ja-jp": "ja", "japanese": "ja", "ko": "ko", "kr": "ko", "ko-kr": "ko", "korean": "ko", "ru": "ru", "ru-ru": "ru", "russian": "ru", "fr": "fr", "fr-fr": "fr", "fr-ca": "fr", "french": "fr", "de": "de", "de-de": "de", "de-at": "de", "de-ch": "de", "german": "de"}
	safeIDByte       [256]bool
	pathCache        atomic.Pointer[envPathState]
)
func init() { for _, r := range [][2]byte{{'a', 'z'}, {'A', 'Z'}, {'0', '9'}} { for c := r[0]; c <= r[1]; c++ { safeIDByte[c] = true } }; safeIDByte['-'], safeIDByte['_'], safeIDByte['.'] = true, true, true }
func (d DrawerKind) IsValid() bool      { return d == DrawerNone || slices.Contains(AllDrawerKinds, d) }
func (r Rect) Contains(x, y int) bool   { return r.W > 0 && r.H > 0 && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }
func DefaultElementOrder() []string     { return slices.Clone(defaultOrder) }
func DefaultConfig() Config             { c := defaultCfg; c.ElementOrder = DefaultElementOrder(); return c }
func PresetConfig(p Preset) Config      { return ApplyPreset(DefaultConfig(), p) }
func NormalizePreset(raw string) Preset { switch strings.ToLower(strings.TrimSpace(raw)) { case "zen", "minimal": return PresetZen; case "compact": return PresetCompact; case "full": return PresetFull; default: return PresetStandard } }
func NextPreset(cur Preset) Preset      { switch NormalizePreset(string(cur)) { case PresetCompact: return PresetStandard; case PresetStandard: return PresetFull; case PresetFull: return PresetCompact; default: return PresetStandard } }
func NextTheme(cur string) string       { if i := slices.Index(BuiltInThemes, strings.ToLower(strings.TrimSpace(cur))); i >= 0 { return BuiltInThemes[(i+1)%len(BuiltInThemes)] }; return BuiltInThemes[0] }
func NextLanguage(cur string) string    { if i := slices.Index(BuiltInLanguages, NormalizeLanguage(cur)); i >= 0 { return BuiltInLanguages[(i+1)%len(BuiltInLanguages)] }; return BuiltInLanguages[0] }
func NormalizeLanguage(raw string) string {
	for len(raw) > 0 && raw[0] <= ' ' { raw = raw[1:] }; for len(raw) > 0 && raw[len(raw)-1] <= ' ' { raw = raw[:len(raw)-1] }
	switch raw { case "", "en": return "en"; case "zh-CN", "zh-TW", "ja", "ko", "ru", "fr", "de": return raw }
	var buf [32]byte; if len(raw) > len(buf) { return "en" }
	for i := 0; i < len(raw); i++ { c := raw[i]; if c >= 'A' && c <= 'Z' { c += 'a' - 'A' } else if c == '_' { c = '-' }; buf[i] = c }
	b := buf[:len(raw)]; if dot := bytes.IndexByte(b, '.'); dot >= 0 { if suf := b[dot+1:]; bytes.Equal(suf, []byte("utf-8")) || bytes.Equal(suf, []byte("utf8")) { b = b[:dot] } }
	if code, ok := langAliases[string(b)]; ok { return code }; return "en"
}
func NormalizeBarStyle(raw string) (BarStyle, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "smooth": return BarStyleSmooth, true
	case "block": return BarStyleBlock, true
	case "shaded", "shade": return BarStyleShaded, true
	case "parallelogram", "slant": return BarStyleParallelogram, true
	case "pill", "capsule": return BarStylePill, true
	case "pipe", "vertical": return BarStylePipe, true
	case "segmented", "segment": return BarStyleSegmented, true
	case "diamond": return BarStyleDiamond, true
	case "dot", "dots": return BarStyleDot, true
	case "star", "spark": return BarStyleStar, true
	case "thin", "slim": return BarStyleThin, true
	case "braille": return BarStyleBraille, true
	case "ascii": return BarStyleASCII, true
	}
	return "", false
}
func IsValidBarStyle(b BarStyle) bool { return slices.Contains(BuiltInBarStyles, b) }
func ApplyPreset(cfg Config, preset Preset) Config {
	p := NormalizePreset(string(preset)); cfg.Preset, cfg.Language = p, NormalizeLanguage(cfg.Language)
	barH := cfg.Display.BarHeight; if barH < 1 || barH > 3 { barH = 1 }
	qbw := cfg.Display.QuotaBarWidth; if qbw <= 0 || qbw > 40 { qbw = 5 }
	qd := strings.TrimSpace(cfg.Display.QuotaDisplay); if qd == "" { qd = "summary" }
	ts := strings.TrimSpace(cfg.Display.ToastStyle); if ts == "" { ts = "bubble" }
	switch p {
	case PresetZen:
		cfg.LineLayout, cfg.PathLevels, cfg.Git.ShowAheadBehind, cfg.Git.ShowFileStats, cfg.Git.ShowStash, cfg.Git.ShowCheckpoints = LineLayoutCompact, 1, false, false, false, false
		d := &cfg.Display; d.ModelFormat, d.BarWidth, d.BarHeight, d.QuotaBarWidth, d.QuotaDisplay, d.ToastStyle, d.ContextValue = "short", 6, barH, qbw, qd, ts, "percent"
		d.ShowPlanTier, d.ShowProject, d.ShowSessionName, d.ShowTokenBreakdown, d.ShowCompactionForecast, d.ShowQuota, d.QuotaBarEnabled, d.ShowResetTimer, d.ShowQuotaPace, d.ShowBankedResets, d.ShowCost, d.ShowSpeed, d.ShowSparkline, d.ShowDuration, d.ShowConfigCounts, d.ShowSandbox, d.ShowTodos, d.ShowClipboard, d.ShowRecentScreenshots, d.ShowCheckpoints, d.ShowPorts, d.ShowThemePill = false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false
	case PresetCompact:
		cfg.LineLayout, cfg.PathLevels, cfg.Git.ShowAheadBehind, cfg.Git.ShowFileStats, cfg.Git.ShowStash = LineLayoutCompact, 1, true, true, false
		d := &cfg.Display; d.ModelFormat, d.BarWidth, d.BarHeight, d.QuotaBarWidth, d.QuotaDisplay, d.ToastStyle, d.ContextValue, d.ShowProject, d.ShowQuota, d.ShowCost = "compact", 6, barH, qbw, qd, ts, "percent", true, true, true
		d.ShowPlanTier, d.ShowTokenBreakdown, d.ShowCompactionForecast, d.QuotaBarEnabled, d.ShowResetTimer, d.ShowSpeed, d.ShowSparkline, d.ShowDuration, d.ShowConfigCounts, d.ShowSandbox, d.ShowClipboard, d.ShowRecentScreenshots, d.ShowThemePill = false, false, false, false, false, false, false, false, false, false, false, false, false
	case PresetStandard:
		std := DefaultConfig(); std.Theme, std.Language, std.Colors, std.Icons, std.IconMode, std.OSC8Links, std.OSC8Actions, std.PreferredEditor, std.Thresholds, std.Checkpoints = cfg.Theme, cfg.Language, cfg.Colors, cfg.Icons, cfg.IconMode, cfg.OSC8Links, cfg.OSC8Actions, cfg.PreferredEditor, cfg.Thresholds, cfg.Checkpoints
		if IsValidBarStyle(cfg.Display.BarStyle) { std.Display.BarStyle = cfg.Display.BarStyle }
		std.Display.BarHeight, std.Display.QuotaBarStyle, std.Display.QuotaDisplay, std.Display.ShowToast, std.Display.ToastStyle = barH, cfg.Display.QuotaBarStyle, qd, cfg.Display.ShowToast, ts
		if len(cfg.ElementOrder) > 0 { std.ElementOrder = slices.Clone(cfg.ElementOrder) }; if len(cfg.Lines) > 0 { std.Lines = slices.Clone(cfg.Lines) }; return std
	case PresetFull:
		cfg.LineLayout, cfg.PathLevels, cfg.Git.ShowDirty, cfg.Git.ShowAheadBehind, cfg.Git.ShowFileStats, cfg.Git.ShowStash, cfg.Git.ShowWorktree, cfg.Git.ShowCheckpoints = LineLayoutExpanded, 3, true, true, true, true, true, true
		cfg.Display = DisplayConfig{ShowModel: true, ModelFormat: "full", ShowProvider: true, ShowPlanTier: true, ShowEffort: true, ShowProject: true, ShowSessionName: true, ShowLaunchDir: true, ShowContextBar: true, BarWidth: 10, BarHeight: barH, BarStyle: cfg.Display.BarStyle, ContextValue: "both", ShowTokenBreakdown: true, ShowCompactionForecast: true, ShowQuota: true, QuotaBarEnabled: true, QuotaBarWidth: qbw, QuotaBarStyle: cfg.Display.QuotaBarStyle, QuotaDisplay: qd, ShowResetTimer: true, ShowQuotaPace: true, ShowBankedResets: true, ShowCost: true, ShowSpeed: true, ShowSparkline: true, ShowDuration: true, ShowConfigCounts: true, ShowSandbox: true, ShowCycleMode: true, ShowVimMode: true, ShowTools: true, ShowAgents: true, ShowSwarm: true, ShowTodos: true, ShowMedia: true, ShowCheckpoints: true, ShowStash: true, ShowPorts: true, ShowPresetPill: true, ShowThemePill: true, ShowToast: cfg.Display.ShowToast, ToastStyle: ts}
	}
	return cfg
}
func envPaths() *envPathState {
	raw := [7]string{os.Getenv("HOME"), os.Getenv("ANTIGRAVITY_APP_DATA_DIR"), os.Getenv("AGY_GEMINI_CONFIG_DIR"), os.Getenv("AGY_HUD_DATA_DIR"), os.Getenv("PLUGIN_DATA"), os.Getenv("AGY_HUD_CONFIG"), os.Getenv("PLUGIN_ROOT")}
	if c := pathCache.Load(); c != nil && c.raw == raw { return c }
	s := &envPathState{raw: raw}
	if h := strings.TrimSpace(raw[0]); h != "" { s.home = filepath.Clean(h) } else if h, err := os.UserHomeDir(); err == nil && strings.TrimSpace(h) != "" { s.home = filepath.Clean(h) } else { s.home = "." }
	exp := func(v string) string { v = strings.TrimSpace(v); if v == "~" { return s.home }; if strings.HasPrefix(v, "~/") || strings.HasPrefix(v, `~\`) { return filepath.Join(s.home, v[2:]) }; return v }
	cleanOr := func(v, def string) string { if t := exp(v); t != "" { return filepath.Clean(t) }; return def }
	s.appData, s.gemini = cleanOr(raw[1], filepath.Join(s.home, ".gemini", "antigravity-cli")), cleanOr(raw[2], filepath.Join(s.home, ".gemini", "config"))
	s.plugin = cleanOr(raw[6], filepath.Join(s.gemini, "plugins", PluginName))
	if d := exp(raw[3]); d != "" { s.data = filepath.Clean(d) } else if d := exp(raw[4]); d != "" { s.data = filepath.Clean(d) } else { cfgData, appPlug := filepath.Join(s.gemini, "plugin_data", PluginName), filepath.Join(s.appData, "plugin_data", PluginName); if (strings.TrimSpace(raw[2]) == "" || strings.TrimSpace(raw[1]) != "") && func() bool { fi, err := os.Stat(appPlug); return err == nil && fi.IsDir() }() { s.data = appPlug } else { s.data = cfgData } }
	s.primaryCfg, s.hudCfg = filepath.Join(s.data, "config.json"), filepath.Join(s.appData, "hud", "config.json")
	if e := exp(raw[5]); e != "" { s.envCfg = filepath.Clean(e) }; pathCache.Store(s); return s
}
func HomeDir() string                          { return envPaths().home }
func AppDataDir() string                       { return envPaths().appData }
func GeminiConfigDir() string                  { return envPaths().gemini }
func SettingsJSONPath() string                 { return filepath.Join(AppDataDir(), "settings.json") }
func PluginInstallDir() string                 { return envPaths().plugin }
func DataDir() string                          { return envPaths().data }
func PrimaryUserConfigPath() string            { e := envPaths(); if e.envCfg != "" { return e.envCfg }; return e.primaryCfg }
func SecondaryUserConfigPath() string          { return envPaths().hudCfg }
func BrainRootDir() string                     { return filepath.Join(AppDataDir(), "brain") }
func BrainDir(convID string) string            { return filepath.Join(BrainRootDir(), SanitizeID(convID)) }
func TranscriptPath(convID string) string      { return filepath.Join(BrainDir(convID), ".system_generated", "logs", "transcript.jsonl") }
func SwarmDir(convID string) string            { return filepath.Join(BrainDir(convID), ".system_generated", "swarm") }
func CacheDir() string                         { return filepath.Join(DataDir(), "cache") }
func TranscriptCachePath(convID string) string { return filepath.Join(CacheDir(), "transcript-"+SanitizeID(convID)+".json") }
func GitCachePath(repoKey string) string       { return filepath.Join(CacheDir(), "git-"+SanitizeID(repoKey)+".json") }
func ClipboardCachePath() string               { return filepath.Join(CacheDir(), "clipboard.json") }
func UpdateCheckCachePath() string             { return filepath.Join(CacheDir(), "update-check.json") }
func PtyHitmapPath(wrapID string) string       { if strings.TrimSpace(wrapID) == "" { wrapID = "default" }; return filepath.Join(CacheDir(), "pty-hitmap-"+SanitizeID(wrapID)+".json") }
func SessionStateDir() string                  { return filepath.Join(DataDir(), "state") }
func SessionStatePath(convID string) string    { return filepath.Join(SessionStateDir(), SanitizeID(convID)+".json") }
func SnapshotCachePath(convID string) string   { return filepath.Join(SessionStateDir(), "snapshot-"+SanitizeID(convID)+".json") }
func LatestSessionPointerPath() string         { return filepath.Join(SessionStateDir(), "latest.json") }
func WrapSessionPointerPath(id string) string  { return filepath.Join(SessionStateDir(), "wrap-"+SanitizeID(id)+".json") }
func StagedMediaDir(convID string) string      { return filepath.Join(DataDir(), "staged", SanitizeID(convID)) }
func StagedManifestPath(convID string) string  { return filepath.Join(StagedMediaDir(convID), "staged.json") }
func SubmittedMediaArchiveDir() string         { return filepath.Join(CacheDir(), "submitted-media") }
func CheckpointsDir(convID string) string      { return filepath.Join(DataDir(), "checkpoints", SanitizeID(convID)) }
func CheckpointsLogPath(convID string) string  { return filepath.Join(CheckpointsDir(convID), "checkpoints.jsonl") }
func StashesDir() string                       { return filepath.Join(DataDir(), "stashes") }
func StashesIndexPath() string                 { return filepath.Join(StashesDir(), "stashes.json") }
func LogsDir() string                          { return filepath.Join(DataDir(), "logs") }
func PluginLogPath() string                    { return filepath.Join(LogsDir(), PluginName+".log") }
func ExpandHome(p string) string               { p = strings.TrimSpace(p); if p == "~" { return HomeDir() }; if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) { return filepath.Join(HomeDir(), p[2:]) }; return p }
func IsEphemeralSessionID(id string) bool      { t := strings.TrimSpace(id); return t == "" || t == "default" || strings.HasPrefix(t, "pending-") }
func ConfigPaths(projectDir ...string) []string {
	e, out := envPaths(), make([]string, 0, 5); add := func(p string) { if p != "" && !slices.Contains(out, p) { out = append(out, p) } }
	add(e.primaryCfg); add(e.hudCfg)
	if len(projectDir) > 0 { if proj := strings.TrimSpace(projectDir[0]); proj != "" { if len(proj) > 1 && proj[0] == '/' && proj[len(proj)-1] != '/' && !strings.Contains(proj, "..") && !strings.Contains(proj, "//") && !strings.ContainsRune(proj, '\\') { add(proj + "/.agents/antigravity-hud.json"); add(proj + "/.antigravity-hud.json") } else { cp := filepath.Clean(ExpandHome(proj)); add(filepath.Join(cp, ".agents", "antigravity-hud.json")); add(filepath.Join(cp, ".antigravity-hud.json")) } } }
	add(e.envCfg); return out
}
func SanitizeID(id string) string {
	for len(id) > 0 && id[0] <= ' ' { id = id[1:] }; for len(id) > 0 && id[len(id)-1] <= ' ' { id = id[:len(id)-1] }; if id == "" { return "default" }
	clean := id[0] != '.' && id[len(id)-1] != '.'; for i := 0; clean && i < len(id); i++ { if !safeIDByte[id[i]] || (id[i] == '.' && i > 0 && id[i-1] == '.') { clean = false } }
	if clean { if len(id) > 128 { return id[:128] }; return id }
	id = strings.TrimSpace(id); b := make([]byte, len(id)); for i := 0; i < len(id); i++ { if safeIDByte[id[i]] { b[i] = id[i] } else { b[i] = '_' } }
	out := strings.Trim(string(b), "."); if out == "" || strings.Contains(out, "..") { out = strings.Trim(strings.ReplaceAll(out, "..", "_"), "._") }
	if out == "" { return "default" }; if len(out) > 128 { return out[:128] }; return out
}
func (s *StatusLineData) EffectiveSessionID() string  { if s == nil { return "" }; if id := strings.TrimSpace(s.ConversationID); id != "" { return id }; return strings.TrimSpace(s.SessionID) }
func (s *StatusLineData) EffectiveProjectDir() string { if s == nil { return "" }; if s.Workspace != nil { if d := strings.TrimSpace(s.Workspace.ProjectDir); d != "" { return d }; if d := strings.TrimSpace(s.Workspace.CurrentDir); d != "" { return d } }; return strings.TrimSpace(s.CWD) }
func (s *StatusLineData) EffectiveCurrentDir() string { if s == nil { return "" }; if s.Workspace != nil { if d := strings.TrimSpace(s.Workspace.CurrentDir); d != "" { return d } }; if d := strings.TrimSpace(s.CWD); d != "" { return d }; if s.Workspace != nil { return strings.TrimSpace(s.Workspace.ProjectDir) }; return "" }
func (s *StatusLineData) IsActiveTurn() bool          { return s != nil && (s.AgentState == AgentStateWorking || s.AgentState == AgentStateToolUse || s.AgentState == AgentStateReviewing || s.AgentState == AgentStateMerging || s.AgentState == AgentStateInitializing) }
func (h *HookInput) EffectiveConversationID() string  { if h == nil { return "" }; if id := strings.TrimSpace(h.ConversationID); id != "" { return id }; return strings.TrimSpace(h.RootConversationID) }
func (h *HookInput) EffectiveProjectDir() string      { if h == nil { return "" }; for _, p := range h.WorkspacePaths { if t := strings.TrimSpace(p); t != "" { return t } }; return strings.TrimSpace(h.CWD) }
func ParseStatusLineStdin(r io.Reader) (*StatusLineData, error) { return parseStdin[StatusLineData](r) }
func ParseHookStdin(r io.Reader) (*HookInput, error)            { return parseStdin[HookInput](r) }
func NewEmptyHookOutput() HookOutput                            { return HookOutput{} }
func NewAllowHookOutput() HookOutput                            { return HookOutput{Decision: "allow"} }
func NewStopHookOutput() HookOutput                             { return HookOutput{Decision: "stop"} }
func NewUserMarkdownHookOutput(md, prompt string) HookOutput    { var m map[string]string; if md != "" { m = map[string]string{"user_markdown": md} }; return HookOutput{InjectSteps: []HookInjectedStep{{SystemMessage: &HookSystemMessage{SystemMessage: prompt, Metadata: m}}}} }
func parseStdin[T any](r io.Reader) (*T, error) {
	var v T; if r == nil { return &v, nil }; raw, err := io.ReadAll(io.LimitReader(r, MaxStdinBytes)); if err != nil { return &v, err }
	if t := bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF}); len(t) == 0 { return &v, nil } else if err := json.Unmarshal(t, &v); err != nil { return new(T), err }; return &v, nil
}
func WriteBytesAtomic(path string, data []byte, perm os.FileMode) error {
	if path == "" { return errors.New("core: empty target path") }; if perm == 0 { perm = 0o600 }
	dir := filepath.Dir(path); if err := os.MkdirAll(dir, 0o700); err != nil { return err }
	tmp, err := os.CreateTemp(dir, ".agy-hud-tmp-*"); if err != nil { return err }
	tmpName, ok := tmp.Name(), false; defer func() { if !ok { _ = os.Remove(tmpName) } }()
	if err = tmp.Chmod(perm); err != nil { _ = tmp.Close(); return err }; if _, err = tmp.Write(data); err != nil { _ = tmp.Close(); return err }
	if err = tmp.Close(); err != nil { return err }
	for attempt := 0; ; attempt++ {
		if err = os.Rename(tmpName, path); err == nil { break }
		if runtime.GOOS != "windows" || attempt >= 8 { return err }
		time.Sleep(10 * time.Millisecond)
	}
	ok = true; return nil
}
func WriteJSONAtomic(path string, v any) error        { b, err := json.MarshalIndent(v, "", "  "); if err != nil { return err }; return WriteBytesAtomic(path, append(b, '\n'), 0o600) }
func WriteJSONCompactAtomic(path string, v any) error { b, err := json.Marshal(v); if err != nil { return err }; return WriteBytesAtomic(path, append(b, '\n'), 0o600) }
func AppendJSONL(path string, v any) error {
	if path == "" { return errors.New("core: empty target path") }; line, err := json.Marshal(v); if err != nil { return err }
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil { return err }; f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); if err != nil { return err }
	_, werr := f.Write(append(line, '\n')); if cerr := f.Close(); werr != nil { return werr } else { return cerr }
}
func AppendPluginLog(event, detail string) {
	ev := strings.TrimSpace(event); if ev == "" { return }
	p := PluginLogPath(); if os.MkdirAll(filepath.Dir(p), 0o700) != nil { return }
	line := time.Now().UTC().Format(time.RFC3339) + " [" + ev + "] v" + Version
	if d := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(detail, "\r", " "), "\n", " ")); d != "" { line += " " + d }
	line += "\n"
	if info, err := os.Stat(p); err == nil && info.Size() > 512<<10 {
		if raw, rerr := os.ReadFile(p); rerr == nil {
			const keep = 256 << 10
			if len(raw) > keep { raw = raw[len(raw)-keep:]; if i := bytes.IndexByte(raw, '\n'); i >= 0 && i+1 < len(raw) { raw = raw[i+1:] } }
			_ = WriteBytesAtomic(p, append(raw, line...), 0o600); return
		}
	}
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil { _, _ = f.WriteString(line); _ = f.Close() }
}
func ReadJSONSafe(path string, dst any) error {
	if path == "" { return os.ErrNotExist }; f, err := os.Open(path); if err != nil { return err }; defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, MaxJSONFileBytes+1)); if err != nil { return err }; if len(raw) > MaxJSONFileBytes { return errors.New("core: JSON file exceeds 16 MiB safety limit") }
	t := bytes.TrimPrefix(bytes.TrimSpace(raw), []byte{0xEF, 0xBB, 0xBF}); if len(t) == 0 { return io.EOF }; return json.Unmarshal(t, dst)
}
func ReadJSONOptional[T any](path string, fallback T) (T, bool) { var out T; if err := ReadJSONSafe(path, &out); err != nil { return fallback, false }; return out, true }
