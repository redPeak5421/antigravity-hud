package actions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redpeak5421/antigravity-hud/internal/core"
	"github.com/redpeak5421/antigravity-hud/internal/term"
)

func TestDispatcherAllCanonicalURIs(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)

	fixedNow := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	const convID = "conv-test-1"

	// Seed a screenshot file and staged media + stash for fallback tests.
	shotPath := filepath.Join(tmp, "screen.png")
	if err := os.WriteFile(shotPath, []byte("fake-png-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := core.WriteJSONAtomic(core.StashesIndexPath(), []core.StashEntry{
		{ID: "st-1", Text: "draft prompt", CreatedAt: fixedNow},
		{ID: "st-2", Text: "second draft", CreatedAt: fixedNow},
	}); err != nil {
		t.Fatal(err)
	}

	var (
		clipCleared    bool
		clipOptimized  int
		clipPreviewed  bool
		restoredTurn   int
		dashboardOpened string
		copiedText     string
		openedExternal []string
	)

	d := NewDispatcher(ActionDeps{
		Now:               func() time.Time { return fixedNow },
		ClearClipboard:    func() error { clipCleared = true; return nil },
		OptimizeClipboard: func(maxEdge int) error { clipOptimized = maxEdge; return nil },
		PreviewClipboard:  func() error { clipPreviewed = true; return nil },
		RestoreCheckpoint: func(_, _ string, turn int) error { restoredTurn = turn; return nil },
		OpenDashboard:     func(id string) error { dashboardOpened = id; return nil },
		CopyText:          func(txt string) error { copiedText = txt; return nil },
		OpenExternalURI:   func(uri string) error { openedExternal = append(openedExternal, uri); return nil },
	})

	// 1. preset/set & preset/next
	res, err := d.Dispatch("agy-hud://preset/set/compact?s=" + convID)
	if err != nil || res.ActivePreset != core.PresetCompact {
		t.Fatalf("preset/set/compact: res=%+v err=%v", res, err)
	}
	res, err = d.Dispatch("agy-hud://preset/next?s=" + convID)
	if err != nil || res.ActivePreset != core.PresetStandard {
		t.Fatalf("preset/next: res=%+v err=%v", res, err)
	}

	// Verify 3s toast persisted in SessionUIState
	ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if !ok || ui.ToastExpiresAt == nil || !ui.ToastExpiresAt.Equal(fixedNow.Add(DefaultToastTTL)) {
		t.Fatalf("expected 3s toast expiry in SessionUIState, got %+v", ui)
	}

	// 2. theme/set & theme/next
	res, err = d.Dispatch("agy-hud://theme/set/grok-neon?s=" + convID)
	if err != nil || res.ActiveTheme != "grok-neon" {
		t.Fatalf("theme/set: res=%+v err=%v", res, err)
	}
	res, err = d.Dispatch("agy-hud://theme/next?s=" + convID)
	if err != nil || res.ActiveTheme != "catppuccin" {
		t.Fatalf("theme/next: res=%+v err=%v", res, err)
	}

	// 3. drawer/toggle/<kind> & toggle-off & drawer/close
	res, err = d.Dispatch("agy-hud://drawer/toggle/context?s=" + convID)
	if err != nil || res.OpenDrawer != core.DrawerContext || !res.DrawerChanged {
		t.Fatalf("drawer/toggle/context (open): res=%+v err=%v", res, err)
	}
	res, err = d.Dispatch("agy-hud://drawer/toggle/context?s=" + convID)
	if err != nil || res.OpenDrawer != core.DrawerNone || !res.DrawerChanged {
		t.Fatalf("drawer/toggle/context (toggle close): res=%+v err=%v", res, err)
	}
	_, _ = d.Dispatch("agy-hud://drawer/toggle/media?s=" + convID)
	res, err = d.Dispatch("agy-hud://drawer/close?s=" + convID)
	if err != nil || res.OpenDrawer != core.DrawerNone {
		t.Fatalf("drawer/close: res=%+v err=%v", res, err)
	}

	// 4. clip/clear, clip/optimize, clip/preview
	if _, err := d.Dispatch("agy-hud://clip/clear?s=" + convID); err != nil || !clipCleared {
		t.Fatalf("clip/clear failed: err=%v cleared=%v", err, clipCleared)
	}
	if _, err := d.Dispatch("agy-hud://clip/optimize?s=" + convID); err != nil || clipOptimized != 1280 {
		t.Fatalf("clip/optimize failed: err=%v edge=%d", err, clipOptimized)
	}
	if _, err := d.Dispatch("agy-hud://clip/preview?s=" + convID); err != nil || !clipPreviewed {
		t.Fatalf("clip/preview failed: err=%v previewed=%v", err, clipPreviewed)
	}

	// 5. stage/add-screenshot, stage/rm/<id>, stage/clear
	if _, err := d.Dispatch("agy-hud://stage/add-screenshot?path=" + shotPath + "&s=" + convID); err != nil {
		t.Fatalf("stage/add-screenshot: %v", err)
	}
	if _, err := d.Dispatch("agy-hud://stage/add-screenshot?path=" + shotPath + "&s=" + convID); err != nil {
		t.Fatalf("stage/add-screenshot #2: %v", err)
	}
	if items := loadStagedItems(convID); len(items) != 2 {
		t.Fatalf("staged items count = %d, want 2", len(items))
	}
	if _, err := d.Dispatch("agy-hud://stage/rm/img-1?s=" + convID); err != nil {
		t.Fatalf("stage/rm/img-1: %v", err)
	}
	if items := loadStagedItems(convID); len(items) != 1 {
		t.Fatalf("staged items after rm = %d, want 1", len(items))
	}
	if _, err := d.Dispatch("agy-hud://stage/clear?s=" + convID); err != nil {
		t.Fatalf("stage/clear: %v", err)
	}
	if items := loadStagedItems(convID); len(items) != 0 {
		t.Fatalf("staged items after clear = %d, want 0", len(items))
	}

	// 6. checkpoint/undo/<turn>
	if _, err := d.Dispatch("agy-hud://checkpoint/undo/7?s=" + convID); err != nil || restoredTurn != 7 {
		t.Fatalf("checkpoint/undo/7: err=%v turn=%d", err, restoredTurn)
	}

	// 7. stash/pop/<id> & stash/rm/<id>
	if _, err := d.Dispatch("agy-hud://stash/pop/st-1?s=" + convID); err != nil || copiedText != "draft prompt" {
		t.Fatalf("stash/pop/st-1: err=%v copied=%q", err, copiedText)
	}
	if _, err := d.Dispatch("agy-hud://stash/rm/st-2?s=" + convID); err != nil {
		t.Fatalf("stash/rm/st-2: %v", err)
	}
	if rem := loadStashes(); len(rem) != 0 {
		t.Fatalf("remaining stashes = %d, want 0", len(rem))
	}

	// 8. dashboard/open & copy
	if _, err := d.Dispatch("agy-hud://dashboard/open?s=" + convID); err != nil || dashboardOpened != convID {
		t.Fatalf("dashboard/open: err=%v id=%q", err, dashboardOpened)
	}
	if _, err := d.Dispatch("agy-hud://copy?text=feat%2Fhud-branch&s=" + convID); err != nil || copiedText != "feat/hud-branch" {
		t.Fatalf("copy: err=%v copied=%q", err, copiedText)
	}

	// 9. IDE & browser deep-links
	for _, deepLink := range []string{
		"cursor://file/Users/dev/app/main.go:42",
		"vscode://file/Users/dev/app/main.go:10",
		"zed://file/Users/dev/app/main.go:5",
		"file:///Users/dev/app/README.md",
		"https://github.com/redpeak5421/antigravity-hud",
	} {
		if _, err := d.Dispatch(deepLink); err != nil {
			t.Fatalf("deepLink %q failed: %v", deepLink, err)
		}
	}
	if len(openedExternal) != 5 {
		t.Fatalf("openedExternal count = %d, want 5", len(openedExternal))
	}

	u := BuildEditorURI("cursor", "/tmp/demo.go", 88)
	if !strings.HasPrefix(u, "cursor://file/") || !strings.HasSuffix(u, ":88") {
		t.Errorf("BuildEditorURI = %q", u)
	}

	// 10. Tricky file paths with spaces, #, and ? survive BuildEditorURI + Dispatch
	tricky := BuildEditorURI("vscode", "/Users/Jane Doe/My #1? Project/main.go", 42)
	if _, err := d.Dispatch(tricky); err != nil {
		t.Fatalf("Dispatch tricky BuildEditorURI %q failed: %v", tricky, err)
	}

	// 11. stage/add-screenshot MUST reject non-image files (e.g. ssh keys, .txt, dirs)
	secretPath := filepath.Join(tmp, "id_rsa")
	if err := os.WriteFile(secretPath, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Dispatch("agy-hud://stage/add-screenshot?path=" + secretPath + "&s=" + convID); err == nil {
		t.Fatal("expected stage/add-screenshot to reject non-image secret file")
	}
	if _, err := d.Dispatch("agy-hud://stage/add-screenshot?path=" + tmp + "&s=" + convID); err == nil {
		t.Fatal("expected stage/add-screenshot to reject directory")
	}
}

func TestMediaInTUIPreviewDeleteClearAndClipPreviewNoExternalOpen(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_WRAP_ID", "")

	const convID = "conv-media-act"
	uploadedDir := filepath.Join(core.BrainDir(convID), ".user_uploaded")
	if err := os.MkdirAll(uploadedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(uploadedDir, "uploaded_media_1.png")
	p2 := filepath.Join(uploadedDir, "uploaded_media_2.png")
	if err := os.WriteFile(p1, []byte("png1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("png2"), 0o600); err != nil {
		t.Fatal(err)
	}

	seedSnap := core.HudSnapshot{
		ConversationID: convID,
		SessionID:      convID,
		SessionMedia: []core.SessionMediaItem{
			{ID: "up-uploaded_media_1.png", Name: "uploaded_media_1.png", Path: p1, Source: "pasted"},
			{ID: "up-uploaded_media_2.png", Name: "uploaded_media_2.png", Path: p2, Source: "pasted"},
		},
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seedSnap); err != nil {
		t.Fatal(err)
	}

	var externalCalls []string
	d := NewDispatcher(ActionDeps{
		OpenExternalURI: func(uri string) error {
			externalCalls = append(externalCalls, uri)
			return nil
		},
	})

	// 1. media/preview/<id> opens DrawerMedia & sets PreviewMediaID (zero external open!)
	res, err := d.Dispatch("agy-hud://media/preview/up-uploaded_media_1.png?s=" + convID)
	if err != nil || res.OpenDrawer != core.DrawerMedia || !res.DrawerChanged {
		t.Fatalf("media/preview open failed: res=%+v err=%v", res, err)
	}
	ui, _ := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if ui.OpenDrawer != core.DrawerMedia || ui.PreviewMediaID != "up-uploaded_media_1.png" {
		t.Fatalf("unexpected SessionUIState after media/preview: %+v", ui)
	}

	// Clicking same preview ID again toggles DrawerMedia closed cleanly.
	res, err = d.Dispatch("agy-hud://media/preview/up-uploaded_media_1.png?s=" + convID)
	if err != nil || res.OpenDrawer != core.DrawerNone || !res.DrawerChanged {
		t.Fatalf("media/preview toggle-off failed: res=%+v err=%v", res, err)
	}

	// 2. media/rm/<id> deletes file in .user_uploaded/, updates snapshot, clears PreviewMediaID, sets toast!
	_, _ = d.Dispatch("agy-hud://media/preview/up-uploaded_media_1.png?s=" + convID)
	res, err = d.Dispatch("agy-hud://media/rm/up-uploaded_media_1.png?s=" + convID)
	if err != nil || !res.Handled || res.Toast != "Deleted image [×]" {
		t.Fatalf("media/rm failed: res=%+v err=%v", res, err)
	}
	if _, statErr := os.Stat(p1); !os.IsNotExist(statErr) {
		t.Fatalf("expected %s deleted via media/rm", p1)
	}
	if _, statErr := os.Stat(p2); statErr != nil {
		t.Fatalf("expected %s untouched after deleting #1: %v", p2, statErr)
	}
	uiAfterRm, _ := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if uiAfterRm.PreviewMediaID != "" {
		t.Fatalf("expected PreviewMediaID cleared after deleting active preview, got %q", uiAfterRm.PreviewMediaID)
	}
	var snapAfterRm core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snapAfterRm); err != nil || len(snapAfterRm.SessionMedia) != 1 {
		t.Fatalf("expected 1 SessionMedia item remaining in snapshot cache, got %+v (err=%v)", snapAfterRm.SessionMedia, err)
	}

	// 3. media/clear removes remaining uploaded images cleanly!
	res, err = d.Dispatch("agy-hud://media/clear?s=" + convID)
	if err != nil || !res.Handled {
		t.Fatalf("media/clear failed: res=%+v err=%v", res, err)
	}
	if _, statErr := os.Stat(p2); !os.IsNotExist(statErr) {
		t.Fatalf("expected %s deleted via media/clear", p2)
	}

	// 4. clip/preview with nil PreviewClipboard dep opens DrawerMedia in-TUI and NEVER calls openExternal!
	res, err = d.Dispatch("agy-hud://clip/preview?s=" + convID)
	if err != nil || !res.Handled {
		t.Fatalf("clip/preview failed: res=%+v err=%v", res, err)
	}
	if len(externalCalls) != 0 {
		t.Fatalf("expected ZERO external open calls from in-TUI media/clip actions, got %v", externalCalls)
	}
}

func TestDashboardOpenStandaloneFallbackAndQuotaDrawerAliases(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_WRAP_ID", "")

	const convID = "conv-dash-fallback"

	// 1. drawer/toggle/quota, usage, limits all normalize to core.DrawerQuota.
	dNoMux := NewDispatcher(ActionDeps{
		PaneCtl: &term.PaneController{
			EnvLookup: func(string) string { return "" },
		},
	})
	for _, alias := range []string{"quota", "usage", "limits"} {
		res, err := dNoMux.Dispatch("agy-hud://drawer/toggle/" + alias + "?s=" + convID)
		if err != nil || !res.Handled || res.OpenDrawer != core.DrawerQuota || !res.DrawerChanged {
			t.Fatalf("drawer/toggle/%s open: res=%+v err=%v", alias, res, err)
		}
		res2, err := dNoMux.Dispatch("agy-hud://drawer/toggle/" + alias + "?s=" + convID)
		if err != nil || !res2.Handled || res2.OpenDrawer != core.DrawerNone || !res2.DrawerChanged {
			t.Fatalf("drawer/toggle/%s close: res=%+v err=%v", alias, res2, err)
		}
	}

	// 2. dashboard/open (`[≡]`) under MuxNone falls back to toggling DrawerQuota <-> DrawerNone cleanly!
	resOpen, err := dNoMux.Dispatch("agy-hud://dashboard/open?s=" + convID)
	if err != nil {
		t.Fatalf("dashboard/open MuxNone returned error: %v", err)
	}
	if !resOpen.Handled || resOpen.OpenDrawer != core.DrawerQuota || !resOpen.DrawerChanged || !resOpen.RefocusNeeded || resOpen.Toast != "Opened Usage Inspector" {
		t.Fatalf("unexpected dashboard/open fallback open result: %+v", resOpen)
	}
	ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if !ok || ui.OpenDrawer != core.DrawerQuota {
		t.Fatalf("expected persisted OpenDrawer=quota, got %+v", ui)
	}

	resClose, err := dNoMux.Dispatch("agy-hud://dashboard/open?s=" + convID)
	if err != nil {
		t.Fatalf("dashboard/open MuxNone second call returned error: %v", err)
	}
	if !resClose.Handled || resClose.OpenDrawer != core.DrawerNone || !resClose.DrawerChanged || !resClose.RefocusNeeded || resClose.Toast != "Closed Inspector" {
		t.Fatalf("unexpected dashboard/open fallback close result: %+v", resClose)
	}

	// 3. dashboard/open also falls back cleanly when OpenPopup returns an error (e.g. broken mux socket).
	dFailPopup := NewDispatcher(ActionDeps{
		PaneCtl: &term.PaneController{
			EnvLookup: func(k string) string {
				if k == "TMUX" {
					return "/tmp/tmux-stale/default,1,0"
				}
				return ""
			},
			Runner: func(_ context.Context, _ string, _ ...string) (string, error) {
				return "", errors.New("can't find client")
			},
		},
	})
	resPopupFallback, err := dFailPopup.Dispatch("agy-hud://dashboard/open?s=" + convID)
	if err != nil || !resPopupFallback.Handled || resPopupFallback.OpenDrawer != core.DrawerQuota || !resPopupFallback.RefocusNeeded {
		t.Fatalf("expected OpenPopup error to fall back cleanly to DrawerQuota, got res=%+v err=%v", resPopupFallback, err)
	}

	// 4. dashboard/open also falls back cleanly when OpenDashboard hook returns an error (like main.go's buildActionDeps outside mux).
	dFailHook := NewDispatcher(ActionDeps{
		OpenDashboard: func(string) error {
			return errors.New("term: floating popup requires tmux")
		},
	})
	resHookFallback, err := dFailHook.Dispatch("agy-hud://dashboard/open?s=" + convID)
	if err != nil || !resHookFallback.Handled || resHookFallback.OpenDrawer != core.DrawerNone || !resHookFallback.DrawerChanged {
		t.Fatalf("expected OpenDashboard error to fall back cleanly to closing open drawer, got res=%+v err=%v", resHookFallback, err)
	}
}

func TestLanguageActionsAndDashboardOpenWithTab(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", "")
	t.Setenv("AGY_HUD_CONFIG", "")
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_WRAP_ID", "")

	const convID = "conv-lang-test"

	// Seed existing user config.json with an unrelated key and a cached snapshot so we verify
	// persistence preserves existing fields while updating language atomically.
	if err := core.WriteJSONAtomic(core.PrimaryUserConfigPath(), map[string]any{
		"theme":  "nord",
		"preset": "compact",
	}); err != nil {
		t.Fatal(err)
	}
	seedSnap := core.HudSnapshot{
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seedSnap); err != nil {
		t.Fatal(err)
	}

	var openedID string
	d := NewDispatcher(ActionDeps{
		OpenDashboard: func(id string) error {
			openedID = id
			return nil
		},
	})

	// 1. lang/set/zh-CN updates Result, SessionUIState, Snapshot, and PrimaryUserConfigPath().
	res, err := d.Dispatch("agy-hud://lang/set/zh-CN?s=" + convID)
	if err != nil || !res.Handled || res.ActiveLanguage != "zh-CN" {
		t.Fatalf("lang/set/zh-CN failed: res=%+v err=%v", res, err)
	}
	ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if !ok || ui.ActiveLanguage != "zh-CN" {
		t.Fatalf("SessionUIState.ActiveLanguage = %q (ok=%v), want zh-CN", ui.ActiveLanguage, ok)
	}
	var snap core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snap); err != nil || snap.Config.Language != "zh-CN" {
		t.Fatalf("Snapshot.Config.Language = %q (err=%v), want zh-CN", snap.Config.Language, err)
	}
	var persisted map[string]any
	if err := core.ReadJSONSafe(core.PrimaryUserConfigPath(), &persisted); err != nil {
		t.Fatalf("read PrimaryUserConfigPath failed: %v", err)
	}
	if persisted["language"] != "zh-CN" || persisted["theme"] != "nord" || persisted["preset"] != "compact" {
		t.Fatalf("persisted config.json mismatch: %+v", persisted)
	}

	// 2. lang/next advances zh-CN -> zh-TW and updates persisted config.
	resNext, err := d.Dispatch("agy-hud://lang/next?s=" + convID)
	if err != nil || !resNext.Handled || resNext.ActiveLanguage != "zh-TW" {
		t.Fatalf("lang/next failed: res=%+v err=%v", resNext, err)
	}
	persisted = nil
	if err := core.ReadJSONSafe(core.PrimaryUserConfigPath(), &persisted); err != nil || persisted["language"] != "zh-TW" {
		t.Fatalf("persisted config.json after lang/next = %+v (err=%v)", persisted, err)
	}

	// 3. language/<alias> shorthand normalizes via core.NormalizeLanguage.
	resAlias, err := d.Dispatch("agy-hud://language/jp?s=" + convID)
	if err != nil || !resAlias.Handled || resAlias.ActiveLanguage != "ja" {
		t.Fatalf("language/jp failed: res=%+v err=%v", resAlias, err)
	}

	// 4. dashboard/open/media and dashboard/open?tab=media both succeed cleanly!
	resDash, err := d.Dispatch("agy-hud://dashboard/open/media?s=" + convID)
	if err != nil || !resDash.Handled || openedID != convID || resDash.DashboardTab != 3 {
		t.Fatalf("dashboard/open/media failed: res=%+v openedID=%q err=%v", resDash, openedID, err)
	}
	openedID = ""
	resDashQ, err := d.Dispatch("agy-hud://dashboard/open?tab=media&s=" + convID)
	if err != nil || !resDashQ.Handled || openedID != convID || resDashQ.DashboardTab != 3 {
		t.Fatalf("dashboard/open?tab=media failed: res=%+v openedID=%q err=%v", resDashQ, openedID, err)
	}

	// Standalone fallback for dashboard/open/media opens DrawerMedia directly.
	dNoMux := NewDispatcher(ActionDeps{
		PaneCtl: &term.PaneController{
			EnvLookup: func(string) string { return "" },
		},
	})
	resFallback, err := dNoMux.Dispatch("agy-hud://dashboard/open/media?s=" + convID)
	if err != nil || !resFallback.Handled || resFallback.OpenDrawer != core.DrawerMedia || resFallback.DashboardTab != 3 {
		t.Fatalf("standalone dashboard/open/media fallback failed: res=%+v err=%v", resFallback, err)
	}
}

func TestResolveSessionIDStrictWrapIsolation(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", tmp)
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_SESSION", "")
	t.Setenv("AGY_HUD_WRAP_ID", "")

	// Seed a foreign conversation in global LatestSessionPointerPath().
	if err := core.WriteJSONCompactAtomic(core.LatestSessionPointerPath(), core.LatestSessionPointer{
		ConversationID: "foreign-latest-conv",
		SessionID:      "foreign-latest-conv",
		ProjectDir:     "/foreign/global/project",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed latest.json: %v", err)
	}

	// 1. Standalone CLI (AGY_HUD_WRAP_ID == "") continues to fall back to LatestSessionPointerPath().
	if got := ResolveSessionID(""); got != "foreign-latest-conv" {
		t.Fatalf("standalone ResolveSessionID(\"\") = %q, want foreign-latest-conv", got)
	}
	if gotDir := resolveProjectDir("real-standalone-conv"); gotDir != "/foreign/global/project" {
		t.Fatalf("standalone resolveProjectDir(real) = %q, want /foreign/global/project", gotDir)
	}
	// Ephemeral session IDs must NEVER inherit foreign ProjectDir from LatestSessionPointerPath().
	if gotDir := resolveProjectDir("pending-ephemeral"); gotDir == "/foreign/global/project" {
		t.Fatalf("resolveProjectDir(pending-ephemeral) leaked foreign global ProjectDir %q", gotDir)
	}
	if gotDir := resolveProjectDir("default"); gotDir == "/foreign/global/project" {
		t.Fatalf("resolveProjectDir(default) leaked foreign global ProjectDir %q", gotDir)
	}

	// 2. Inside a wrapped PTY window (AGY_HUD_WRAP_ID != "") without a wrap pointer,
	//    ResolveSessionID MUST stay isolated to pending-<wrapID> and NEVER leak LatestSessionPointerPath()!
	t.Setenv("AGY_HUD_WRAP_ID", "wrap-iso-77")
	if got := ResolveSessionID(""); got != "pending-wrap-iso-77" {
		t.Fatalf("wrapped brand-new ResolveSessionID(\"\") = %q, want pending-wrap-iso-77", got)
	}
	if gotDir := resolveProjectDir("pending-wrap-iso-77"); gotDir == "/foreign/global/project" {
		t.Fatalf("wrapped resolveProjectDir leaked foreign global ProjectDir %q", gotDir)
	}

	// 2b. "default" inside WrapSessionPointerPath(wrapID) is treated as ephemeral -> pending-<wrapID>!
	if err := core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("wrap-iso-77"), core.LatestSessionPointer{
		ConversationID: "default",
		SessionID:      "default",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed default wrap pointer: %v", err)
	}
	if got := ResolveSessionID(""); got != "pending-wrap-iso-77" {
		t.Fatalf("wrapped default-pointer ResolveSessionID(\"\") = %q, want pending-wrap-iso-77", got)
	}

	// 3. Explicit ID still overrides AGY_HUD_WRAP_ID.
	if got := ResolveSessionID("explicit-conv-5"); got != "explicit-conv-5" {
		t.Fatalf("ResolveSessionID(explicit) = %q, want explicit-conv-5", got)
	}

	// 4. Once WrapSessionPointerPath(wrapID) is written with real convID + ProjectDir, both resolve cleanly.
	if err := core.WriteJSONCompactAtomic(core.WrapSessionPointerPath("wrap-iso-77"), core.LatestSessionPointer{
		ConversationID: "own-conv-77",
		SessionID:      "own-conv-77",
		ProjectDir:     "/own/wrap/project",
		UpdatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed wrap pointer: %v", err)
	}
	if got := ResolveSessionID(""); got != "own-conv-77" {
		t.Fatalf("wrapped ResolveSessionID(\"\") with wrap pointer = %q, want own-conv-77", got)
	}
	if gotDir := resolveProjectDir("own-conv-77"); gotDir != "/own/wrap/project" {
		t.Fatalf("wrapped resolveProjectDir = %q, want /own/wrap/project", gotDir)
	}
}

func TestStagePinAndMediaViewerActions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGY_HUD_DATA_DIR", tmp)
	t.Setenv("PLUGIN_DATA", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", tmp)
	t.Setenv("AGY_HUD_WRAP_ID", "")

	const convID = "conv-pin-viewer"
	fixedNow := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	shotPath := filepath.Join(tmp, "diagram.png")
	if err := os.WriteFile(shotPath, []byte("fake-png"), 0o600); err != nil {
		t.Fatal(err)
	}
	seedSnap := core.HudSnapshot{
		ConversationID: convID,
		SessionID:      convID,
		Config:         core.DefaultConfig(),
	}
	if err := core.WriteJSONCompactAtomic(core.SnapshotCachePath(convID), seedSnap); err != nil {
		t.Fatal(err)
	}

	// 1. stage/pin/<id> fallback toggles Pinned in StagedManifestPath and updates cached snapshot!
	dFallback := NewDispatcher(ActionDeps{
		Now: func() time.Time { return fixedNow },
	})
	if _, err := dFallback.Dispatch("agy-hud://stage/add-screenshot?path=" + shotPath + "&s=" + convID); err != nil {
		t.Fatalf("stage/add-screenshot: %v", err)
	}
	resPin, err := dFallback.Dispatch("agy-hud://stage/pin/img-1?s=" + convID)
	if err != nil || !resPin.Handled || !strings.HasPrefix(resPin.Toast, "Pinned ") {
		t.Fatalf("stage/pin/img-1 (pin) failed: res=%+v err=%v", resPin, err)
	}
	if items := loadStagedItems(convID); len(items) != 1 || !items[0].Pinned {
		t.Fatalf("expected img-1 Pinned=true after stage/pin, got %+v", items)
	}
	var snapAfterPin core.HudSnapshot
	if err := core.ReadJSONSafe(core.SnapshotCachePath(convID), &snapAfterPin); err != nil || len(snapAfterPin.StagedMedia) != 1 || !snapAfterPin.StagedMedia[0].Pinned {
		t.Fatalf("expected snapshot StagedMedia[0].Pinned=true, got %+v (err=%v)", snapAfterPin.StagedMedia, err)
	}

	resUnpin, err := dFallback.Dispatch("agy-hud://stage/pin/img-1?s=" + convID)
	if err != nil || !resUnpin.Handled || !strings.HasPrefix(resUnpin.Toast, "Unpinned ") {
		t.Fatalf("stage/pin/img-1 (unpin) failed: res=%+v err=%v", resUnpin, err)
	}
	if items := loadStagedItems(convID); len(items) != 1 || items[0].Pinned {
		t.Fatalf("expected img-1 Pinned=false after second stage/pin, got %+v", items)
	}
	if _, err := dFallback.Dispatch("agy-hud://stage/pin?s=" + convID); err == nil {
		t.Fatal("expected error for stage/pin without attachment id")
	}

	// 2. stage/pin/<id> invokes wired TogglePinStaged callback when provided!
	var hookConv, hookTarget string
	dHook := NewDispatcher(ActionDeps{
		Now: func() time.Time { return fixedNow },
		TogglePinStaged: func(c, target string) (*core.StagedMediaItem, error) {
			hookConv, hookTarget = c, target
			return &core.StagedMediaItem{ID: target, Name: "custom.png", Pinned: true}, nil
		},
	})
	resHook, err := dHook.Dispatch("agy-hud://stage/pin/img-99?s=" + convID)
	if err != nil || !resHook.Handled || hookConv != convID || hookTarget != "img-99" || resHook.Toast != "Pinned custom.png" {
		t.Fatalf("stage/pin hook mismatch: res=%+v conv=%q target=%q err=%v", resHook, hookConv, hookTarget, err)
	}

	// 3. media/viewer/<id> and media/view inside tmux mux launch `media view --session <convID> [--item <id>]` popup!
	var popupCmd string
	var popupArgs []string
	dMux := NewDispatcher(ActionDeps{
		Now:     func() time.Time { return fixedNow },
		BinPath: "/usr/local/bin/antigravity-hud",
		PaneCtl: &term.PaneController{
			EnvLookup: func(k string) string {
				if k == "TMUX" {
					return "/tmp/tmux-1000/default,123,0"
				}
				return ""
			},
			Runner: func(_ context.Context, name string, args ...string) (string, error) {
				popupCmd = name
				popupArgs = append([]string(nil), args...)
				return "", nil
			},
		},
	})
	resMux, err := dMux.Dispatch("agy-hud://media/viewer/img-42?s=" + convID)
	if err != nil || !resMux.Handled || resMux.RefocusNeeded {
		t.Fatalf("media/viewer inside mux failed: res=%+v err=%v", resMux, err)
	}
	joinedPopup := popupCmd + " " + strings.Join(popupArgs, " ")
	for _, want := range []string{"/usr/local/bin/antigravity-hud", "media", "view", "--session", convID, "--item", "img-42"} {
		if !strings.Contains(joinedPopup, want) {
			t.Fatalf("tmux OpenPopup args missing %q: %q", want, joinedPopup)
		}
	}

	// Query-param `?item=` form also works!
	popupArgs = nil
	if resQ, qerr := dMux.Dispatch("agy-hud://media/view?item=clipboard&s=" + convID); qerr != nil || !resQ.Handled {
		t.Fatalf("media/view?item=clipboard inside mux failed: res=%+v err=%v", resQ, qerr)
	}
	if !strings.Contains(strings.Join(popupArgs, " "), "--item clipboard") {
		t.Fatalf("expected --item clipboard in mux popup args, got %v", popupArgs)
	}

	// 4. media/viewer/<id> headless/non-mux fallback updates SessionUIState (DrawerMedia + PreviewMediaID).
	dNoMux := NewDispatcher(ActionDeps{
		Now: func() time.Time { return fixedNow },
		PaneCtl: &term.PaneController{
			EnvLookup: func(string) string { return "" },
		},
	})
	resHeadless, err := dNoMux.Dispatch("agy-hud://media/viewer/img-77?s=" + convID)
	if err != nil || !resHeadless.Handled || resHeadless.OpenDrawer != core.DrawerMedia {
		t.Fatalf("media/viewer headless fallback failed: res=%+v err=%v", resHeadless, err)
	}
	ui, ok := core.ReadJSONOptional(core.SessionStatePath(convID), core.SessionUIState{})
	if !ok || ui.OpenDrawer != core.DrawerMedia || ui.PreviewMediaID != "img-77" {
		t.Fatalf("unexpected SessionUIState after headless media/viewer: %+v (ok=%v)", ui, ok)
	}
}
