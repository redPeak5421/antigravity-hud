//go:build darwin || linux || freebsd || openbsd || netbsd

package actions
import ("os"; "path/filepath"; "strconv"; "syscall"; "testing"; "time"; "github.com/redpeak5421/antigravity-hud/internal/core")
func TestNotifyHostPIDSafetyAndDispatch(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp); t.Setenv("AGY_HUD_DISABLE_SIGWINCH", ""); orig := sendHostSIGWINCH; defer func() { sendHostSIGWINCH = orig }()
	var sigs []int; var seen core.SessionUIState; const cid = "conv-sig"; sendHostSIGWINCH = func(pid int) error { sigs = append(sigs, pid); seen, _ = core.ReadJSONOptional(core.SessionStatePath(cid), core.SessionUIState{}); return nil }
	for _, p := range []int{-1, 0, 1, os.Getpid()} { notifyHostPID(p) }; if len(sigs) != 0 { t.Fatal(sigs) }
	tgt := os.Getpid() + 50000; t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "1"); notifyHostPID(tgt); if len(sigs) != 0 { t.Fatal("disabled") }; t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "")
	_ = core.WriteJSONAtomic(core.SessionStatePath(cid), core.SessionUIState{ConversationID: cid, ActivePreset: core.PresetStandard, HostPID: tgt, UpdatedAt: time.Now().UTC()})
	if r, err := Dispatch("agy-hud://preset/next?s="+cid, ActionDeps{}); err != nil || r.ActivePreset != core.PresetFull || len(sigs) != 1 || sigs[0] != tgt || seen.ActivePreset != core.PresetFull { t.Fatalf("%+v %v %v %+v", r, err, sigs, seen) }
}
func TestNotifyActiveSessions(t *testing.T) {
	tmp := t.TempDir(); t.Setenv("PLUGIN_DATA", tmp); t.Setenv("AGY_HUD_DATA_DIR", tmp); t.Setenv("AGY_HUD_DISABLE_SIGWINCH", ""); orig := sendHostSIGWINCH; defer func() { sendHostSIGWINCH = orig }()
	base, dead := os.Getpid()+60000, os.Getpid()+60004; p1, p2, p3, got := base+1, base+2, base+3, map[int]int{}
	sendHostSIGWINCH = func(pid int) error { if pid == dead { return syscall.ESRCH }; got[pid]++; return nil }
	_ = core.WriteJSONAtomic(core.SessionStatePath("s1"), core.SessionUIState{ConversationID: "s1", HostPID: p1, DockPID: p2}); _ = core.WriteJSONAtomic(core.SessionStatePath("s2"), core.SessionUIState{ConversationID: "s2", HostPID: p1})
	_ = core.WriteJSONAtomic(core.SessionStatePath("s3"), core.SessionUIState{ConversationID: "s3", HostPID: os.Getpid()}); _ = core.WriteJSONAtomic(core.SnapshotCachePath("s1"), core.SessionUIState{HostPID: base + 99})
	sd := core.SessionStateDir(); livePF, deadPF, selfPF := filepath.Join(sd, "dock-"+strconv.Itoa(p3)+".pid"), filepath.Join(sd, "dock-"+strconv.Itoa(dead)+".pid"), filepath.Join(sd, "dock-"+strconv.Itoa(os.Getpid())+".pid")
	for _, f := range [][2]string{{livePF, strconv.Itoa(p3)}, {deadPF, strconv.Itoa(dead)}, {selfPF, strconv.Itoa(os.Getpid())}, {filepath.Join(sd, "dock-"+strconv.Itoa(p2)+".pid"), strconv.Itoa(p2)}} { _ = core.WriteBytesAtomic(f[0], []byte(f[1]+"\n"), 0o600) }
	if n := NotifyActiveSessions(); n != 3 || got[p1] != 1 || got[p2] != 1 || got[p3] != 1 || len(got) != 3 { t.Fatalf("n=%d got=%v", n, got) }
	if _, e := os.Stat(deadPF); !os.IsNotExist(e) { t.Fatal("stale dead dock pidfile not removed") }; if _, e := os.Stat(livePF); e != nil { t.Fatal("live pidfile removed") }; if _, e := os.Stat(selfPF); e != nil { t.Fatal("self pidfile removed") }
	t.Setenv("AGY_HUD_DISABLE_SIGWINCH", "1"); if n := NotifyActiveSessions(); n != 0 { t.Fatalf("disabled n=%d", n) }
}
