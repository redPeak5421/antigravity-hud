package actions

import (
	"context"; "errors"; "os"; "path/filepath"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/config"; "github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestDispatcherRoutesFallbackAndIsolation(t *testing.T) {
	tmp, now, cid := t.TempDir(), time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), "conv-act-1"
	for _, kv := range [][2]string{{"AGY_HUD_DATA_DIR", tmp}, {"AGY_HUD_CONFIG", ""}, {"PLUGIN_DATA", tmp}, {"ANTIGRAVITY_APP_DATA_DIR", tmp}, {"AGY_HUD_SESSION", ""}, {"AGY_HUD_WRAP_ID", ""}} { t.Setenv(kv[0], kv[1]) }
	shot, secret, upDir := filepath.Join(tmp, "shot.png"), filepath.Join(tmp, "id_rsa"), filepath.Join(core.BrainDir(cid), ".user_uploaded")
	_ = os.MkdirAll(upDir, 0o700); p1, p2 := filepath.Join(upDir, "u1.png"), filepath.Join(upDir, "u2.png")
	for _, f := range []string{shot, secret, p1, p2} { _ = os.WriteFile(f, []byte("x"), 0o600) }
	_ = core.WriteJSONAtomic(core.PrimaryUserConfigPath(), map[string]any{"theme": "nord", "preferredEditor": "zed"})
	_ = core.WriteJSONAtomic(core.StashesIndexPath(), []core.StashEntry{{ID: "st-1", Text: "draft", CreatedAt: now}, {ID: "st-2", Text: "d2", CreatedAt: now}})
	_ = core.WriteJSONCompactAtomic(core.SnapshotCachePath(cid), core.HudSnapshot{ConversationID: cid, SessionID: cid, Config: core.DefaultConfig(), SessionMedia: []core.SessionMediaItem{{ID: "up-u1.png", Name: "u1.png", Path: p1, Source: "pasted"}, {ID: "up-u2.png", Name: "u2.png", Path: p2, Source: "pasted"}}})
	var clipClr, clipPrev bool; var clipOpt, turn int; var dashID, copied string; var ext []string
	d := NewDispatcher(ActionDeps{Now: func() time.Time { return now }, ClearClipboard: func() error { clipClr = true; return nil }, OptimizeClipboard: func(n int) error { clipOpt = n; return nil }, PreviewClipboard: func() error { clipPrev = true; return nil }, RestoreCheckpoint: func(_, _ string, n int) error { turn = n; return nil }, OpenDashboard: func(id string) error { dashID = id; return nil }, CopyText: func(s string) error { copied = s; return nil }, OpenExternalURI: func(u string) error { ext = append(ext, u); return nil }})
	must := func(uri string) Result { r, err := d.Dispatch(uri); if err != nil || !r.Handled { t.Fatalf("Dispatch(%s): %+v %v", uri, r, err) }; return r }
	if r := must("agy-hud://preset/set/compact?s=" + cid); r.ActivePreset != core.PresetCompact { t.Fatal(r) }; if r := must("agy-hud://preset/next?s=" + cid); r.ActivePreset != core.PresetStandard { t.Fatal(r) }
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath(cid), core.SessionUIState{}); !ok || ui.ToastExpiresAt == nil || !ui.ToastExpiresAt.Equal(now.Add(DefaultToastTTL)) { t.Fatal(ui) }
	if r := must("agy-hud://theme/set/grok-neon?s=" + cid); r.ActiveTheme != "grok-neon" { t.Fatal(r) }; if r := must("agy-hud://theme/next?s=" + cid); r.ActiveTheme != "catppuccin" { t.Fatal(r) }
	if r := must("agy-hud://lang/set/zh-CN?s=" + cid); r.ActiveLanguage != "zh-CN" { t.Fatal(r) }; if r := must("agy-hud://lang/next?s=" + cid); r.ActiveLanguage != "zh-TW" { t.Fatal(r) }; if r := must("agy-hud://language/jp?s=" + cid); r.ActiveLanguage != "ja" { t.Fatal(r) }
	var cfgM map[string]any; if core.ReadJSONSafe(core.PrimaryUserConfigPath(), &cfgM) != nil || cfgM["language"] != "ja" || cfgM["theme"] != "catppuccin" || cfgM["preset"] != "standard" || cfgM["preferredEditor"] != "zed" { t.Fatal(cfgM) }
	_ = core.WriteJSONAtomic(core.PrimaryUserConfigPath(), core.DefaultConfig()); must("agy-hud://preset/set/full?s=" + cid); if lc := config.Load(""); lc.Preset != core.PresetFull || !lc.Display.ShowThemePill || !lc.Display.ShowTokenBreakdown { t.Fatalf("full preset config: %+v", lc) }
	if r := must("agy-hud://drawer/toggle/usage?s=" + cid); r.OpenDrawer != core.DrawerQuota || !r.DrawerChanged { t.Fatal(r) }; if r := must("agy-hud://drawer/toggle/limits?s=" + cid); r.OpenDrawer != core.DrawerNone { t.Fatal(r) }
	must("agy-hud://clip/clear?s=" + cid); must("agy-hud://clip/optimize?s=" + cid); must("agy-hud://clip/preview?s=" + cid); if !clipClr || clipOpt != 1280 || !clipPrev { t.Fatal("clip") }
	must("agy-hud://stage/add-screenshot?path=" + shot + "&s=" + cid); if r := must("agy-hud://stage/pin/img-1?s=" + cid); !strings.HasPrefix(r.Toast, "Pinned ") { t.Fatal(r) }; if r := must("agy-hud://stage/pin/img-1?s=" + cid); !strings.HasPrefix(r.Toast, "Unpinned ") { t.Fatal(r) }
	must("agy-hud://stage/rm/img-1?s=" + cid); must("agy-hud://stage/clear?s=" + cid); for _, bad := range []string{"agy-hud://stage/add-screenshot?path=" + secret + "&s=" + cid, "agy-hud://stage/add-screenshot?path=" + tmp + "&s=" + cid, "javascript:alert(1)"} { if _, err := d.Dispatch(bad); err == nil { t.Fatalf("accepted %s", bad) } }
	must("agy-hud://media/preview/up-u1.png?s=" + cid); must("agy-hud://media/preview/up-u1.png?s=" + cid); must("agy-hud://media/rm/up-u1.png?s=" + cid); must("agy-hud://media/clear?s=" + cid); if _, e1 := os.Stat(p1); !os.IsNotExist(e1) { t.Fatal("p1") }; if _, e2 := os.Stat(p2); !os.IsNotExist(e2) { t.Fatal("p2") }
	must("agy-hud://checkpoint/undo/7?s=" + cid); must("agy-hud://stash/pop/st-1?s=" + cid); must("agy-hud://stash/rm/st-2?s=" + cid); if turn != 7 || copied != "draft" || len(loadStashes()) != 0 { t.Fatal("chk/stash") }
	if r := must("agy-hud://dashboard/open/media?s=" + cid); dashID != cid || r.DashboardTab != 3 { t.Fatal(r) }; must("agy-hud://copy?text=feat%2Fhud&s=" + cid); if copied != "feat/hud" { t.Fatal(copied) }
	for _, u := range []string{"cursor://file/a.go:1", "https://example.com", BuildEditorURI("vscode", "/tmp/My #1? Dir/a.go", 9)} { must(u) }; if len(ext) != 3 { t.Fatal(ext) }
	dNoMux := NewDispatcher(ActionDeps{Now: func() time.Time { return now }, PaneCtl: &term.PaneController{EnvLookup: func(string) string { return "" }}, OpenDashboard: func(string) error { return errors.New("no mux") }})
	if r, err := dNoMux.Dispatch("agy-hud://dashboard/open?s=" + cid); err != nil || r.OpenDrawer != core.DrawerQuota { t.Fatalf("dash fallback: %+v %v", r, err) }
	if r, err := dNoMux.Dispatch("agy-hud://clip/preview?s=" + cid); err != nil || r.OpenDrawer != core.DrawerMedia { t.Fatalf("clip fallback: %+v %v", r, err) }
	var popArgs []string; dMux := NewDispatcher(ActionDeps{BinPath: "/bin/hud", PaneCtl: &term.PaneController{EnvLookup: func(k string) string { if k == "TMUX" { return "/tmp/t,1,0" }; return "" }, Runner: func(_ context.Context, _ string, a ...string) (string, error) { popArgs = a; return "", nil }}})
	if r, err := dMux.Dispatch("agy-hud://media/viewer/img-42?s=" + cid); err != nil || r.RefocusNeeded || !strings.Contains(strings.Join(popArgs, " "), "--item img-42") { t.Fatalf("mux viewer: %+v %v %v", r, popArgs, err) }
	_ = core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{ConversationID: "foreign", ProjectDir: "/foreign"})
	if ResolveSessionID("") != "foreign" || resolveProjectDir("pending-x") == "/foreign" { t.Fatal("standalone iso") }
	t.Setenv("AGY_HUD_WRAP_ID", "w77"); if ResolveSessionID("") != "pending-w77" || resolveProjectDir("pending-w77") == "/foreign" { t.Fatal("wrap iso") }
	_ = core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("w77"), core.LatestSessionPointer{ConversationID: "own-77", ProjectDir: "/own"}); if ResolveSessionID("") != "own-77" || resolveProjectDir("own-77") != "/own" { t.Fatal("wrap bound") }
	badPid := filepath.Join(core.SessionStateDir(), "dock-0.pid"); _ = core.WriteBytesAtomic(badPid, []byte("0\n"), 0o600); t.Setenv("AGY_HUD_DISABLE_SIGWINCH", ""); _ = NotifyActiveSessions()
	if _, err := os.Stat(badPid); !os.IsNotExist(err) { t.Fatal("expected dock-0.pid cleanup") }
}

func TestOpenDirectoryAction(t *testing.T) {
	tmp := t.TempDir()
	for _, kv := range [][2]string{{"AGY_HUD_DATA_DIR", tmp}, {"PLUGIN_DATA", tmp}, {"ANTIGRAVITY_APP_DATA_DIR", tmp}, {"AGY_HUD_DISABLE_SIGWINCH", "1"}} { t.Setenv(kv[0], kv[1]) }
	subDir := filepath.Join(tmp, "work dir")
	if err := os.MkdirAll(subDir, 0o700); err != nil { t.Fatal(err) }
	subFile := filepath.Join(subDir, "notes.txt")
	if err := os.WriteFile(subFile, []byte("ok"), 0o600); err != nil { t.Fatal(err) }

	var opened []string
	d := NewDispatcher(ActionDeps{
		DisableSIGWINCH: true,
		OpenDirectory:   func(dir string) error { opened = append(opened, dir); return nil },
	})
	for _, uri := range []string{
		"agy-hud://open-dir?path=" + strings.ReplaceAll(subDir, " ", "%20") + "&s=c1",
		"agy-hud://folder?path=" + strings.ReplaceAll(subFile, " ", "%20") + "&s=c1",
		"agy-hud://project/open?dir=" + strings.ReplaceAll(subDir, " ", "%20") + "&s=c1",
	} {
		r, err := d.Dispatch(uri)
		if err != nil || !r.Handled || r.RefocusNeeded { t.Fatalf("Dispatch(%s): %+v %v", uri, r, err) }
	}
	if len(opened) != 3 || opened[0] != subDir || opened[1] != subDir || opened[2] != subDir {
		t.Fatalf("unexpected opened dirs: %#v (want 3x %q)", opened, subDir)
	}
	for _, bad := range []string{
		"agy-hud://open-dir?path=/definitely/does/not/exist/agy-hud-test",
		"agy-hud://open-dir?path=bad%0Adir",
		"agy-hud://project/unknown?dir=" + subDir,
	} {
		if _, err := d.Dispatch(bad); err == nil { t.Fatalf("expected error for %s", bad) }
	}
}

func TestToastClearAndExpireIfDue(t *testing.T) {
	tmp, now, cid := t.TempDir(), time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC), "conv-toast"
	for _, kv := range [][2]string{{"AGY_HUD_DATA_DIR", tmp}, {"PLUGIN_DATA", tmp}, {"ANTIGRAVITY_APP_DATA_DIR", tmp}, {"AGY_HUD_DISABLE_SIGWINCH", "1"}} { t.Setenv(kv[0], kv[1]) }
	d := NewDispatcher(ActionDeps{Now: func() time.Time { return now }, DisableSIGWINCH: true, CopyText: func(string) error { return nil }})
	if _, err := d.Dispatch("agy-hud://copy?text=hello&s=" + cid); err != nil { t.Fatal(err) }
	// Not expired yet at now + 1s
	if ExpireToastIfDue(cid, now.Add(time.Second)) { t.Fatal("should not expire before DefaultToastTTL") }
	// Explicit click-to-dismiss via agy-hud://toast/clear
	if r, err := d.Dispatch("agy-hud://toast/clear?s=" + cid); err != nil || !r.Handled { t.Fatalf("toast/clear: %+v %v", r, err) }
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath(cid), core.SessionUIState{}); !ok || ui.ToastMessage != "" || ui.ToastExpiresAt != nil { t.Fatalf("toast not cleared: %+v", ui) }
	// Re-trigger and expire after DefaultToastTTL
	if _, err := d.Dispatch("agy-hud://copy?text=world&s=" + cid); err != nil { t.Fatal(err) }
	if !ExpireToastIfDue(cid, now.Add(DefaultToastTTL+time.Millisecond)) { t.Fatal("expected ExpireToastIfDue to clear expired toast") }
	if ui, ok := core.ReadJSONOptional(core.SessionStatePath(cid), core.SessionUIState{}); !ok || ui.ToastMessage != "" || ui.ToastExpiresAt != nil { t.Fatalf("toast not expired: %+v", ui) }
}
