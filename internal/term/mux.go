package term

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

// Multiplexer identifies the active terminal multiplexer or programmable terminal.
type Multiplexer string

const (
	MuxNone    Multiplexer = "none"
	MuxTmux    Multiplexer = "tmux"
	MuxWezTerm Multiplexer = "wezterm"
	MuxKitty   Multiplexer = "kitty"
	MuxZellij  Multiplexer = "zellij"
)

// MuxInfo describes detected multiplexer capabilities and active pane IDs.
type MuxInfo struct {
	Kind         Multiplexer `json:"kind"`
	CallerPaneID string      `json:"caller_pane_id,omitempty"`
	DockPaneID   string      `json:"dock_pane_id,omitempty"`
	Socket       string      `json:"socket,omitempty"`
}

// DockSpawnResult describes the outcome of SpawnOrToggleDock / SpawnDockSplit.
type DockSpawnResult struct {
	Action       string      `json:"action"` // "spawned" | "closed"
	Multiplexer  Multiplexer `json:"multiplexer"`
	CallerPaneID string      `json:"caller_pane_id,omitempty"`
	DockPaneID   string      `json:"dock_pane_id,omitempty"`
	Rows         int         `json:"rows,omitempty"`
}

// CommandRunner executes external multiplexer CLI commands (replaceable in unit tests).
type CommandRunner func(ctx context.Context, name string, args ...string) (string, error)

// DefaultCommandRunner runs multiplexer commands with a strict timeout.
func DefaultCommandRunner(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("%s %v: %w (%s)", name, args, err, msg)
		}
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}

// PaneController orchestrates companion split panes, <2ms auto-refocus, dynamic
// drawer resizing, and floating popups across tmux, WezTerm, Kitty, and Zellij.
type PaneController struct {
	EnvLookup func(string) string
	Runner    CommandRunner
	Timeout   time.Duration
}

// ResolveTmuxBinary locates the tmux executable on PATH or standard macOS/Linux install paths.
// Returns "" when tmux is not installed.
func ResolveTmuxBinary() string {
	if p, err := exec.LookPath("tmux"); err == nil && strings.TrimSpace(p) != "" {
		return p
	}
	for _, cand := range []string{
		"/opt/homebrew/bin/tmux",
		"/usr/local/bin/tmux",
		"/usr/bin/tmux",
	} {
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && (info.Mode()&0o111) != 0 {
			return cand
		}
	}
	return ""
}

func (p *PaneController) tmuxBinary() string {
	if p != nil && p.Runner != nil {
		return "tmux"
	}
	if resolved := ResolveTmuxBinary(); resolved != "" {
		return resolved
	}
	return "tmux"
}

// DefaultPaneController returns a PaneController bound to os.Getenv and DefaultCommandRunner.
func DefaultPaneController() *PaneController {
	return &PaneController{
		EnvLookup: os.Getenv,
		Runner:    nil, // nil uses DefaultCommandRunner for sync calls and non-blocking Start+Wait for popups
		Timeout:   1500 * time.Millisecond,
	}
}

func (p *PaneController) env(key string) string {
	if p != nil && p.EnvLookup != nil {
		return strings.TrimSpace(p.EnvLookup(key))
	}
	return strings.TrimSpace(os.Getenv(key))
}

func (p *PaneController) run(timeout time.Duration, name string, args ...string) (string, error) {
	runner := DefaultCommandRunner
	if p != nil && p.Runner != nil {
		runner = p.Runner
	}
	if timeout <= 0 {
		if p != nil && p.Timeout > 0 {
			timeout = p.Timeout
		} else {
			timeout = 1500 * time.Millisecond
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return runner(ctx, name, args...)
}

// IsSafePaneID validates that id cannot inject flags or control bytes into multiplexer CLIs.
func IsSafePaneID(kind Multiplexer, id string) bool {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 64 || strings.HasPrefix(id, "-") {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c <= 0x20 || c >= 0x7f {
			return false
		}
	}
	switch kind {
	case MuxWezTerm, MuxKitty:
		for i := 0; i < len(id); i++ {
			if id[i] < '0' || id[i] > '9' {
				return false
			}
		}
		return true
	case MuxTmux:
		// Standard tmux pane IDs are `%<digits>`, window `@<digits>`, session `$<digits>`, or target names.
		for i := 0; i < len(id); i++ {
			c := id[i]
			ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
				c == '%' || c == '@' || c == '$' || c == ':' || c == '.' || c == '_' || c == '-'
			if !ok {
				return false
			}
		}
		return true
	default:
		for i := 0; i < len(id); i++ {
			c := id[i]
			ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
			if !ok {
				return false
			}
		}
		return true
	}
}

func sanitizePaneForKind(kind Multiplexer, id string) string {
	id = strings.TrimSpace(id)
	if !IsSafePaneID(kind, id) {
		return ""
	}
	return id
}

// DetectMultiplexer inspects environment variables for tmux, WezTerm, Kitty, or Zellij.
func DetectMultiplexer() MuxInfo {
	return DefaultPaneController().Detect()
}

// Detect inspects the controller's environment for multiplexer presence and validated pane IDs.
func (p *PaneController) Detect() MuxInfo {
	if tmuxEnv := p.env("TMUX"); tmuxEnv != "" {
		return MuxInfo{
			Kind:         MuxTmux,
			CallerPaneID: sanitizePaneForKind(MuxTmux, firstNonEmpty(p.env("AGY_PANE_ID"), p.env("TMUX_PANE"))),
			DockPaneID:   sanitizePaneForKind(MuxTmux, p.env("HUD_DOCK_PANE_ID")),
			Socket:       tmuxEnv,
		}
	}
	if wezPane := p.env("WEZTERM_PANE"); wezPane != "" || strings.EqualFold(p.env("TERM_PROGRAM"), "WezTerm") {
		return MuxInfo{
			Kind:         MuxWezTerm,
			CallerPaneID: sanitizePaneForKind(MuxWezTerm, firstNonEmpty(p.env("AGY_PANE_ID"), wezPane)),
			DockPaneID:   sanitizePaneForKind(MuxWezTerm, p.env("HUD_DOCK_PANE_ID")),
			Socket:       p.env("WEZTERM_UNIX_SOCKET"),
		}
	}
	if kittyWin := p.env("KITTY_WINDOW_ID"); kittyWin != "" && p.env("KITTY_LISTEN_ON") != "" {
		return MuxInfo{
			Kind:         MuxKitty,
			CallerPaneID: sanitizePaneForKind(MuxKitty, firstNonEmpty(p.env("AGY_PANE_ID"), kittyWin)),
			DockPaneID:   sanitizePaneForKind(MuxKitty, p.env("HUD_DOCK_PANE_ID")),
			Socket:       p.env("KITTY_LISTEN_ON"),
		}
	}
	if p.env("ZELLIJ") != "" || p.env("ZELLIJ_SESSION_NAME") != "" {
		return MuxInfo{
			Kind:         MuxZellij,
			CallerPaneID: sanitizePaneForKind(MuxZellij, firstNonEmpty(p.env("AGY_PANE_ID"), p.env("ZELLIJ_PANE_ID"))),
			DockPaneID:   sanitizePaneForKind(MuxZellij, p.env("HUD_DOCK_PANE_ID")),
		}
	}
	return MuxInfo{
		Kind:         MuxNone,
		CallerPaneID: sanitizePaneForKind(MuxNone, p.env("AGY_PANE_ID")),
		DockPaneID:   sanitizePaneForKind(MuxNone, p.env("HUD_DOCK_PANE_ID")),
	}
}

// SpawnOrToggleDock spawns a 2-row bottom companion split pane (or closes it if already active),
// recording $AGY_PANE_ID and $HUD_DOCK_PANE_ID in both environment and SessionUIState.
func SpawnOrToggleDock(binPath, sessionID string, rows int) (*DockSpawnResult, error) {
	return DefaultPaneController().SpawnOrToggleDock(binPath, sessionID, rows)
}

// SpawnDockSplit explicitly spawns a bottom companion split pane for `dock`.
func SpawnDockSplit(binPath, sessionID string, rows int) (*DockSpawnResult, error) {
	return DefaultPaneController().SpawnDockSplit(binPath, sessionID, rows)
}

// SpawnOrToggleDock toggles an existing dock pane off if active, otherwise spawns a new split.
func (p *PaneController) SpawnOrToggleDock(binPath, sessionID string, rows int) (*DockSpawnResult, error) {
	sessionID = core.SanitizeID(sessionID)
	statePath := core.SessionStatePath(sessionID)
	ui, ok := core.ReadJSONOptional(statePath, core.SessionUIState{})
	info := p.Detect()

	if ok && ui.DockActive && IsSafePaneID(info.Kind, ui.DockPaneID) {
		if err := p.closePane(info.Kind, ui.DockPaneID); err == nil {
			ui.DockActive = false
			ui.DockPID = 0
			ui.DockPaneID = ""
			ui.UpdatedAt = time.Now().UTC()
			_ = core.WriteJSONAtomic(statePath, ui)
			return &DockSpawnResult{
				Action:       "closed",
				Multiplexer:  info.Kind,
				CallerPaneID: ui.AgyPaneID,
			}, nil
		}
	}
	return p.SpawnDockSplit(binPath, sessionID, rows)
}

// SpawnDockSplit spawns the bottom companion split pane and records $AGY_PANE_ID & $HUD_DOCK_PANE_ID.
func (p *PaneController) SpawnDockSplit(binPath, sessionID string, rows int) (*DockSpawnResult, error) {
	if rows <= 0 {
		rows = 2
	}
	sessionID = core.SanitizeID(sessionID)
	if binPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		binPath = exe
	}

	info := p.Detect()
	callerID := info.CallerPaneID

	var dockPaneID string
	switch info.Kind {
	case MuxTmux:
		tmuxBin := p.tmuxBinary()
		if callerID == "" {
			out, _ := p.run(500*time.Millisecond, tmuxBin, "display-message", "-p", "#{pane_id}")
			callerID = sanitizePaneForKind(MuxTmux, out)
		}
		args := []string{
			"split-window", "-v", "-d",
			"-l", strconv.Itoa(rows),
			"-P", "-F", "#{pane_id}",
			"-e", "AGY_PANE_ID=" + callerID,
			"-e", "AGY_HUD_SESSION=" + sessionID,
			"--",
			binPath, "dock", "--session", sessionID, "--caller-pane", callerID,
		}
		out, err := p.run(1500*time.Millisecond, tmuxBin, args...)
		if err != nil {
			return nil, err
		}
		dockPaneID = sanitizePaneForKind(MuxTmux, out)
		if dockPaneID != "" {
			_, _ = p.run(400*time.Millisecond, tmuxBin, "setenv", "-g", "HUD_DOCK_PANE_ID", dockPaneID)
		}

	case MuxWezTerm:
		percent := clampInt(rows*4, 6, 35)
		args := []string{
			"cli", "split-pane", "--bottom",
			"--percent", strconv.Itoa(percent),
		}
		if callerID != "" {
			args = append(args, "--pane-id", callerID)
		}
		args = append(args, "--", binPath, "dock", "--session", sessionID, "--caller-pane", callerID)
		out, err := p.run(1500*time.Millisecond, "wezterm", args...)
		if err != nil {
			return nil, err
		}
		dockPaneID = sanitizePaneForKind(MuxWezTerm, out)
		if callerID != "" {
			_ = p.RefocusCallerPane(callerID)
		}

	case MuxKitty:
		args := []string{
			"@", "launch",
			"--location=hsplit",
			"--bias=12",
			"--dont-take-focus",
			"--env", "AGY_PANE_ID=" + callerID,
			"--env", "AGY_HUD_SESSION=" + sessionID,
			"--",
			binPath, "dock", "--session", sessionID, "--caller-pane", callerID,
		}
		out, err := p.run(1500*time.Millisecond, "kitten", args...)
		if err != nil {
			return nil, err
		}
		dockPaneID = sanitizePaneForKind(MuxKitty, out)

	case MuxZellij:
		args := []string{
			"run", "--direction", "down", "--close-on-exit", "--",
			binPath, "dock", "--session", sessionID, "--caller-pane", callerID,
		}
		_, err := p.run(1500*time.Millisecond, "zellij", args...)
		if err != nil {
			return nil, err
		}
		dockPaneID = "zellij-dock"
		_ = p.RefocusCallerPane(callerID)

	default:
		return nil, errors.New("term: companion dock split requires tmux, WezTerm, Kitty (remote control), or Zellij")
	}

	statePath := core.SessionStatePath(sessionID)
	ui, _ := core.ReadJSONOptional(statePath, core.SessionUIState{})
	ui.ConversationID = sessionID
	ui.DockActive = true
	ui.DockPaneID = dockPaneID
	ui.AgyPaneID = callerID
	ui.UpdatedAt = time.Now().UTC()
	_ = core.WriteJSONAtomic(statePath, ui)

	return &DockSpawnResult{
		Action:       "spawned",
		Multiplexer:  info.Kind,
		CallerPaneID: callerID,
		DockPaneID:   dockPaneID,
		Rows:         rows,
	}, nil
}

func (p *PaneController) closePane(kind Multiplexer, paneID string) error {
	if !IsSafePaneID(kind, paneID) {
		return fmt.Errorf("term: invalid pane ID %q", paneID)
	}
	switch kind {
	case MuxTmux:
		_, err := p.run(800*time.Millisecond, p.tmuxBinary(), "kill-pane", "-t", paneID)
		return err
	case MuxWezTerm:
		_, err := p.run(800*time.Millisecond, "wezterm", "cli", "kill-pane", "--pane-id", paneID)
		return err
	case MuxKitty:
		_, err := p.run(800*time.Millisecond, "kitten", "@", "close-window", "--match", "id:"+paneID)
		return err
	default:
		return errors.New("term: cannot close pane on unsupported multiplexer")
	}
}

// ResizePane dynamically adjusts the companion dock pane height (e.g. 2 rows collapsed <-> 10..14 rows expanded).
func ResizePane(rows int) error {
	return DefaultPaneController().ResizePane("", rows)
}

// ResizeDockPane is an alias for ResizePane matching ARCHITECTURE.md.
func ResizeDockPane(rows int) error {
	return ResizePane(rows)
}

// ResizePane resizes dockPaneID to target rows (computing a signed delta for WezTerm/Kitty).
func (p *PaneController) ResizePane(dockPaneID string, rows int) error {
	delta := rows - 2
	if rows <= 2 {
		delta = -10
	}
	return p.ResizePaneDelta(dockPaneID, rows, delta)
}

// ResizePaneDelta resizes dockPaneID using absolute targetRows on tmux and signed deltaRows
// on WezTerm (Up for expand / Down for shrink) and Kitty (--increment <signed_delta>).
func (p *PaneController) ResizePaneDelta(dockPaneID string, targetRows, deltaRows int) error {
	targetRows = clampInt(targetRows, 1, 30)
	info := p.Detect()
	if dockPaneID != "" && !IsSafePaneID(info.Kind, dockPaneID) {
		return fmt.Errorf("term: unsafe dock pane ID %q", dockPaneID)
	}
	target := firstNonEmpty(sanitizePaneForKind(info.Kind, dockPaneID), info.DockPaneID)

	switch info.Kind {
	case MuxTmux:
		if target == "" {
			target = sanitizePaneForKind(MuxTmux, p.env("TMUX_PANE"))
		}
		args := []string{"resize-pane"}
		if target != "" {
			args = append(args, "-t", target)
		}
		args = append(args, "-y", strconv.Itoa(targetRows))
		_, err := p.run(500*time.Millisecond, p.tmuxBinary(), args...)
		return err

	case MuxWezTerm:
		if deltaRows == 0 {
			return nil
		}
		dir := "Up"
		amt := deltaRows
		if deltaRows < 0 {
			dir = "Down"
			amt = -deltaRows
		}
		amt = clampInt(amt, 1, 30)
		args := []string{"cli", "adjust-pane-size", "--amount", strconv.Itoa(amt)}
		if target != "" {
			args = append(args, "--pane-id", target)
		}
		args = append(args, dir)
		_, err := p.run(500*time.Millisecond, "wezterm", args...)
		return err

	case MuxKitty:
		if deltaRows == 0 {
			return nil
		}
		deltaRows = clampInt(deltaRows, -30, 30)
		args := []string{"@", "resize-window", "--axis=vertical", "--increment=" + strconv.Itoa(deltaRows)}
		if target != "" {
			args = append(args, "--match", "id:"+target)
		}
		_, err := p.run(500*time.Millisecond, "kitten", args...)
		return err

	default:
		return nil
	}
}

// RefocusCallerPane returns keyboard focus to `agy`'s prompt pane in <2ms so clicking
// HUD pills or [×] image delete buttons NEVER steals focus from typing!
func RefocusCallerPane(paneID string) error {
	return DefaultPaneController().RefocusCallerPane(paneID)
}

// RefocusAgyPane is an alias for RefocusCallerPane matching ARCHITECTURE.md.
func RefocusAgyPane(agyPaneID string) error {
	return RefocusCallerPane(agyPaneID)
}

// RefocusCallerPane restores focus to validated paneID (or $AGY_PANE_ID) on the detected multiplexer.
func (p *PaneController) RefocusCallerPane(paneID string) error {
	info := p.Detect()
	if paneID != "" && !IsSafePaneID(info.Kind, paneID) {
		return fmt.Errorf("term: unsafe caller pane ID %q", paneID)
	}
	target := firstNonEmpty(sanitizePaneForKind(info.Kind, paneID), info.CallerPaneID)
	if target == "" && info.Kind != MuxZellij {
		return nil
	}

	switch info.Kind {
	case MuxTmux:
		_, err := p.run(250*time.Millisecond, p.tmuxBinary(), "select-pane", "-t", target)
		return err
	case MuxWezTerm:
		_, err := p.run(300*time.Millisecond, "wezterm", "cli", "activate-pane", "--pane-id", target)
		return err
	case MuxKitty:
		_, err := p.run(300*time.Millisecond, "kitten", "@", "focus-window", "--match", "id:"+target)
		return err
	case MuxZellij:
		_, err := p.run(300*time.Millisecond, "zellij", "action", "move-focus", "up")
		return err
	default:
		return nil
	}
}

// OpenPopup launches a floating modal overlay (88%x82% in tmux, overlay in Kitty, tab/pane in WezTerm).
func OpenPopup(binPath string, args ...string) error {
	return DefaultPaneController().OpenPopup(binPath, args...)
}

// OpenFloatingPopup is an alias for OpenPopup matching ARCHITECTURE.md.
func OpenFloatingPopup(binPath string, args ...string) error {
	return OpenPopup(binPath, args...)
}

// OpenPopup opens binPath with args in a multiplexer popup overlay without blocking or
// prematurely timing out an interactive tmux modal session.
func (p *PaneController) OpenPopup(binPath string, args ...string) error {
	if binPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		binPath = exe
	}
	info := p.Detect()

	switch info.Kind {
	case MuxTmux:
		tmuxBin := p.tmuxBinary()
		tmuxArgs := []string{"display-popup", "-E", "-w", "88%", "-h", "82%", "--", binPath}
		if len(args) == 0 {
			// Guarantee argc >= 2 so tmux execs binPath directly instead of /bin/sh -c splitting.
			tmuxArgs = append(tmuxArgs, "dashboard")
		} else {
			tmuxArgs = append(tmuxArgs, args...)
		}
		if p != nil && p.Runner != nil {
			_, err := p.run(5*time.Second, tmuxBin, tmuxArgs...)
			return err
		}
		// Non-blocking launch + async Wait reaper so `dock` never blocks or kills active popups!
		cmd := exec.Command(tmuxBin, tmuxArgs...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil

	case MuxKitty:
		kittyArgs := []string{"@", "launch", "--type=overlay", "--", binPath}
		kittyArgs = append(kittyArgs, args...)
		_, err := p.run(2*time.Second, "kitten", kittyArgs...)
		return err

	case MuxWezTerm:
		wezArgs := []string{"cli", "spawn", "--", binPath}
		wezArgs = append(wezArgs, args...)
		_, err := p.run(2*time.Second, "wezterm", wezArgs...)
		return err

	case MuxZellij:
		zjArgs := []string{"run", "--floating", "--close-on-exit", "--", binPath}
		zjArgs = append(zjArgs, args...)
		_, err := p.run(2*time.Second, "zellij", zjArgs...)
		return err

	default:
		return errors.New("term: floating popup requires tmux, Kitty, WezTerm, or Zellij")
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
