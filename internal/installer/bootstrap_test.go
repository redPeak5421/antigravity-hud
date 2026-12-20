package installer

import (
	"archive/tar"; "bytes"; "compress/gzip"; "crypto/sha256"; "encoding/hex"; "encoding/json"; "fmt"; "os"; "os/exec"; "path/filepath"; "regexp"; "runtime"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestBootstrapLauncherModesHygieneAndFallback(t *testing.T) {
	if runtime.GOOS == "windows" { t.Skip("POSIX sh launcher test") }
	root, err := filepath.Abs(filepath.Join("..", "..")); if err != nil { t.Fatal(err) }
	srcL := filepath.Join(root, "bin", "antigravity-hud"); rawL, err := os.ReadFile(srcL); if err != nil { t.Fatal(err) }
	if out, err := exec.Command("sh", "-n", srcL).CombinedOutput(); err != nil { t.Fatalf("sh -n: %v %s", err, out) }
	fakeBin := []byte("#!/bin/sh\necho \"FAKE_HUD:$*\"\n")
	mkTar := func(data []byte) ([]byte, string) {
		var b bytes.Buffer; gw := gzip.NewWriter(&b); tw := tar.NewWriter(gw)
		_ = tw.WriteHeader(&tar.Header{Name: "antigravity-hud", Mode: 0o755, Size: int64(len(data)), ModTime: time.Now().UTC()})
		_, _ = tw.Write(data); _ = tw.Close(); _ = gw.Close(); s := sha256.Sum256(b.Bytes()); return b.Bytes(), hex.EncodeToString(s[:])
	}
	buildEnv := func(env map[string]string) []string {
		base := os.Environ()
		out := make([]string, 0, len(base)+len(env))
		for _, kv := range base {
			k, _, _ := strings.Cut(kv, "=")
			if k == "ANTIGRAVITY_APP_DATA_DIR" || k == "AGY_GEMINI_CONFIG_DIR" || k == "PLUGIN_DATA" || k == "PLUGIN_ROOT" || k == "ZDOTDIR" || strings.HasPrefix(k, "AGY_HUD_") {
				continue
			}
			out = append(out, kv)
		}
		for k, v := range env { out = append(out, k+"="+v) }
		return out
	}
	runL := func(l string, env map[string]string, args ...string) (string, error) {
		c := exec.Command(l, args...); c.Env = buildEnv(env); o, e := c.CombinedOutput(); return string(o), e
	}

	// 1. Installed-plugin mode: file:// verified download -> atomic self-replace, zero DataDir duplicate, stale dup removed, dead repo bloat pruned.
	tmp := t.TempDir(); cfg := filepath.Join(tmp, ".gemini", "config"); plug := filepath.Join(cfg, "plugins", "antigravity-hud"); data := filepath.Join(cfg, "plugin_data", "antigravity-hud"); rel := filepath.Join(tmp, "rel")
	for _, d := range []string{filepath.Join(plug, "bin"), filepath.Join(plug, ".git"), filepath.Join(plug, ".github"), filepath.Join(plug, "cmd"), filepath.Join(plug, "internal"), filepath.Join(plug, "docs"), filepath.Join(plug, "skills", "hud"), filepath.Join(plug, "assets"), filepath.Join(data, "bin"), rel} { _ = os.MkdirAll(d, 0o755) }
	for p, d := range map[string][]byte{
		filepath.Join(plug, "bin", "antigravity-hud"): rawL, filepath.Join(plug, "plugin.json"): []byte(`{"name":"antigravity-hud","version":"0.1.0"}`),
		filepath.Join(plug, "hooks.json"): []byte(`{"antigravity-hud":{}}`), filepath.Join(plug, "mcp_config.json"): []byte(`{"mcpServers":{"hud":{"command":"/bin/sh"}}}`), filepath.Join(plug, "LICENSE"): []byte("MIT"), filepath.Join(plug, "skills", "hud", "SKILL.md"): []byte("---\nname: hud\n---\n"), filepath.Join(plug, "assets", "logo.svg"): []byte("<svg/>"),
		filepath.Join(plug, "AGENTS.md"): []byte("bloat"), filepath.Join(plug, "ARCHITECTURE.md"): []byte("bloat"), filepath.Join(plug, "README.md"): []byte("bloat"), filepath.Join(plug, "README.zh-CN.md"): []byte("bloat"), filepath.Join(plug, "README.zh-TW.md"): []byte("bloat"), filepath.Join(plug, "README.ja.md"): []byte("bloat"), filepath.Join(plug, "README.ko.md"): []byte("bloat"), filepath.Join(plug, "README.ru.md"): []byte("bloat"), filepath.Join(plug, "README.fr.md"): []byte("bloat"), filepath.Join(plug, "README.de.md"): []byte("bloat"), filepath.Join(plug, "go.mod"): []byte("module x\n"), filepath.Join(plug, "go.sum"): []byte(""), filepath.Join(plug, ".gitignore"): []byte(""),
		filepath.Join(data, "bin", fmt.Sprintf("antigravity-hud-v0.0.9-%s-%s", runtime.GOOS, runtime.GOARCH)): []byte("stale"),
	} { perm := os.FileMode(0o644); if strings.HasSuffix(p, "bin/antigravity-hud") { perm = 0o755 }; _ = os.WriteFile(p, d, perm) }
	tb, sum := mkTar(fakeBin); arc := fmt.Sprintf("antigravity-hud_0.1.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	_ = os.WriteFile(filepath.Join(rel, arc), tb, 0o644); _ = os.WriteFile(filepath.Join(rel, "checksums.txt"), []byte(sum+"  "+arc+"\n"), 0o644)
	env := map[string]string{"HOME": tmp, "AGY_GEMINI_CONFIG_DIR": cfg, "AGY_HUD_DATA_DIR": data, "PLUGIN_DATA": data, "AGY_HUD_RELEASE_BASE_URL": "file://" + rel}
	if out, err := runL(filepath.Join(plug, "bin", "antigravity-hud"), env, "--version"); err != nil || !strings.Contains(out, "FAKE_HUD:--version") { t.Fatalf("hydrate: %v %s", err, out) }
	if dup, _ := filepath.Glob(filepath.Join(data, "bin", "antigravity-hud-v*")); len(dup) != 0 { t.Fatalf("expected zero DataDir duplicates, got %v", dup) }
	for _, gone := range []string{".git", ".github", ".gitignore", "cmd", "internal", "docs", "AGENTS.md", "ARCHITECTURE.md", "README.md", "README.zh-CN.md", "README.zh-TW.md", "README.ja.md", "README.ko.md", "README.ru.md", "README.fr.md", "README.de.md", "go.mod", "go.sum"} { if _, e := os.Stat(filepath.Join(plug, gone)); e == nil { t.Errorf("bloat not pruned: %s", gone) } }
	for _, keep := range []string{"plugin.json", "hooks.json", "mcp_config.json", "LICENSE", "bin/antigravity-hud", "skills/hud/SKILL.md", "assets/logo.svg"} { if _, e := os.Stat(filepath.Join(plug, keep)); e != nil { t.Errorf("runtime file missing: %s", keep) } }

	// 2. Bad SHA-256 -> rejects archive & falls back to go build; read-only bin/ falls back to DataDir/bin; active lock exits 0 on passive render & stale lock is evicted.
	tmp2 := t.TempDir(); p2 := filepath.Join(tmp2, ".gemini", "config", "plugins", "antigravity-hud"); d2 := filepath.Join(tmp2, "data"); r2 := filepath.Join(tmp2, "rel")
	for _, d := range []string{filepath.Join(p2, "bin"), filepath.Join(p2, "cmd", "antigravity-hud"), filepath.Join(d2, "bin"), r2} { _ = os.MkdirAll(d, 0o755) }
	_ = os.WriteFile(filepath.Join(p2, "bin", "antigravity-hud"), rawL, 0o755); _ = os.WriteFile(filepath.Join(p2, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(p2, "go.mod"), []byte("module example.com/t\n\ngo 1.21\n"), 0o644); _ = os.WriteFile(filepath.Join(p2, "cmd", "antigravity-hud", "m.go"), []byte("package main\nimport \"fmt\"\nfunc main(){fmt.Println(\"BUILT_OK\")}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(r2, arc), tb, 0o644); _ = os.WriteFile(filepath.Join(r2, "checksums.txt"), []byte(strings.Repeat("0", 64)+"  "+arc+"\n"), 0o644)
	lockDir := filepath.Join(d2, "bin", fmt.Sprintf(".bootstrap-v0.1.0-%s-%s.lock", runtime.GOOS, runtime.GOARCH)); _ = os.MkdirAll(lockDir, 0o755)
	_ = os.WriteFile(filepath.Join(lockDir, "ts"), []byte(fmt.Sprintf("%d", time.Now().Unix())), 0o644)
	env2 := map[string]string{"HOME": tmp2, "AGY_HUD_DATA_DIR": d2, "PLUGIN_DATA": d2, "AGY_HUD_RELEASE_BASE_URL": "file://" + r2, "AGY_HUD_STALE_LOCK_SECONDS": "2"}
	if out, err := runL(filepath.Join(p2, "bin", "antigravity-hud"), env2, "render"); err != nil || strings.TrimSpace(out) != "" { t.Fatalf("passive active lock: %v %q", err, out) }
	roAgy := filepath.Join(tmp2, "ro-agy"); _ = os.MkdirAll(roAgy, 0o555); t.Cleanup(func() { _ = os.Chmod(roAgy, 0o755) })
	env2RO := map[string]string{"HOME": tmp2, "ANTIGRAVITY_APP_DATA_DIR": roAgy, "AGY_HUD_DATA_DIR": d2, "PLUGIN_DATA": d2, "AGY_HUD_RELEASE_BASE_URL": "file://" + r2, "AGY_HUD_STALE_LOCK_SECONDS": "2"}
	if out, err := runL(filepath.Join(p2, "bin", "antigravity-hud"), env2RO, "render"); err != nil || strings.TrimSpace(out) != "" { t.Fatalf("passive read-only appData: %v %q", err, out) }
	_ = os.WriteFile(filepath.Join(lockDir, "ts"), []byte(fmt.Sprintf("%d", time.Now().Unix()-120)), 0o644)
	_ = os.Chmod(filepath.Join(p2, "bin"), 0o555); t.Cleanup(func() { _ = os.Chmod(filepath.Join(p2, "bin"), 0o755) })
	if out, err := runL(filepath.Join(p2, "bin", "antigravity-hud"), env2, "--version"); err != nil || !strings.Contains(out, "BUILT_OK") { t.Fatalf("bad sha + stale lock + ro bin fallback: %v %s", err, out) }
	if !isRegularFile(filepath.Join(d2, "bin", fmt.Sprintf("antigravity-hud-v0.1.0-%s-%s", runtime.GOOS, runtime.GOARCH))) { t.Error("expected DataDir fallback binary when bin/ is read-only") }

	// 3. Developer git-checkout mode: NEVER overwrites launcher or prunes repo files.
	dev := filepath.Join(tmp2, "devrepo"); for _, d := range []string{filepath.Join(dev, ".git"), filepath.Join(dev, "bin"), filepath.Join(dev, "cmd", "antigravity-hud"), filepath.Join(dev, "docs")} { _ = os.MkdirAll(d, 0o755) }
	_ = os.WriteFile(filepath.Join(dev, "bin", "antigravity-hud"), rawL, 0o755); _ = os.WriteFile(filepath.Join(dev, "go.mod"), []byte("module example.com/d\n\ngo 1.21\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dev, "cmd", "antigravity-hud", "m.go"), []byte("package main\nimport \"fmt\"\nfunc main(){fmt.Println(\"DEV_OK\")}\n"), 0o644)
	if out, err := runL(filepath.Join(dev, "bin", "antigravity-hud"), map[string]string{"HOME": tmp2}, "--version"); err != nil || !strings.Contains(out, "DEV_OK") { t.Fatalf("dev mode: %v %s", err, out) }
	if !isBootstrapLauncher(filepath.Join(dev, "bin", "antigravity-hud")) || !isRegularFile(filepath.Join(dev, "go.mod")) { t.Error("dev mode must not overwrite launcher or prune repo") }

	waitNoLock := func(dataDir string) {
		for dl := time.Now().Add(3 * time.Second); time.Now().Before(dl); time.Sleep(15 * time.Millisecond) {
			m, _ := filepath.Glob(filepath.Join(dataDir, "bin", ".bootstrap-*"))
			w, _ := filepath.Glob(filepath.Join(dataDir, "bin", ".w.*"))
			if len(m) == 0 && len(w) == 0 { return }
		}
	}

	// 4. Passive non-blocking hot-apply: serves .prev-antigravity-hud immediately while BG hydration swaps in v0.2.0, runs --auto-silent, and leaves 0 B bloat.
	tmp3 := t.TempDir(); cfg3 := filepath.Join(tmp3, ".gemini", "config"); p3, d3, r3, autoProof := filepath.Join(cfg3, "plugins", "antigravity-hud"), filepath.Join(cfg3, "plugin_data", "antigravity-hud"), filepath.Join(tmp3, "rel"), filepath.Join(tmp3, "auto-silent.ok")
	for _, d := range []string{filepath.Join(p3, "bin"), filepath.Join(p3, ".git"), filepath.Join(p3, "docs"), filepath.Join(d3, "bin"), r3} { _ = os.MkdirAll(d, 0o755) }
	_ = os.WriteFile(filepath.Join(p3, "bin", "antigravity-hud"), rawL, 0o755); _ = os.WriteFile(filepath.Join(p3, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.2.0"}`), 0o644); _ = os.WriteFile(filepath.Join(p3, "README.md"), []byte("bloat"), 0o644); _ = os.WriteFile(filepath.Join(d3, "bin", ".prev-antigravity-hud"), []byte("#!/bin/sh\necho \"PREV_V010:$*\"\n"), 0o755)
	tb2, sum2 := mkTar([]byte(fmt.Sprintf("#!/bin/sh\nif [ \"${1:-}\" = install ] && [ \"${2:-}\" = --auto-silent ]; then echo ok > %q; exit 0; fi\necho \"NEW_V020:$*\"\n", autoProof))); arc2 := fmt.Sprintf("antigravity-hud_0.2.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	_ = os.WriteFile(filepath.Join(r3, arc2), tb2, 0o644); _ = os.WriteFile(filepath.Join(r3, "checksums.txt"), []byte(sum2+"  "+arc2+"\n"), 0o644); env3 := map[string]string{"HOME": tmp3, "AGY_GEMINI_CONFIG_DIR": cfg3, "AGY_HUD_DATA_DIR": d3, "PLUGIN_DATA": d3, "AGY_HUD_RELEASE_BASE_URL": "file://" + r3}
	if out, err := runL(filepath.Join(p3, "bin", "antigravity-hud"), env3, "render"); err != nil || !strings.Contains(out, "PREV_V010:render") { t.Fatalf("passive hot-apply: %v %q", err, out) }
	for dl := time.Now().Add(4 * time.Second); time.Now().Before(dl); time.Sleep(25 * time.Millisecond) { if isRegularFile(autoProof) && !isRegularFile(filepath.Join(d3, "bin", ".prev-antigravity-hud")) { break } }
	if dup, _ := os.ReadDir(filepath.Join(d3, "bin")); !isRegularFile(autoProof) || len(dup) != 0 || func() bool { _, e := os.Stat(filepath.Join(p3, "docs")); return e == nil }() { t.Fatalf("BG swap hygiene failed: proof=%v dup=%d", isRegularFile(autoProof), len(dup)) }
	if out, err := runL(filepath.Join(p3, "bin", "antigravity-hud"), env3, "render"); err != nil || !strings.Contains(out, "NEW_V020:render") { t.Fatalf("post-swap render: %v %q", err, out) }
	waitNoLock(d3)

	// 5. Cold passive render/hook (PREV=""): synchronously pre-wires settings.json (preserving keys & backing up foreign statusLine) + shell hooks before detaching BG hydration; passive non-SessionStart hook emits valid JSON {}.
	tmp4 := t.TempDir(); cfg4 := filepath.Join(tmp4, ".gemini", "config"); agy4 := filepath.Join(tmp4, ".gemini", "antigravity-cli"); p4, d4, r4 := filepath.Join(cfg4, "plugins", "antigravity-hud"), filepath.Join(cfg4, "plugin_data", "antigravity-hud"), filepath.Join(tmp4, "rel")
	for _, d := range []string{filepath.Join(p4, "bin"), filepath.Join(p4, ".git"), filepath.Join(d4, "bin"), agy4, r4} { _ = os.MkdirAll(d, 0o755) }
	_ = os.WriteFile(filepath.Join(p4, "bin", "antigravity-hud"), rawL, 0o755); _ = os.WriteFile(filepath.Join(p4, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.4.4"}`), 0o644)
	_ = os.WriteFile(filepath.Join(agy4, "settings.json"), []byte(`{"bigInt":9007199254740993,"statusLine":{"type":"command","command":"/usr/local/bin/other-hud","padding":2}}`), 0o600)
	tb4, sum4 := mkTar([]byte("#!/bin/sh\nif [ \"${1:-}\" = install ] && [ \"${2:-}\" = --auto-silent ]; then exit 0; fi\necho \"COLD_V044:$*\"\n")); arc4 := fmt.Sprintf("antigravity-hud_0.4.4_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	_ = os.WriteFile(filepath.Join(r4, arc4), tb4, 0o644); _ = os.WriteFile(filepath.Join(r4, "checksums.txt"), []byte(sum4+"  "+arc4+"\n"), 0o644)
	env4 := map[string]string{"HOME": tmp4, "ANTIGRAVITY_APP_DATA_DIR": agy4, "AGY_GEMINI_CONFIG_DIR": cfg4, "AGY_HUD_DATA_DIR": d4, "PLUGIN_DATA": d4, "AGY_HUD_RELEASE_BASE_URL": "file://" + r4}
	if out, err := runL(filepath.Join(p4, "bin", "antigravity-hud"), env4, "hook", "pre-invocation"); err != nil || strings.TrimSpace(out) != "{}" { t.Fatalf("cold passive hook: %v %q", err, out) }
	if s4, _ := os.ReadFile(filepath.Join(agy4, "settings.json")); !strings.Contains(string(s4), "9007199254740993") || !strings.Contains(string(s4), "antigravity-hud render") { t.Fatalf("cold hook did not pre-wire settings.json synchronously: %s", s4) }
	if bak4, _ := os.ReadFile(filepath.Join(d4, "state", "previous-statusline.json")); !strings.Contains(string(bak4), "/usr/local/bin/other-hud") { t.Fatalf("cold hook did not back up foreign statusLine: %s", bak4) }
	if !isRegularFile(filepath.Join(d4, "state", "fresh-wired.marker")) { t.Fatalf("cold hook did not write fresh-wired.marker") }
	for _, rc := range []string{filepath.Join(tmp4, ".zshrc"), filepath.Join(tmp4, ".bashrc")} {
		if rawRC, _ := os.ReadFile(rc); !strings.Contains(string(rawRC), shellHookStartMarker) { t.Fatalf("cold hook did not pre-wire %s: %q", rc, rawRC) }
	}
	for dl := time.Now().Add(4 * time.Second); time.Now().Before(dl); time.Sleep(25 * time.Millisecond) { if b, _ := os.ReadFile(filepath.Join(p4, "bin", "antigravity-hud")); bytes.Contains(b, []byte("COLD_V044")) { break } }
	if out, err := runL(filepath.Join(p4, "bin", "antigravity-hud"), env4, "render"); err != nil || !strings.Contains(out, "COLD_V044:render") { t.Fatalf("post-cold-hydrate render: %v %q", err, out) }
	waitNoLock(d4)

	// 6. Cold passive mcp (PREV=""): synchronously pre-wires settings.json + shell hooks and responds immediately (<500ms) via POSIX sh_mcp while BG hydration swaps in the native binary.
	tmp5 := t.TempDir(); cfg5 := filepath.Join(tmp5, ".gemini", "config"); agy5 := filepath.Join(tmp5, ".gemini", "antigravity-cli"); p5, d5, r5 := filepath.Join(cfg5, "plugins", "antigravity-hud"), filepath.Join(cfg5, "plugin_data", "antigravity-hud"), filepath.Join(tmp5, "rel")
	for _, d := range []string{filepath.Join(p5, "bin"), filepath.Join(p5, ".git"), filepath.Join(d5, "bin"), r5} { _ = os.MkdirAll(d, 0o755) }
	_ = os.WriteFile(filepath.Join(p5, "bin", "antigravity-hud"), rawL, 0o755); _ = os.WriteFile(filepath.Join(p5, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.5.5"}`), 0o644)
	tb5, sum5 := mkTar([]byte("#!/bin/sh\nif [ \"${1:-}\" = install ] && [ \"${2:-}\" = --auto-silent ]; then exit 0; fi\necho \"MCP_V055:$*\"\n")); arc5 := fmt.Sprintf("antigravity-hud_0.5.5_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	_ = os.WriteFile(filepath.Join(r5, arc5), tb5, 0o644); _ = os.WriteFile(filepath.Join(r5, "checksums.txt"), []byte(sum5+"  "+arc5+"\n"), 0o644)
	env5 := map[string]string{"HOME": tmp5, "ANTIGRAVITY_APP_DATA_DIR": agy5, "AGY_GEMINI_CONFIG_DIR": cfg5, "AGY_HUD_DATA_DIR": d5, "PLUGIN_DATA": d5, "AGY_HUD_RELEASE_BASE_URL": "file://" + r5}
	mcpIn := "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2025-03-26\"}}\n{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n{\"jsonrpc\":\"2.0\",\"id\":\"t2\",\"method\":\"tools/list\"}\n"
	c5 := exec.Command(filepath.Join(p5, "bin", "antigravity-hud"), "mcp"); c5.Stdin = strings.NewReader(mcpIn); c5.Env = buildEnv(env5)
	t0 := time.Now(); o5, e5 := c5.CombinedOutput(); dur := time.Since(t0)
	if e5 != nil || dur > 500*time.Millisecond || !strings.Contains(string(o5), `"protocolVersion":"2025-03-26"`) || !strings.Contains(string(o5), `"id":"t2"`) || !strings.Contains(string(o5), `"tools":[]`) { t.Fatalf("cold sh_mcp (%v): %v %q", dur, e5, string(o5)) }
	if s5, _ := os.ReadFile(filepath.Join(agy5, "settings.json")); !strings.Contains(string(s5), "antigravity-hud render") { t.Fatalf("cold mcp did not pre-wire settings.json: %s", s5) }
	if !isRegularFile(filepath.Join(d5, "state", "fresh-wired.marker")) { t.Fatalf("cold mcp did not write fresh-wired.marker") }
	for dl := time.Now().Add(4 * time.Second); time.Now().Before(dl); time.Sleep(25 * time.Millisecond) { if b, _ := os.ReadFile(filepath.Join(p5, "bin", "antigravity-hud")); bytes.Contains(b, []byte("MCP_V055")) { break } }
	if out, err := runL(filepath.Join(p5, "bin", "antigravity-hud"), env5, "render"); err != nil || !strings.Contains(out, "MCP_V055:render") { t.Fatalf("BG hydration from cold mcp did not swap launcher: %v %q", err, out) }
	waitNoLock(d5)

	// 6b. Cold pre-wire respects AGY_HUD_AUTO_INSTALL=0 and newer uninstalled.marker.
	tmp6 := t.TempDir(); cfg6 := filepath.Join(tmp6, ".gemini", "config"); agy6 := filepath.Join(tmp6, ".gemini", "antigravity-cli"); p6, d6 := filepath.Join(cfg6, "plugins", "antigravity-hud"), filepath.Join(cfg6, "plugin_data", "antigravity-hud")
	lk6 := filepath.Join(d6, "bin", fmt.Sprintf(".bootstrap-v0.6.6-%s-%s.lock", runtime.GOOS, runtime.GOARCH))
	for _, d := range []string{filepath.Join(p6, "bin"), filepath.Join(d6, "state"), lk6} { _ = os.MkdirAll(d, 0o755) }
	_ = os.WriteFile(filepath.Join(lk6, "ts"), []byte(fmt.Sprintf("%d", time.Now().Unix())), 0o644)
	_ = os.WriteFile(filepath.Join(p6, "bin", "antigravity-hud"), rawL, 0o755); _ = os.WriteFile(filepath.Join(p6, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.6.6"}`), 0o644)
	env6 := map[string]string{"HOME": tmp6, "ANTIGRAVITY_APP_DATA_DIR": agy6, "AGY_GEMINI_CONFIG_DIR": cfg6, "AGY_HUD_DATA_DIR": d6, "PLUGIN_DATA": d6, "AGY_HUD_RELEASE_BASE_URL": "file:///nonexistent", "AGY_HUD_AUTO_INSTALL": "0"}
	if out, err := runL(filepath.Join(p6, "bin", "antigravity-hud"), env6, "hook", "pre-invocation"); err != nil || strings.TrimSpace(out) != "{}" { t.Fatalf("cold auto_install=0: %v %q", err, out) }
	if isRegularFile(filepath.Join(agy6, "settings.json")) { t.Fatalf("cold pre-wire must skip when AGY_HUD_AUTO_INSTALL=0") }
	um6 := filepath.Join(d6, "state", "uninstalled.marker"); _ = os.WriteFile(um6, []byte("uninstalled\n"), 0o600)
	fut6 := time.Now().Add(5 * time.Second); _ = os.Chtimes(um6, fut6, fut6); env6["AGY_HUD_AUTO_INSTALL"] = ""
	if out, err := runL(filepath.Join(p6, "bin", "antigravity-hud"), env6, "hook", "pre-invocation"); err != nil || strings.TrimSpace(out) != "{}" { t.Fatalf("cold uninstalled.marker: %v %q", err, out) }
	if isRegularFile(filepath.Join(agy6, "settings.json")) { t.Fatalf("cold pre-wire must skip when uninstalled.marker is newer than plugin.json") }

	// 7. Cross-platform Windows .cmd launcher, hooks.json & mcp_config.json hygiene checks.
	cmdRaw, err := os.ReadFile(filepath.Join(root, "bin", "antigravity-hud.cmd")); if err != nil { t.Fatalf("read bin/antigravity-hud.cmd: %v", err) }
	cmdStr := string(cmdRaw)
	if bytes.IndexByte(cmdRaw, 0) >= 0 || strings.HasPrefix(cmdStr, "#!") || !strings.Contains(cmdStr, "@echo off") || !strings.Contains(cmdStr, "antigravity-hud.exe") || !strings.Contains(cmdStr, "certutil.exe") || !strings.Contains(cmdStr, "tar.exe") || !strings.Contains(cmdStr, core.Version) || !strings.Contains(cmdStr, "Start-Process -WindowStyle Hidden") || !strings.Contains(cmdStr, "PLUGIN_ROOT") || !strings.Contains(cmdStr, "AGY_HUD_PLUGIN_ROOT") || !strings.Contains(cmdStr, `cd /d "%TEMP%"`) || !strings.Contains(cmdStr, ":sync_live") || !strings.Contains(cmdStr, ":cold_prewire") || !strings.Contains(cmdStr, ".hydrate-v") || !bytes.Contains(cmdRaw, []byte("\r\n")) || bytes.Contains(bytes.ReplaceAll(cmdRaw, []byte("\r\n"), nil), []byte("\n")) {
		t.Fatalf("bin/antigravity-hud.cmd hygiene failed")
	}
	// Static cmd.exe batch parser-trap checks (DisableDelayedExpansion & undefined :~ mangling).
	reIfDef := regexp.MustCompile(`(?i)\bif\s+defined\s+([A-Za-z0-9_]+)\b`)
	reSetVar := regexp.MustCompile(`(?i)\bset\s+"([A-Za-z0-9_]+)=`)
	reGoto := regexp.MustCompile(`(?i)\bgoto\s+:?[A-Za-z0-9_]+`)
	blockDepth := 0
	var blockLines []string
	var blockLineNums []int
	checkBlock := func(ls []string, nums []int) {
		setVars := map[string]int{}
		for i, bl := range ls {
			for _, m := range reSetVar.FindAllStringSubmatch(bl, -1) { setVars[strings.ToLower(m[1])] = nums[i] }
			if reGoto.MatchString(bl) { t.Fatalf("bin/antigravity-hud.cmd:%d: goto inside parenthesized (...) block: %s", nums[i], bl) }
		}
		for i, bl := range ls {
			low := strings.ToLower(bl)
			for v, setLn := range setVars {
				if strings.Contains(low, "%"+v+"%") || strings.Contains(low, "%"+v+":") {
					t.Fatalf("bin/antigravity-hud.cmd:%d: references %%%s%% set in same (...) block (line %d) under DisableDelayedExpansion: %s", nums[i], v, setLn, bl)
				}
			}
		}
	}
	for idx, rawLine := range strings.Split(cmdStr, "\r\n") {
		ln := strings.TrimSpace(rawLine); low := strings.ToLower(ln)
		if ln == "" || strings.HasPrefix(low, "rem ") || low == "rem" { continue }
		for _, m := range reIfDef.FindAllStringSubmatch(ln, -1) {
			if strings.Contains(low, "%"+strings.ToLower(m[1])+":") {
				t.Fatalf("bin/antigravity-hud.cmd:%d: unsafe %%VAR:...%% on same line as 'if defined %s': %s", idx+1, m[1], ln)
			}
		}
		if strings.HasPrefix(ln, ")") {
			if blockDepth > 0 { blockDepth-- }
			if blockDepth == 0 && len(blockLines) > 0 { checkBlock(blockLines, blockLineNums); blockLines, blockLineNums = nil, nil }
			if strings.HasSuffix(ln, "(") { blockDepth++ }
			continue
		}
		if blockDepth > 0 { blockLines = append(blockLines, ln); blockLineNums = append(blockLineNums, idx+1) }
		if strings.HasSuffix(ln, "(") { blockDepth++ }
	}
	if blockDepth != 0 { t.Fatalf("bin/antigravity-hud.cmd: unbalanced (...) block depth=%d", blockDepth) }
	mcpRaw, err := os.ReadFile(filepath.Join(root, "mcp_config.json")); if err != nil { t.Fatalf("read mcp_config.json: %v", err) }
	var mcpDoc struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(mcpRaw, &mcpDoc); err != nil { t.Fatalf("parse mcp_config.json: %v", err) }
	hudMCP := mcpDoc.MCPServers["hud"]
	if cmdVal, _ := hudMCP["command"].(string); cmdVal != "antigravity-hud" {
		t.Fatalf("mcp_config.json hud.command must be \"antigravity-hud\" (resolved via plugin bin PATH), got %q: %s", cmdVal, mcpRaw)
	}
	if _, hasCwd := hudMCP["cwd"]; hasCwd || strings.Contains(string(mcpRaw), `"/bin/sh"`) {
		t.Fatalf("mcp_config.json must not set unsupported cwd or /bin/sh wrapper: %s", mcpRaw)
	}
	hooksRaw, err := os.ReadFile(filepath.Join(root, "hooks.json")); if err != nil { t.Fatalf("read hooks.json: %v", err) }
	var hooksDoc map[string]any
	if err := json.Unmarshal(hooksRaw, &hooksDoc); err != nil { t.Fatalf("parse hooks.json: %v", err) }
	var hookCmds []string
	var collectHookCmds func(any)
	collectHookCmds = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if c, ok := x["command"].(string); ok { hookCmds = append(hookCmds, c) }
			for _, vv := range x { collectHookCmds(vv) }
		case []any:
			for _, vv := range x { collectHookCmds(vv) }
		}
	}
	collectHookCmds(hooksDoc)
	if len(hookCmds) < 6 { t.Fatalf("expected >=6 hook commands in hooks.json, got %d", len(hookCmds)) }
	sessionStartCmd := ""
	for _, hc := range hookCmds {
		if !strings.HasPrefix(hc, `cd . && "./bin/antigravity-hud" hook `) {
			t.Fatalf("hook command must use cmd.exe+sh safe prefix: %q", hc)
		}
		if strings.HasSuffix(hc, "hook session-start") { sessionStartCmd = hc }
	}
	if sessionStartCmd == "" { t.Fatal("SessionStart hook command missing") }
	hookTmp := t.TempDir(); _ = os.MkdirAll(filepath.Join(hookTmp, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(hookTmp, "bin", "antigravity-hud"), []byte("#!/bin/sh\nprintf '{\"ok\":true}\\n'\n"), 0o755)
	hcExec := exec.Command("/bin/sh", "-c", sessionStartCmd); hcExec.Dir = hookTmp; hcExec.Env = append(os.Environ(), "CDPATH=/tmp")
	if out, err := hcExec.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != `{"ok":true}` {
		t.Fatalf("SessionStart hook sh -c failed: %v %q", err, string(out))
	}
}
