//go:build darwin || linux

package actions
import ("os"; "testing"; "time"; "github.com/redpeak5421/antigravity-hud/internal/core")
func TestNotifyHostPIDSafetyAndDispatch(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("AGY_HUD_DISABLE_SIGWINCH", ""); orig := sendHostSIGWINCH; defer func() { sendHostSIGWINCH = orig }()
	var sigs []int; var seen core.SessionUIState; const cid = "conv-sig"; sendHostSIGWINCH = func(pid int) error { sigs = append(sigs, pid); seen, _ = core.ReadJSONOptional(core.SessionStatePath(cid), core.SessionUIState{}); return nil }
	for _, p := range []int{-1, 0, 1, os.Getpid()} { notifyHostPID(p) }; if len(sigs) != 0 { t.Fatal(sigs) }
	tgt := os.Getpid() + 50000; t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "1"); notifyHostPID(tgt); if len(sigs) != 0 { t.Fatal("disabled") }; t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "")
	_ = core.WriteJSONAtomic(core.SessionStatePath(cid), core.SessionUIState{ConversationID: cid, ActivePreset: core.PresetStandard, HostPID: tgt, UpdatedAt: time.Now().UTC()})
	if r, err := Dispatch("agy-hud://preset/next?s="+cid, ActionDeps{}); err != nil || r.ActivePreset != core.PresetFull || len(sigs) != 1 || sigs[0] != tgt || seen.ActivePreset != core.PresetFull { t.Fatalf("%+v %v %v %+v", r, err, sigs, seen) }
}
