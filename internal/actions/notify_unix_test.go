//go:build darwin || linux

package actions

import (
	"os"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestNotifyHostPIDSafetyAndDispatch(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "")

	orig := sendHostSIGWINCH
	defer func() { sendHostSIGWINCH = orig }()

	var signaled []int
	var stateSeenAtSignal core.SessionUIState
	const convID = "conv-sigwinch-test"

	sendHostSIGWINCH = func(pid int) error {
		signaled = append(signaled, pid)
		ui, _ := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
		stateSeenAtSignal = ui
		return nil
	}

	// Safety guards: never signal <= 1 or self.
	for _, unsafePID := range []int{-42, -1, 0, 1, os.Getpid()} {
		notifyHostPID(unsafePID)
	}
	if len(signaled) != 0 {
		t.Fatalf("unsafe PIDs triggered SIGWINCH: %v", signaled)
	}

	// Explicit env disable guard.
	targetPID := os.Getpid() + 50000
	t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "1")
	notifyHostPID(targetPID)
	if len(signaled) != 0 {
		t.Fatalf("AGY_HUD_DISABLE_SIGWINCH=1 failed to suppress SIGWINCH: %v", signaled)
	}
	t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "")

	// Seed SessionUIState with HostPID and verify mutateSessionUI writes state BEFORE signaling!
	if err := core.WriteJSONAtomic(core.SessionStatePath(convID), core.SessionUIState{
		ConversationID: convID,
		ActivePreset:   core.PresetStandard,
		HostPID:        targetPID,
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	d := NewDispatcher(ActionDeps{})
	res, err := d.Dispatch("agy-hud://preset/next?s=" + convID)
	if err != nil || !res.Handled || res.ActivePreset != core.PresetFull {
		t.Fatalf("Dispatch preset/next failed: res=%+v err=%v", res, err)
	}
	if len(signaled) != 1 || signaled[0] != targetPID {
		t.Fatalf("expected single SIGWINCH to %d, got %v", targetPID, signaled)
	}
	if stateSeenAtSignal.ActivePreset != core.PresetFull {
		t.Fatalf("expected SessionUIState written atomically before SIGWINCH; saw preset=%q", stateSeenAtSignal.ActivePreset)
	}
}
