package render

import (
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
	"github.com/redpeak5421/antigravity-hud/internal/theme"
	"github.com/redpeak5421/antigravity-hud/internal/width"
)

type responsiveStage int

const (
	stage1Full   responsiveStage = iota // >= 120 cols
	stage2Medium                        // 85..119 cols
	stage3Narrow                        // 55..84 cols
	stage4Ultra                         // < 55 cols
)

func classifyStage(effW int) responsiveStage {
	switch {
	case effW >= 120:
		return stage1Full
	case effW >= 85:
		return stage2Medium
	case effW >= 55:
		return stage3Narrow
	default:
		return stage4Ultra
	}
}

// hitSpan tracks a mutually disjoint interactive region relative to the start of a Segment.
type hitSpan struct {
	RelX      int
	W         int
	ID        string
	ActionURI string
	RightURI  string
	Tooltip   string
}

// segment is a self-contained inline widget unit with priority rank and spatial hit-targets.
type segment struct {
	Element  string
	Priority int // 0 (critical, never drop) .. 4 (decorative, shed first)
	Row      int // 0 = top bar, 1 = telemetry bar, 2 = activity/media bar
	Text     string
	Width    int
	Spans    []hitSpan
}

type segBuilder struct {
	buf     strings.Builder
	w       int
	spans   []hitSpan
	pal     theme.Palette
	cfg     core.Config
	hovered string
}

func newSegBuilder(pal theme.Palette, cfg core.Config, hoveredID string) *segBuilder {
	return &segBuilder{
		pal:     pal,
		cfg:     cfg,
		hovered: hoveredID,
	}
}

func (sb *segBuilder) writeRaw(styled string) {
	if styled == "" {
		return
	}
	sb.buf.WriteString(styled)
	sb.w += width.VisibleWidth(styled)
}

func (sb *segBuilder) space() {
	sb.buf.WriteByte(' ')
	sb.w++
}

// addHit appends styled text wrapped in capability-checked OSC 8 (using oscURI if non-empty,
// else actionURI) and registers a disjoint spatial hitSpan for mouse click/hover testing.
func (sb *segBuilder) addHit(id, styled, oscURI, actionURI, rightURI, tooltip string) {
	if styled == "" {
		return
	}
	visW := width.VisibleWidth(styled)
	if visW <= 0 {
		return
	}
	linkTarget := oscURI
	if linkTarget == "" {
		linkTarget = actionURI
	}
	wrapped := theme.WrapOSC8(id, linkTarget, styled, sb.cfg)
	if id != "" && (strings.TrimSpace(actionURI) != "" || strings.TrimSpace(rightURI) != "") {
		sb.spans = append(sb.spans, hitSpan{
			RelX:      sb.w,
			W:         visW,
			ID:        id,
			ActionURI: actionURI,
			RightURI:  rightURI,
			Tooltip:   tooltip,
		})
	}
	sb.buf.WriteString(wrapped)
	sb.w += visW
}

func applyHoverUnderline(pal theme.Palette, styled string) string {
	if styled == "" || pal.Tier == theme.TierNone {
		return styled
	}
	w := width.VisibleWidth(styled)
	if w <= 0 {
		return styled
	}
	return term.UnderlineCellSpan(styled, 0, w)
}

func (sb *segBuilder) addPill(id, plain string, fg theme.ColorSpec, oscURI, actionURI, rightURI, tooltip string) {
	isHov := sb.hovered != "" && sb.hovered == id
	styled := sb.pal.Pill(fg, plain, false)
	if isHov {
		styled = applyHoverUnderline(sb.pal, styled)
	}
	sb.addHit(id, styled, oscURI, actionURI, rightURI, tooltip)
}

func (sb *segBuilder) addButton(id, label string, fg theme.ColorSpec, oscURI, actionURI, rightURI, tooltip string) {
	isHov := sb.hovered != "" && sb.hovered == id
	styled := sb.pal.Dim("[") + sb.pal.FG(fg, label) + sb.pal.Dim("]")
	if sb.pal.UsePillTint {
		styled = sb.pal.Pill(fg, "["+label+"]", false)
	}
	if isHov {
		styled = applyHoverUnderline(sb.pal, styled)
	}
	sb.addHit(id, styled, oscURI, actionURI, rightURI, tooltip)
}

func (sb *segBuilder) finish(elem string, prio, row int) (segment, bool) {
	if sb.w <= 0 {
		return segment{}, false
	}
	return segment{
		Element:  elem,
		Priority: prio,
		Row:      row,
		Text:     sb.buf.String(),
		Width:    sb.w,
		Spans:    sb.spans,
	}, true
}

type renderCtx struct {
	snap     *core.HudSnapshot
	cfg      core.Config
	preset   core.Preset
	pal      theme.Palette
	icons    IconSet
	stage    responsiveStage
	effWidth int
	convID   string
	hovered  string
	now      time.Time
}

func (rc *renderCtx) actURI(path string) string {
	if rc.convID == "" {
		return "agy-hud://" + path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return fmt.Sprintf("agy-hud://%s%ss=%s", path, sep, url.QueryEscape(rc.convID))
}

func (rc *renderCtx) copyURI(text string) string {
	q := url.Values{}
	q.Set("text", text)
	if rc.convID != "" {
		q.Set("s", rc.convID)
	}
	return "agy-hud://copy?" + q.Encode()
}

func (rc *renderCtx) rowFor(elem string) int {
	if rc.cfg.LineLayout == core.LineLayoutCompact || rc.preset == core.PresetZen || rc.preset == core.PresetCompact {
		if elem == core.ElementMedia {
			return 1
		}
		return 0
	}
	if rc.preset == core.PresetFull {
		switch elem {
		case core.ElementModel, core.ElementProject, core.ElementGit, core.ElementEnvironment, core.ElementControls:
			return 0
		case core.ElementContext, core.ElementSpeed, core.ElementQuota:
			return 1
		default:
			return 2
		}
	}
	// PresetStandard (constant 2-line expanded; optional Row 2 ONLY for pasted/staged media)
	switch elem {
	case core.ElementModel, core.ElementProject, core.ElementGit, core.ElementContext:
		return 0
	case core.ElementMedia:
		return 2
	default:
		return 1
	}
}

func (rc *renderCtx) buildAllSegments() []segment {
	builders := map[string]func() []segment{
		core.ElementModel:       rc.buildModel,
		core.ElementProject:     rc.buildProject,
		core.ElementGit:         rc.buildGit,
		core.ElementContext:     rc.buildContext,
		core.ElementQuota:       rc.buildQuota,
		core.ElementSpeed:       rc.buildSpeedAndCost,
		core.ElementEnvironment: rc.buildEnvironment,
		core.ElementTools:       rc.buildTools,
		core.ElementAgents:      rc.buildAgents,
		core.ElementTodos:       rc.buildTodos,
		core.ElementMedia:       rc.buildMedia,
		core.ElementStash:       rc.buildStash,
		core.ElementPorts:       rc.buildPorts,
		core.ElementControls:    rc.buildControls,
	}

	seen := make(map[string]bool, 16)
	out := make([]segment, 0, 16)
	for _, elem := range rc.cfg.ElementOrder {
		if seen[elem] {
			continue
		}
		seen[elem] = true
		if fn, ok := builders[elem]; ok {
			out = append(out, fn()...)
		}
	}
	// Ensure pre-submission staged Media pills always render if enabled even if omitted from custom ElementOrder.
	if !seen[core.ElementMedia] {
		out = append(out, rc.buildMedia()...)
	}
	// Ensure Controls always render if enabled even if omitted from custom ElementOrder.
	if !seen[core.ElementControls] {
		out = append(out, rc.buildControls()...)
	}
	return out
}

func (rc *renderCtx) buildModel() []segment {
	if !rc.cfg.Display.ShowModel {
		return nil
	}
	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)

	rawName := "Antigravity"
	modelID := "antigravity"
	effort := ""
	if rc.snap.Status != nil && rc.snap.Status.Model != nil {
		if n := strings.TrimSpace(rc.snap.Status.Model.DisplayName); n != "" {
			rawName = n
		} else if id := strings.TrimSpace(rc.snap.Status.Model.ID); id != "" {
			rawName = id
		}
		if id := strings.TrimSpace(rc.snap.Status.Model.ID); id != "" {
			modelID = id
		}
		effort = strings.TrimSpace(rc.snap.Status.Model.Effort)
	}

	formatMode := rc.cfg.Display.ModelFormat
	if rc.stage >= stage3Narrow {
		formatMode = "short"
	} else if rc.stage == stage2Medium && formatMode == "full" {
		formatMode = "compact"
	}

	formattedModel := formatModelLabel(rawName, formatMode)
	effortStr := ""
	if rc.cfg.Display.ShowEffort && effort != "" {
		effortStr = formatEffortLabel(effort, formatMode)
	}

	prefixIcon := rc.icons.Model
	if rc.snap.Status != nil && rc.snap.Status.IsActiveTurn() {
		prefixIcon = rc.icons.ToolRunning
	}

	label := prefixIcon + " " + formattedModel
	if effortStr != "" {
		if formatMode == "full" {
			label += " [" + effortStr + "]"
		} else {
			label += "·" + effortStr
		}
	}
	if rc.cfg.Display.ShowProvider && formatMode == "full" && rc.snap.Status != nil && rc.snap.Status.Product != "" {
		prod := strings.TrimSpace(rc.snap.Status.Product)
		if !strings.EqualFold(prod, "antigravity") {
			label += " (" + prod + ")"
		}
	}

	tooltip := fmt.Sprintf("Model: %s (%s)", rawName, modelID)
	sb.addPill("pill.model", label, rc.pal.Model, "", rc.actURI("drawer/toggle/theme"), rc.copyURI(modelID), tooltip)

	// Tool confirmation alert (critical P0 signal)
	if rc.snap.Status != nil && rc.snap.Status.ToolConfirmationPending {
		sb.space()
		sb.addPill("pill.confirm", rc.icons.Warning+" Confirm", rc.pal.Critical, "", rc.actURI("drawer/toggle/tools"), "", "Awaiting user tool confirmation")
	} else if rc.stage <= stage2Medium && rc.preset != core.PresetZen && rc.snap.Status != nil {
		if rc.cfg.Display.ShowCycleMode && rc.snap.Status.CycleMode != "" {
			cm := formatCycleMode(rc.snap.Status.CycleMode)
			if cm != "" {
				sb.space()
				sb.writeRaw(rc.pal.FG(rc.pal.Effort, "["+cm+"]"))
			}
		}
		if rc.cfg.Display.ShowVimMode && rc.snap.Status.Vim != nil && rc.snap.Status.Vim.Mode != "" {
			vm := strings.ToUpper(strings.TrimSpace(rc.snap.Status.Vim.Mode))
			if len(vm) > 3 && rc.stage >= stage2Medium {
				vm = vm[:1]
			}
			sb.space()
			sb.writeRaw(rc.pal.Dim("[" + vm + "]"))
		}
	}

	seg, ok := sb.finish(core.ElementModel, 0, rc.rowFor(core.ElementModel))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func formatModelLabel(name, mode string) string {
	// Strip trailing parenthetical effort if already baked into DisplayName e.g. "Gemini 4 Carbon (Medium)"
	clean := name
	if idx := strings.Index(clean, " ("); idx > 0 && strings.HasSuffix(clean, ")") {
		inside := strings.ToLower(clean[idx+2 : len(clean)-1])
		switch inside {
		case "low", "medium", "med", "high", "xhigh", "max", "thinking":
			clean = strings.TrimSpace(clean[:idx])
		}
	}
	switch mode {
	case "full":
		return clean
	case "short":
		lower := strings.ToLower(clean)
		switch {
		case strings.Contains(lower, "carbon"):
			return "Carbon"
		case strings.Contains(lower, "pro"):
			return "Pro"
		case strings.Contains(lower, "flash"):
			return "Flash"
		case strings.Contains(lower, "ultra"):
			return "Ultra"
		case strings.Contains(lower, "opus"):
			return "Opus"
		case strings.Contains(lower, "sonnet"):
			return "Sonnet"
		case strings.Contains(lower, "haiku"):
			return "Haiku"
		}
		parts := strings.Fields(clean)
		if len(parts) > 0 {
			return width.Truncate(parts[len(parts)-1], 10, "…")
		}
		return width.Truncate(clean, 10, "…")
	default: // compact
		short := strings.TrimPrefix(clean, "Google ")
		return width.Truncate(short, 18, "…")
	}
}

func formatEffortLabel(effort, mode string) string {
	e := strings.ToLower(strings.TrimSpace(effort))
	if mode == "short" {
		switch e {
		case "low":
			return "L"
		case "medium", "med":
			return "M"
		case "high":
			return "H"
		case "xhigh":
			return "XH"
		case "max":
			return "Max"
		default:
			return width.FirstGrapheme(effort)
		}
	}
	switch e {
	case "low":
		return "Low"
	case "medium", "med":
		return "Med"
	case "high":
		return "High"
	case "xhigh":
		return "XHigh"
	case "max":
		return "Max"
	default:
		return effort
	}
}

func formatCycleMode(cm string) string {
	switch strings.ToLower(strings.TrimSpace(cm)) {
	case core.CycleModePlan:
		return "Plan"
	case core.CycleModeAuto:
		return "Auto"
	case core.CycleModeAcceptEdits:
		return "Accept"
	default:
		return ""
	}
}

func (rc *renderCtx) buildProject() []segment {
	if !rc.cfg.Display.ShowProject {
		return nil
	}
	var cwd, projDir string
	if rc.snap.Status != nil {
		cwd = rc.snap.Status.EffectiveCurrentDir()
		projDir = rc.snap.Status.EffectiveProjectDir()
	}
	if cwd == "" && projDir == "" {
		projDir = rc.snap.Git.RepoRoot
		cwd = projDir
	}
	if cwd == "" && projDir == "" {
		return nil
	}
	if !rc.cfg.Display.ShowLaunchDir {
		projDir = ""
	}

	levels := rc.cfg.PathLevels
	if rc.stage >= stage2Medium && (levels == 0 || levels > 1) {
		levels = 1
	}

	formatted := width.FormatPath(cwd, projDir, levels)
	if formatted == "" {
		return nil
	}
	maxPathW := 32
	if rc.stage == stage2Medium {
		maxPathW = 20
	} else if rc.stage >= stage3Narrow {
		maxPathW = 14
	}
	formatted = width.Truncate(formatted, maxPathW, "…")

	targetPath := cwd
	if targetPath == "" {
		targetPath = projDir
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	prefix := ""
	if rc.icons.Project != "" {
		prefix = rc.icons.Project + " "
		if rc.cfg.IconMode == core.IconModeASCII {
			prefix = rc.icons.Project
		}
	}
	sb.addPill("pill.project", prefix+formatted, rc.pal.Project, "", rc.actURI("drawer/toggle/git"), rc.copyURI(targetPath), targetPath)

	if rc.cfg.Display.ShowSessionName && rc.stage == stage1Full && rc.snap.Status != nil {
		if title := strings.TrimSpace(rc.snap.Status.ConversationTitle); title != "" {
			shortTitle := width.Truncate(title, 22, "…")
			sb.space()
			sb.writeRaw(rc.pal.Dim(`"` + shortTitle + `"`))
		}
	}

	seg, ok := sb.finish(core.ElementProject, 2, rc.rowFor(core.ElementProject))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildGit() []segment {
	if !rc.cfg.Git.Enabled {
		return nil
	}
	branch := strings.TrimSpace(rc.snap.Git.Branch)
	dirty := rc.snap.Git.Dirty
	if branch == "" && rc.snap.Status != nil && rc.snap.Status.VCS != nil {
		branch = strings.TrimSpace(rc.snap.Status.VCS.Branch)
		dirty = dirty || rc.snap.Status.VCS.Dirty
	}

	hasCheckpoints := len(rc.snap.Checkpoints) > 0 && rc.cfg.Display.ShowCheckpoints && rc.cfg.Git.ShowCheckpoints && rc.preset != core.PresetZen
	if branch == "" && !rc.snap.Git.Available && !hasCheckpoints {
		return nil
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	if branch != "" {
		maxBr := 22
		if rc.stage == stage2Medium {
			maxBr = 16
		} else if rc.stage >= stage3Narrow {
			maxBr = 10
		}
		dispBranch := width.Truncate(branch, maxBr, "…")

		var gitBuf strings.Builder
		if rc.cfg.Git.UseIcon && rc.icons.Git != "" {
			gitBuf.WriteString(rc.pal.FG(rc.pal.GitBranch, rc.icons.Git))
			if rc.cfg.IconMode != core.IconModeASCII {
				gitBuf.WriteByte(' ')
			}
		}
		if rc.snap.Git.IsWorktree && rc.cfg.Git.ShowWorktree && rc.stage <= stage2Medium {
			gitBuf.WriteString(rc.pal.FG(rc.pal.Accent, rc.icons.Worktree+" "))
		}
		gitBuf.WriteString(rc.pal.FG(rc.pal.GitBranch, dispBranch))
		if dirty && rc.cfg.Git.ShowDirty {
			gitBuf.WriteString(rc.pal.FG(rc.pal.GitDirty, "*"))
		}

		if rc.cfg.Git.ShowAheadBehind && rc.stage <= stage2Medium {
			if rc.snap.Git.Ahead > 0 {
				gitBuf.WriteByte(' ')
				gitBuf.WriteString(rc.pal.FG(rc.pal.OK, fmt.Sprintf("%s%d", rc.icons.Ahead, rc.snap.Git.Ahead)))
			}
			if rc.snap.Git.Behind > 0 {
				gitBuf.WriteByte(' ')
				gitBuf.WriteString(rc.pal.FG(rc.pal.Warning, fmt.Sprintf("%s%d", rc.icons.Behind, rc.snap.Git.Behind)))
			}
		}

		if rc.cfg.Git.ShowFileStats && rc.stage <= stage2Medium && (rc.snap.Git.AddedLines > 0 || rc.snap.Git.DeletedLines > 0) {
			gitBuf.WriteByte(' ')
			gitBuf.WriteString(rc.pal.FG(rc.pal.GitAdded, fmt.Sprintf("+%d", rc.snap.Git.AddedLines)))
			gitBuf.WriteString(rc.pal.Dim("/"))
			gitBuf.WriteString(rc.pal.FG(rc.pal.GitDeleted, fmt.Sprintf("-%d", rc.snap.Git.DeletedLines)))
		}

		if rc.preset == core.PresetFull && rc.stage == stage1Full && rc.snap.Git.ChangedFiles > 0 {
			gitBuf.WriteString(rc.pal.Dim(fmt.Sprintf(" (%df %s)", rc.snap.Git.ChangedFiles, rc.icons.CaretDown)))
		}
		if rc.cfg.Git.ShowStash && rc.stage == stage1Full && rc.snap.Git.StashCount > 0 {
			gitBuf.WriteString(rc.pal.Dim(fmt.Sprintf(" {stash:%d}", rc.snap.Git.StashCount)))
		}

		styledGit := gitBuf.String()
		if rc.pal.UsePillTint {
			styledGit = rc.pal.Pill(rc.pal.GitBranch, styledGit, false)
		}
		if rc.hovered == "pill.git" {
			styledGit = applyHoverUnderline(rc.pal, styledGit)
		}

		tooltip := fmt.Sprintf("Branch %s (+%d/-%d, %d changed files)", branch, rc.snap.Git.AddedLines, rc.snap.Git.DeletedLines, rc.snap.Git.ChangedFiles)
		sb.addHit("pill.git", styledGit, "", rc.actURI("drawer/toggle/git"), rc.copyURI(branch), tooltip)
	}

	// Git Shadow Checkpoint `[🛡 Undo]` sub-action pill
	if hasCheckpoints {
		latest := rc.snap.Checkpoints[len(rc.snap.Checkpoints)-1]
		if sb.w > 0 {
			sb.space()
		}
		undoLabel := rc.icons.Checkpoint + " Undo"
		if rc.cfg.IconMode == core.IconModeASCII {
			undoLabel = "Undo"
		} else if rc.stage >= stage3Narrow {
			undoLabel = rc.icons.Checkpoint
		}
		undoURI := rc.actURI(fmt.Sprintf("checkpoint/undo/%d", latest.Turn))
		rightURI := rc.actURI("drawer/toggle/checkpoints")
		tip := fmt.Sprintf("Undo to Checkpoint #%d (%s)", latest.Turn, latest.CommitSHA)
		sb.addButton("checkpoint.undo", undoLabel, rc.pal.Accent, "", undoURI, rightURI, tip)
	}

	seg, ok := sb.finish(core.ElementGit, 1, rc.rowFor(core.ElementGit))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildContext() []segment {
	usedPct := 0.0
	usedTok := 0
	maxTok := 200_000
	var cur *core.StatusLineCurrentUsage

	if rc.snap.Status != nil && rc.snap.Status.ContextWindow != nil {
		cw := rc.snap.Status.ContextWindow
		if cw.ContextWindowSize > 0 {
			maxTok = cw.ContextWindowSize
		}
		cur = cw.CurrentUsage
		if cur != nil && (cur.InputTokens+cur.CacheReadInputTokens+cur.CacheCreationInputTokens+cur.OutputTokens) > 0 {
			usedTok = cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens + cur.OutputTokens
		} else {
			usedTok = cw.TotalInputTokens + cw.TotalOutputTokens
		}
		if cw.UsedPercentage != nil {
			usedPct = *cw.UsedPercentage
			if usedTok == 0 && maxTok > 0 && usedPct > 0 {
				usedTok = int((usedPct / 100.0) * float64(maxTok))
			}
		} else if maxTok > 0 && usedTok > 0 {
			usedPct = (float64(usedTok) / float64(maxTok)) * 100.0
		}
	}
	if usedPct < 0 {
		usedPct = 0
	} else if usedPct > 100 {
		usedPct = 100
	}

	ctxColor := rc.pal.ContextColor(usedPct, rc.cfg.Thresholds)

	barCells := 0
	if rc.cfg.Display.ShowContextBar && rc.stage < stage4Ultra {
		barCells = rc.cfg.Display.BarWidth
		if barCells <= 0 {
			barCells = 8
		}
		switch rc.stage {
		case stage2Medium:
			if barCells > 6 {
				barCells = 6
			}
		case stage3Narrow:
			if barCells > 4 {
				barCells = 4
			}
		}
	}

	var parts []string
	if rc.icons.Context != "" {
		parts = append(parts, rc.pal.FG(ctxColor, rc.icons.Context))
	}
	if barCells > 0 {
		parts = append(parts, RenderBar(usedPct, barCells, rc.cfg.Display.BarStyle, rc.cfg.IconMode, rc.pal, ctxColor))
	}

	valMode := rc.cfg.Display.ContextValue
	if rc.stage >= stage2Medium && valMode == "both" {
		valMode = "percent"
	}
	switch valMode {
	case "tokens":
		parts = append(parts, rc.pal.FG(ctxColor, fmt.Sprintf("%s/%s", FormatTokens(usedTok), FormatTokens(maxTok))))
	case "remaining":
		remPct := 100.0 - usedPct
		if remPct < 0 {
			remPct = 0
		}
		parts = append(parts, rc.pal.FG(ctxColor, fmt.Sprintf("%.0f%% left", remPct)))
	case "both":
		parts = append(parts, rc.pal.FG(ctxColor, fmt.Sprintf("%.0f%%", usedPct))+rc.pal.Dim(fmt.Sprintf(" (%s/%s)", FormatTokens(usedTok), FormatTokens(maxTok))))
	default:
		parts = append(parts, rc.pal.FG(ctxColor, fmt.Sprintf("%.0f%%", usedPct)))
	}

	// Token Breakdown (Full preset or explicit opt-in at Stage 1)
	if rc.cfg.Display.ShowTokenBreakdown && rc.stage == stage1Full && cur != nil {
		cacheHit := 0
		denom := cur.InputTokens + cur.CacheReadInputTokens + cur.CacheCreationInputTokens
		if denom > 0 {
			cacheHit = (cur.CacheReadInputTokens * 100) / denom
		}
		bd := fmt.Sprintf("In:%s·Cache:%s(%d%%)·Out:%s",
			FormatTokens(cur.InputTokens),
			FormatTokens(cur.CacheReadInputTokens),
			cacheHit,
			FormatTokens(cur.OutputTokens),
		)
		parts = append(parts, rc.pal.Dim(bd))
	}

	// Threshold alerts & Compaction countdown
	critTh := rc.cfg.Thresholds.ContextCritical
	if critTh <= 0 {
		critTh = 90
	}
	compactTh := rc.cfg.Thresholds.ContextCompactSoon
	if compactTh <= 0 {
		compactTh = 80
	}
	switch {
	case usedPct >= critTh:
		alertTxt := "[" + rc.icons.Warning + " /compact]"
		if rc.stage >= stage3Narrow {
			alertTxt = rc.icons.Warning + "/compact"
		}
		parts = append(parts, rc.pal.FGBold(rc.pal.Critical, alertTxt))
	case usedPct >= compactTh:
		alertTxt := "[" + rc.icons.CompactBolt + " compact soon]"
		if rc.stage >= stage3Narrow {
			alertTxt = rc.icons.CompactBolt + "soon"
		}
		parts = append(parts, rc.pal.FG(rc.pal.CompactSoon, alertTxt))
	case rc.cfg.Display.ShowCompactionForecast && rc.snap.Transcript.EstTurnsToCompact > 0 && rc.stage <= stage2Medium:
		turns := rc.snap.Transcript.EstTurnsToCompact
		if rc.preset == core.PresetFull && rc.stage == stage1Full {
			parts = append(parts, rc.pal.Dim(fmt.Sprintf("~%d turns", turns)))
		} else {
			parts = append(parts, rc.pal.Dim(fmt.Sprintf("~%dt", turns)))
		}
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	joined := strings.Join(parts, " ")
	if rc.pal.UsePillTint {
		joined = rc.pal.Pill(ctxColor, joined, false)
	}
	if rc.hovered == "pill.context" {
		joined = applyHoverUnderline(rc.pal, joined)
	}
	tip := fmt.Sprintf("Context %.1f%% (%d / %d tokens)", usedPct, usedTok, maxTok)
	sb.addHit("pill.context", joined, "", rc.actURI("drawer/toggle/context"), rc.copyURI(tip), tip)

	seg, ok := sb.finish(core.ElementContext, 0, rc.rowFor(core.ElementContext))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildQuota() []segment {
	if !rc.cfg.Display.ShowQuota || rc.snap.Status == nil || len(rc.snap.Status.Quota) == 0 {
		return nil
	}

	qa := AnalyzeQuota(rc.snap.Status, rc.now)
	if !qa.HasData() {
		return nil
	}

	var bindingWin *QuotaWindow
	if len(qa.Groups) > 0 {
		bindingWin = qa.Groups[0].BindingWindow()
	}
	bindingPct := 100.0
	if bindingWin != nil {
		bindingPct = bindingWin.Pct
	}
	qColor := rc.pal.QuotaRemainingColor(bindingPct, rc.cfg.Thresholds)

	isZenOrUltra := rc.preset == core.PresetZen || rc.stage == stage4Ultra
	isNarrow := !isZenOrUltra && rc.stage == stage3Narrow
	isMediumOrCompact := !isZenOrUltra && !isNarrow && (rc.stage == stage2Medium || rc.preset == core.PresetCompact)
	isFullStage := !isZenOrUltra && !isNarrow && !isMediumOrCompact

	renderWindow := func(lbl string, w *QuotaWindow, precise, showTimer bool) string {
		wCol := rc.pal.QuotaRemainingColor(w.Pct, rc.cfg.Thresholds)
		s := rc.pal.Dim(lbl+":") + rc.pal.FG(wCol, formatQuotaPctInline(w.Pct, precise))
		if showTimer && !w.UnusedFull && w.ResetSec > 0 {
			s += rc.pal.Dim("(" + FormatDuration(w.ResetSec) + ")")
		}
		return s
	}

	renderGroup := func(g QuotaGroup, showPrefix, precise, showTimers, shortWeek bool) string {
		var wParts []string
		if g.FiveHour != nil {
			wParts = append(wParts, renderWindow("5h", g.FiveHour, precise, showTimers))
		}
		if g.Weekly != nil {
			wkLbl := "week"
			if shortWeek {
				wkLbl = "wk"
			}
			wParts = append(wParts, renderWindow(wkLbl, g.Weekly, precise, showTimers))
		}
		if len(wParts) == 0 && len(g.ExtraBuckets) > 0 {
			bw := g.BindingWindow()
			if bw != nil {
				wParts = append(wParts, renderWindow(bw.Label, bw, precise, showTimers))
			}
		}
		if len(wParts) == 0 {
			return ""
		}
		body := strings.Join(wParts, " ")
		if showPrefix && g.ShortLabel != "" {
			if g.Active {
				return rc.pal.FG(rc.pal.Model, g.ShortLabel) + " " + body
			}
			return rc.pal.Dim(g.ShortLabel) + " " + body
		}
		return body
	}

	var parts []string
	parts = append(parts, rc.pal.FG(qColor, rc.icons.Quota))

	if isFullStage && rc.preset == core.PresetFull && qa.PlanLabel != "" {
		parts = append(parts, rc.pal.Dim("["+qa.PlanLabel+"]"))
	}
	if isFullStage && rc.cfg.Display.QuotaBarEnabled && bindingWin != nil {
		parts = append(parts, RenderBar(bindingWin.Pct, 5, rc.cfg.Display.BarStyle, rc.cfg.IconMode, rc.pal, qColor))
	}

	var groupChain []string
	if len(qa.Groups) > 0 {
		switch {
		case isZenOrUltra:
			if s := renderGroup(qa.Groups[0], false, false, false, true); s != "" {
				groupChain = append(groupChain, s)
			}
		case isNarrow:
			if s := renderGroup(qa.Groups[0], true, false, false, false); s != "" {
				groupChain = append(groupChain, s)
			}
		case isMediumOrCompact:
			if s := renderGroup(qa.Groups[0], true, false, rc.cfg.Display.ShowResetTimer, false); s != "" {
				groupChain = append(groupChain, s)
			}
		default: // stage1Full in PresetStandard / PresetFull
			if s := renderGroup(qa.Groups[0], true, true, rc.cfg.Display.ShowResetTimer, false); s != "" {
				groupChain = append(groupChain, s)
			}
			if len(qa.Groups) > 1 {
				if sec := renderGroup(qa.Groups[1], true, true, rc.cfg.Display.ShowResetTimer, false); sec != "" {
					groupChain = append(groupChain, sec)
				}
			}
		}
	}

	if qa.CreditsRemaining != nil && (len(groupChain) == 0 || isFullStage) {
		groupChain = append(groupChain, rc.pal.FG(rc.pal.Accent, fmt.Sprintf("Cr:%d", *qa.CreditsRemaining)))
	}

	if len(groupChain) > 0 {
		parts = append(parts, strings.Join(groupChain, rc.pal.Dim(" · ")))
	}

	// Quota Pace Indicator (`▲safe` / `▼fast`) computed from active group's binding window
	if rc.cfg.Display.ShowQuotaPace && (isMediumOrCompact || isFullStage) && bindingWin != nil {
		if bindingWin.PaceSafe {
			parts = append(parts, rc.pal.FG(rc.pal.OK, rc.icons.PaceSafe))
		} else {
			parts = append(parts, rc.pal.FG(rc.pal.Warning, rc.icons.PaceFast))
		}
	}

	if rc.cfg.Display.ShowBankedResets && isFullStage && qa.BankedResets > 0 {
		parts = append(parts, rc.pal.Dim(fmt.Sprintf("+%d%s", qa.BankedResets, rc.icons.Reset)))
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	joined := strings.Join(parts, " ")
	if rc.pal.UsePillTint {
		joined = rc.pal.Pill(qColor, joined, false)
	}
	if rc.hovered == "pill.quota" {
		joined = applyHoverUnderline(rc.pal, joined)
	}
	tip := qa.SummaryText()
	sb.addHit("pill.quota", joined, "", rc.actURI("drawer/toggle/quota"), rc.copyURI(tip), tip)

	seg, ok := sb.finish(core.ElementQuota, 1, rc.rowFor(core.ElementQuota))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildSpeedAndCost() []segment {
	var chunks []string

	if rc.cfg.Display.ShowSpeed && rc.snap.Transcript.TokPerSec >= 0.5 && rc.stage <= stage2Medium {
		spd := rc.pal.FG(rc.pal.Accent, fmt.Sprintf("%s %.0f tok/s", rc.icons.Speed, rc.snap.Transcript.TokPerSec))
		chunks = append(chunks, spd)
	}
	if rc.cfg.Display.ShowSparkline && len(rc.snap.Transcript.TurnTokenHistory) >= 2 && rc.stage <= stage2Medium {
		spark := RenderSparkline(rc.snap.Transcript.TurnTokenHistory, 6, rc.cfg.IconMode, rc.pal, rc.pal.Accent)
		if spark != "" {
			chunks = append(chunks, spark)
		}
	}

	// grokbuild signal-to-noise rule: hide $0.00 below CostMinUSD ($0.005 default)
	minUSD := rc.cfg.Thresholds.CostMinUSD
	if minUSD <= 0 {
		minUSD = 0.005
	}
	if rc.cfg.Display.ShowCost && rc.snap.Status != nil && rc.snap.Status.Cost != nil && rc.snap.Status.Cost.TotalUSD >= minUSD {
		chunks = append(chunks, rc.pal.FG(rc.pal.OK, FormatUSD(rc.snap.Status.Cost.TotalUSD)))
	}

	if len(chunks) == 0 {
		return nil
	}
	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	joined := strings.Join(chunks, " ")
	if rc.hovered == "pill.speed" {
		joined = applyHoverUnderline(rc.pal, joined)
	}
	sb.addHit("pill.speed", joined, "", rc.actURI("drawer/toggle/context"), "", "Token velocity & session cost")

	prio := 4
	if rc.preset == core.PresetFull {
		prio = 3
	}
	seg, ok := sb.finish(core.ElementSpeed, prio, rc.rowFor(core.ElementSpeed))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildEnvironment() []segment {
	if rc.stage >= stage3Narrow {
		return nil
	}
	var parts []string
	if rc.cfg.Display.ShowSandbox && rc.snap.Status != nil && rc.snap.Status.Sandbox != nil && rc.snap.Status.Sandbox.Enabled {
		parts = append(parts, rc.pal.FG(rc.pal.OK, rc.icons.Sandbox+" Sandbox"))
	}
	if rc.cfg.Display.ShowConfigCounts && rc.stage == stage1Full {
		ec := rc.snap.EnvCounts
		var counts []string
		if ec.Rules > 0 {
			counts = append(counts, fmt.Sprintf("%d rules", ec.Rules))
		}
		if ec.MCPServers > 0 {
			counts = append(counts, fmt.Sprintf("%d MCPs", ec.MCPServers))
		}
		if ec.Skills > 0 {
			counts = append(counts, fmt.Sprintf("%d skills", ec.Skills))
		}
		if ec.Hooks > 0 {
			counts = append(counts, fmt.Sprintf("%d hooks", ec.Hooks))
		}
		if len(counts) > 0 {
			parts = append(parts, rc.pal.Dim(strings.Join(counts, "·")))
		}
	}
	// grokbuild signal-to-noise rule: hide duration < 1s
	if rc.cfg.Display.ShowDuration && rc.snap.Transcript.DurationSeconds >= 1 {
		parts = append(parts, rc.pal.Dim(rc.icons.Timer+" "+FormatDuration(rc.snap.Transcript.DurationSeconds)))
	}

	if len(parts) == 0 {
		return nil
	}
	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	sb.writeRaw(strings.Join(parts, " "))
	seg, ok := sb.finish(core.ElementEnvironment, 4, rc.rowFor(core.ElementEnvironment))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildTools() []segment {
	if !rc.cfg.Display.ShowTools {
		return nil
	}
	active := rc.snap.Transcript.ActiveTools
	counts := rc.snap.Transcript.ToolCounts
	errs := rc.snap.Transcript.ToolErrors

	if rc.preset == core.PresetZen && len(active) == 0 {
		return nil
	}
	if len(active) == 0 && len(counts) == 0 && len(errs) == 0 {
		return nil
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	prio := 3

	if len(active) > 0 {
		prio = 2
		t0 := active[0]
		lbl := rc.icons.ToolRunning + " " + t0.Name
		if t0.Target != "" {
			base := t0.Target
			if strings.Contains(base, "/") {
				base = filepath.Base(t0.Target)
			}
			maxT := 18
			if rc.stage >= stage3Narrow {
				maxT = 10
			}
			base = width.Truncate(base, maxT, "…")
			if t0.Line > 0 {
				lbl += fmt.Sprintf(" %s:%d", base, t0.Line)
			} else {
				lbl += " " + base
			}
		}
		if t0.DurationMs >= 1000 && rc.stage <= stage2Medium {
			lbl += fmt.Sprintf(" (%.1fs)", float64(t0.DurationMs)/1000.0)
		}
		sb.addPill("pill.tools", lbl, rc.pal.ToolRunning, "", rc.actURI("drawer/toggle/tools"), "", "Active tool execution")
	}

	if rc.preset != core.PresetZen && rc.stage <= stage2Medium && (len(counts) > 0 || len(errs) > 0) {
		type kv struct {
			name string
			cnt  int
		}
		var list []kv
		for k, v := range counts {
			if v > 0 {
				list = append(list, kv{k, v})
			}
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].cnt != list[j].cnt {
				return list[i].cnt > list[j].cnt
			}
			return list[i].name < list[j].name
		})
		if len(list) > 3 {
			list = list[:3]
		}
		var summary []string
		for _, item := range list {
			summary = append(summary, rc.pal.FG(rc.pal.ToolDone, rc.icons.ToolDone)+" "+rc.pal.Dim(fmt.Sprintf("%s×%d", item.name, item.cnt)))
		}
		totalErrs := 0
		for _, e := range errs {
			totalErrs += e
		}
		if totalErrs > 0 {
			summary = append(summary, rc.pal.FG(rc.pal.ToolError, fmt.Sprintf("%s err×%d", rc.icons.ToolError, totalErrs)))
		}
		if len(summary) > 0 {
			joined := strings.Join(summary, " ")
			if sb.w > 0 {
				sb.space()
				sb.writeRaw(joined)
			} else {
				if rc.hovered == "pill.tools" {
					joined = applyHoverUnderline(rc.pal, joined)
				}
				sb.addHit("pill.tools", joined, "", rc.actURI("drawer/toggle/tools"), "", "Recent completed tools")
			}
		}
	}

	seg, ok := sb.finish(core.ElementTools, prio, rc.rowFor(core.ElementTools))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildAgents() []segment {
	if !rc.cfg.Display.ShowAgents && !rc.cfg.Display.ShowSwarm {
		return nil
	}
	if rc.preset == core.PresetZen {
		return nil
	}

	total := 0
	working := 0
	isSwarm := false

	if rc.cfg.Display.ShowSwarm && (rc.snap.Swarm.Active || len(rc.snap.Swarm.Workers) > 0) {
		isSwarm = true
		total = len(rc.snap.Swarm.Workers)
		working = rc.snap.Swarm.WorkingCount
		if total == 0 {
			total = rc.snap.Swarm.WorkingCount + rc.snap.Swarm.WaitingCount + rc.snap.Swarm.DoneCount
		}
	} else if rc.cfg.Display.ShowAgents && rc.snap.Status != nil && len(rc.snap.Status.Subagents) > 0 {
		total = len(rc.snap.Status.Subagents)
		for _, sa := range rc.snap.Status.Subagents {
			if sa.Status == "running" || sa.Status == "working" {
				working++
			}
		}
	}

	// Signal-to-noise gating: hide when 0 agents/swarm workers
	if total == 0 {
		return nil
	}

	var lbl string
	switch {
	case rc.stage >= stage3Narrow || rc.preset == core.PresetCompact:
		lbl = fmt.Sprintf("%s %d", rc.icons.Swarm, total)
	case isSwarm:
		lbl = fmt.Sprintf("%s Swarm %d (%d working) %s", rc.icons.Swarm, total, working, rc.icons.CaretDown)
	default:
		lbl = fmt.Sprintf("%s %d Agents (%d working) %s", rc.icons.Agent, total, working, rc.icons.CaretDown)
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	sb.addPill("pill.agents", lbl, rc.pal.Agent, "", rc.actURI("drawer/toggle/agents"), rc.actURI("dashboard/open"), "Toggle Subagents & Swarm Roster")

	seg, ok := sb.finish(core.ElementAgents, 2, rc.rowFor(core.ElementAgents))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildTodos() []segment {
	if !rc.cfg.Display.ShowTodos || rc.snap.Transcript.StepsTotal <= 0 {
		return nil
	}
	done := rc.snap.Transcript.StepsDone
	total := rc.snap.Transcript.StepsTotal
	activeTitle := ""
	for _, st := range rc.snap.Transcript.UpdateSteps {
		if st.Status == "in_progress" && strings.TrimSpace(st.Title) != "" {
			activeTitle = strings.TrimSpace(st.Title)
			break
		}
	}

	var lbl string
	prio := 3
	if done >= total {
		lbl = fmt.Sprintf("%s %d/%d", rc.icons.StepDone, done, total)
		if rc.stage == stage1Full && rc.preset == core.PresetFull {
			lbl += " done"
		}
	} else if rc.preset == core.PresetCompact || rc.stage >= stage3Narrow || activeTitle == "" {
		lbl = fmt.Sprintf("%s %d/%d", rc.icons.StepDone, done, total)
	} else {
		maxT := 22
		if rc.stage == stage2Medium {
			maxT = 14
		}
		lbl = fmt.Sprintf("%s %s (%d/%d) %s", rc.icons.StepActive, width.Truncate(activeTitle, maxT, "…"), done, total, rc.icons.CaretDown)
	}

	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	sb.addPill("pill.todos", lbl, rc.pal.OK, "", rc.actURI("drawer/toggle/tools"), "", "Toggle Steps Checklist")

	seg, ok := sb.finish(core.ElementTodos, prio, rc.rowFor(core.ElementTodos))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildMedia() []segment {
	if !rc.cfg.Display.ShowMedia && !rc.cfg.Display.ShowClipboard && !rc.cfg.Display.ShowRecentScreenshots {
		return nil
	}
	var out []segment
	row := rc.rowFor(core.ElementMedia)

	previewIcon := "🔍"
	if rc.cfg.IconMode == core.IconModeASCII {
		previewIcon = "Z"
	}

	// 1. Pre-Paste Clipboard Guard Pill: `📋 Clip 3024×1964 4.2MB [🔍] [⚡] [×]`
	if rc.cfg.Display.ShowClipboard && rc.snap.Clipboard != nil && rc.snap.Clipboard.HasImage {
		cb := rc.snap.Clipboard
		sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
		info := rc.icons.Clipboard + " Clip"
		if cb.Width > 0 && cb.Height > 0 && rc.stage == stage1Full {
			info += fmt.Sprintf(" %d×%d", cb.Width, cb.Height)
		}
		if cb.Bytes > 0 && rc.stage <= stage2Medium {
			info += " " + FormatBytes(cb.Bytes)
		}
		sb.addPill("pill.clipboard", info, rc.pal.Media, "", rc.actURI("drawer/toggle/media"), "", "Clipboard image guard")
		sb.space()
		sb.addButton("clip.preview", previewIcon, rc.pal.Accent, "", rc.actURI("media/viewer/clipboard"), "", "Preview clipboard image")
		sb.space()
		sb.addButton("clip.optimize", rc.icons.CompactBolt, rc.pal.Warning, "", rc.actURI("clip/optimize"), "", "Downscale/compress clipboard image <=1280px")
		sb.space()
		sb.addButton("clip.clear", rc.icons.CloseX, rc.pal.Critical, "", rc.actURI("clip/clear"), "", "Clear clipboard image")

		if seg, ok := sb.finish(core.ElementMedia, 1, row); ok {
			out = append(out, seg)
		}
	}

	// 2. Recent Screenshot Auto-Detector Pill
	if rc.cfg.Display.ShowRecentScreenshots && rc.snap.RecentScreenshot != nil && rc.stage <= stage2Medium {
		rs := rc.snap.RecentScreenshot
		sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
		sb.addPill("pill.screenshot", rc.icons.Screenshot+" Shot", rc.pal.Media, "", rc.actURI("drawer/toggle/media"), "", rs.Name)
		sb.space()
		stageURI := rc.actURI("stage/add-screenshot?path=" + url.QueryEscape(rs.Path))
		sb.addButton("stage.screenshot", "+Stage", rc.pal.OK, "", stageURI, "", "Stage recent screenshot")
		if seg, ok := sb.finish(core.ElementMedia, 2, row); ok {
			out = append(out, seg)
		}
	}

	// 3. Pre-Submission Staged Media Tray Pills with 100% in-TUI `[#1 name W×H 🔍 ×]` actions!
	// Post-submission SessionMedia is intentionally never rendered here.
	if rc.cfg.Display.ShowMedia && len(rc.snap.StagedMedia) > 0 {
		sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
		maxInline := 3
		if rc.stage >= stage3Narrow {
			maxInline = 1
		} else if rc.stage == stage2Medium {
			maxInline = 2
		}
		for i, item := range rc.snap.StagedMedia {
			if i >= maxInline {
				sb.space()
				sb.addPill("stage.more", fmt.Sprintf("+%d", len(rc.snap.StagedMedia)-maxInline), rc.pal.Muted, "", rc.actURI("drawer/toggle/media"), "", "Show all staged attachments")
				break
			}
			if i > 0 {
				sb.space()
			}
			idx := item.Index
			if idx <= 0 {
				idx = i + 1
			}
			itemID := item.ID
			if itemID == "" {
				itemID = fmt.Sprintf("%d", idx)
			}
			var label string
			switch {
			case rc.stage >= stage3Narrow:
				label = fmt.Sprintf("#%d", idx)
			case rc.stage == stage2Medium:
				label = fmt.Sprintf("#%d %s", idx, width.Truncate(item.Name, 10, "…"))
			default: // stage1Full
				shortName := width.Truncate(item.Name, 12, "…")
				meta := ""
				if item.Width > 0 && item.Height > 0 {
					meta = fmt.Sprintf("%d×%d", item.Width, item.Height)
				} else if item.Bytes > 0 {
					meta = FormatBytes(item.Bytes)
				}
				if meta != "" {
					label = fmt.Sprintf("#%d %s %s", idx, shortName, meta)
				} else {
					label = fmt.Sprintf("#%d %s", idx, shortName)
				}
			}

			tip := item.Name
			if item.Width > 0 && item.Height > 0 && item.Bytes > 0 {
				tip = fmt.Sprintf("%s (%d×%d · %s)", item.Name, item.Width, item.Height, FormatBytes(item.Bytes))
			} else if item.Bytes > 0 {
				tip = fmt.Sprintf("%s (%s)", item.Name, FormatBytes(item.Bytes))
			}

			viewerURI := rc.actURI("media/viewer/" + url.PathEscape(itemID))
			sb.writeRaw(rc.pal.Dim("["))
			sb.addPill(fmt.Sprintf("stage.item.%d", idx), label, rc.pal.Media, "", viewerURI, "", tip)
			sb.space()
			prevID := fmt.Sprintf("stage.preview.%d", idx)
			prevGlyph := rc.pal.FG(rc.pal.Accent, previewIcon)
			if rc.hovered == prevID {
				prevGlyph = applyHoverUnderline(rc.pal, prevGlyph)
			}
			sb.addHit(prevID, prevGlyph, "", viewerURI, "", "Preview "+item.Name)
			sb.space()
			rmURI := rc.actURI("stage/rm/" + url.PathEscape(itemID))
			rmID := fmt.Sprintf("stage.rm.%s", itemID)
			rmGlyph := rc.pal.FG(rc.pal.Critical, rc.icons.CloseX)
			if rc.hovered == rmID {
				rmGlyph = applyHoverUnderline(rc.pal, rmGlyph)
			}
			sb.addHit(rmID, rmGlyph, "", rmURI, "", "Remove staged image "+item.Name)
			sb.writeRaw(rc.pal.Dim("]"))
		}
		if len(rc.snap.StagedMedia) > 1 && rc.stage <= stage2Medium {
			sb.space()
			sb.addButton("stage.clear", rc.icons.CloseX+"All", rc.pal.Critical, "", rc.actURI("stage/clear"), "", "Clear all unpinned staged media")
		}
		if seg, ok := sb.finish(core.ElementMedia, 1, row); ok {
			out = append(out, seg)
		}
	}

	return out
}

func (rc *renderCtx) buildStash() []segment {
	// Signal-to-noise: hide empty stash
	if !rc.cfg.Display.ShowStash || len(rc.snap.Stashes) == 0 {
		return nil
	}
	latest := rc.snap.Stashes[0]
	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)

	popURI := rc.actURI("stash/pop/" + url.PathEscape(latest.ID))
	rmURI := rc.actURI("stash/rm/" + url.PathEscape(latest.ID))
	popLabel := rc.icons.Stash + " Pop"
	if rc.cfg.IconMode == core.IconModeASCII {
		popLabel = "Pop"
	}
	if len(rc.snap.Stashes) > 1 && rc.stage <= stage2Medium {
		sb.writeRaw(rc.pal.FG(rc.pal.Stash, fmt.Sprintf("%d ", len(rc.snap.Stashes))))
	}
	sb.addButton("stash.pop", popLabel, rc.pal.Stash, "", popURI, rmURI, fmt.Sprintf("Pop stashed draft %q", width.Truncate(latest.Text, 24, "…")))

	seg, ok := sb.finish(core.ElementStash, 2, rc.rowFor(core.ElementStash))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildPorts() []segment {
	// Signal-to-noise: hide empty ports
	if !rc.cfg.Display.ShowPorts || len(rc.snap.Transcript.DaemonPorts) == 0 || rc.preset == core.PresetZen {
		return nil
	}
	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)
	limit := len(rc.snap.Transcript.DaemonPorts)
	if limit > 3 {
		limit = 3
	}
	for i := 0; i < limit; i++ {
		dp := rc.snap.Transcript.DaemonPorts[i]
		if dp.Port <= 0 {
			continue
		}
		if sb.w > 0 {
			sb.space()
		}
		portURL := dp.URL
		if portURL == "" {
			portURL = fmt.Sprintf("http://localhost:%d", dp.Port)
		}
		lbl := fmt.Sprintf(":%d", dp.Port)
		if i == 0 && rc.icons.Port != "" && rc.stage <= stage2Medium {
			lbl = rc.icons.Port + lbl
		}
		id := fmt.Sprintf("port.%d", dp.Port)
		sb.addPill(id, lbl, rc.pal.OK, "", rc.actURI("drawer/toggle/tools"), rc.copyURI(portURL), portURL)
	}

	seg, ok := sb.finish(core.ElementPorts, 3, rc.rowFor(core.ElementPorts))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func (rc *renderCtx) buildControls() []segment {
	sb := newSegBuilder(rc.pal, rc.cfg, rc.hovered)

	// Active unexpired toast banner
	if msg := strings.TrimSpace(rc.snap.UI.ToastMessage); msg != "" {
		if rc.snap.UI.ToastExpiresAt == nil || rc.snap.UI.ToastExpiresAt.After(rc.now) {
			shortToast := width.Truncate(msg, 20, "…")
			sb.writeRaw(rc.pal.FG(rc.pal.OK, "["+rc.icons.ToolDone+" "+shortToast+"]"))
		}
	}

	showPreset := rc.cfg.Display.ShowPresetPill
	showTheme := rc.cfg.Display.ShowThemePill || rc.preset == core.PresetFull || rc.snap.UI.DockActive
	showDash := rc.stage <= stage2Medium

	if showPreset {
		if sb.w > 0 {
			sb.space()
		}
		pLabel := presetShortLabel(rc.preset)
		var btnText string
		if rc.stage >= stage3Narrow {
			btnText = rc.icons.Preset
		} else {
			btnText = fmt.Sprintf("%s %s %s", rc.icons.Preset, pLabel, rc.icons.CaretDown)
		}
		sb.addButton("ctrl.preset", btnText, rc.pal.Accent, "", rc.actURI("preset/next"), rc.actURI("drawer/toggle/theme"), "Cycle HUD preset (compact -> standard -> full)")
	}

	if showTheme && rc.stage <= stage2Medium {
		if sb.w > 0 {
			sb.space()
		}
		sb.addButton("ctrl.theme", rc.icons.Theme, rc.pal.Effort, "", rc.actURI("theme/next"), rc.actURI("drawer/toggle/theme"), "Cycle color theme ("+rc.pal.Name+")")
	}

	if showDash && rc.stage <= stage2Medium {
		if sb.w > 0 {
			sb.space()
		}
		sb.addButton("ctrl.dashboard", rc.icons.Dashboard, rc.pal.Model, "", rc.actURI("dashboard/open"), "", "Open interactive HUD Dashboard")
	}

	seg, ok := sb.finish(core.ElementControls, 0, rc.rowFor(core.ElementControls))
	if !ok {
		return nil
	}
	return []segment{seg}
}

func presetShortLabel(p core.Preset) string {
	switch p {
	case core.PresetZen:
		return "Zen"
	case core.PresetCompact:
		return "Compact"
	case core.PresetFull:
		return "Full"
	default:
		return "Std"
	}
}
