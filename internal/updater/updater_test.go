package updater

import (
	"archive/tar"; "archive/zip"; "bytes"; "compress/gzip"; "context"; "crypto/sha256"; "encoding/hex"; "errors"; "fmt"; "net/url"; "os"; "os/exec"; "path/filepath"; "runtime"; "strings"; "testing"; "time"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

func TestUpdaterCoreSecurityAndEndToEnd(t *testing.T) {
	sha := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	type te struct{ d []byte; m int64; typ byte; lnk string }; type ze struct{ d []byte; m os.FileMode }
	mkTar := func(fs map[string]te) []byte {
		var b bytes.Buffer; gw := gzip.NewWriter(&b); tw := tar.NewWriter(gw)
		for k, f := range fs { tf, m, sz := f.typ, f.m, int64(len(f.d)); if tf == 0 { tf = tar.TypeReg }; if m == 0 { m = 0o644 }; if tf != tar.TypeReg { sz = 0 }; _ = tw.WriteHeader(&tar.Header{Name: k, Typeflag: tf, Mode: m, Size: sz, Linkname: f.lnk, ModTime: time.Now().UTC().Truncate(time.Second)}); if tf == tar.TypeReg { _, _ = tw.Write(f.d) } }
		_ = tw.Close(); _ = gw.Close(); return b.Bytes()
	}
	mkZip := func(fs map[string]ze) []byte {
		var b bytes.Buffer; zw := zip.NewWriter(&b)
		for k, f := range fs { h := &zip.FileHeader{Name: k, Method: zip.Deflate}; m := f.m; if m == 0 { m = 0o644 }; h.SetMode(m); w, _ := zw.CreateHeader(h); _, _ = w.Write(f.d) }
		_ = zw.Close(); return b.Bytes()
	}
	ord := []string{"0.1.0", "0.1.1", "0.1.2", "0.2.0-alpha", "0.2.0-alpha.1", "0.2.0-beta.2", "0.2.0-beta.11", "0.2.0", "0.2.2", "0.2.3", "0.3.4", "1.0.0"}
	for i := 0; i < len(ord)-1; i++ { if c, e := CompareVersionStrings("v"+ord[i], ord[i+1]); e != nil || c >= 0 { t.Fatalf("semver %s<%s: %d %v", ord[i], ord[i+1], c, e) } }
	if c, e := CompareVersionStrings("1.2.3+a", "v1.2.3+b"); e != nil || c != 0 { t.Fatalf("build meta: %d %v", c, e) }
	for _, bad := range []string{"", "v", "1.2", "01.2.3", "1.2.3-", "1.2.3+", "1.2.3-01"} { if _, e := ParseSemVer(bad); e == nil { t.Errorf("bad semver %q", bad) } }
	if n, bo, po, e := NeedsUpdate("0.2.0", "0.1.0", "0.2.0"); e != nil || !n || bo || !po { t.Fatalf("drift: %v %v %v %v", n, bo, po, e) }
	h1 := strings.Repeat("a", 64); if cs, e := ParseChecksums([]byte("# c\r\n" + h1 + " *./a.tar.gz\r\n")); e != nil || cs["a.tar.gz"] != h1 { t.Fatalf("checksums: %v %v", cs, e) }
	tmp := t.TempDir()
	for k, sp := range map[string]struct{ p string; m os.FileMode }{"slip": {"../x", 0o644}, "abs": {"/tmp/x", 0o644}, "drv": {"C:/x", 0o644}, "sym": {"a/l", os.ModeSymlink | 0o777}} {
		zp := filepath.Join(tmp, k+".zip"); _ = os.WriteFile(zp, mkZip(map[string]ze{sp.p: {d: []byte("x"), m: sp.m}}), 0o644); if ExtractZipStrict(zp, filepath.Join(tmp, k)) == nil { t.Errorf("want reject %s", k) }
	}
	tp := filepath.Join(tmp, "e.tar.gz"); _ = os.WriteFile(tp, mkTar(map[string]te{"antigravity-hud": {typ: tar.TypeSymlink, lnk: "/etc/passwd", m: 0o777}}), 0o644); if ExtractBinaryFromTarGz(tp, filepath.Join(tmp, "b"), "antigravity-hud") == nil { t.Error("want tar symlink reject") }
	wz := filepath.Join(tmp, "w.zip"); _ = os.WriteFile(wz, mkZip(map[string]ze{"antigravity-hud.exe": {d: []byte("MZ"), m: 0o755}}), 0o644); if ExtractBinaryFromZip(wz, filepath.Join(tmp, "w.exe"), "antigravity-hud.exe") != nil { t.Error("win zip extract") }
	td, sd := filepath.Join(tmp, "tgt"), filepath.Join(tmp, ".stg"); _ = os.MkdirAll(td, 0o755); _ = os.MkdirAll(sd, 0o755); _ = os.WriteFile(filepath.Join(td, "plugin.json"), []byte("0.1.0"), 0o644); _ = os.WriteFile(filepath.Join(sd, "plugin.json"), []byte("0.2.0"), 0o644)
	origR, calls := renameDirFunc, 0; renameDirFunc = func(a, b string) error { calls++; if calls == 2 { return errors.New("fail") }; return os.Rename(a, b) }; t.Cleanup(func() { renameDirFunc = origR })
	if AtomicSwapDir(sd, td) == nil { t.Fatal("want rollback err") }; if raw, _ := os.ReadFile(filepath.Join(td, "plugin.json")); string(raw) != "0.1.0" { t.Fatalf("rollback: %s", raw) }

	r := t.TempDir(); cfg := filepath.Join(r, "cfg"); plug := filepath.Join(cfg, "plugins", core.PluginName); data := filepath.Join(cfg, "data")
	for _, d := range []string{cfg, filepath.Join(plug, "bin"), filepath.Join(data, "bin")} { _ = os.MkdirAll(d, 0o755) }
	for _, kv := range [][2]string{{"HOME", r}, {"AGY_GEMINI_CONFIG_DIR", cfg}, {"AGY_HUD_DATA_DIR", data}, {"PLUGIN_DATA", data}, {"AGY_HUD_REPO", ""}, {"AGY_HUD_GITHUB_API_URL", ""}, {"AGY_HUD_RELEASE_BASE_URL", ""}, {"AGY_HUD_MAIN_TARBALL_URL", ""}, {"GITHUB_TOKEN", "tok123"}, {"GH_TOKEN", ""}} { t.Setenv(kv[0], kv[1]) }
	origV := core.Version; core.Version = "0.1.0"; t.Cleanup(func() { core.Version = origV })
	staleDup := filepath.Join(data, "bin", fmt.Sprintf("%s-v0.1.0-%s-%s", core.PluginName, runtime.GOOS, runtime.GOARCH))
	if runtime.GOOS == "windows" { staleDup += ".exe" }
	_ = os.WriteFile(staleDup, []byte("old"), 0o755); _ = os.WriteFile(filepath.Join(plug, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644); _ = os.WriteFile(filepath.Join(plug, "bin", binName(runtime.GOOS)), []byte("#!/bin/sh\necho 0.1.0\n"), 0o755)
	binArc := arcName("0.2.0", runtime.GOOS, runtime.GOARCH)
	var binPayload []byte
	if runtime.GOOS == "windows" {
		binPayload = mkZip(map[string]ze{"antigravity-hud.exe": {d: []byte("MZ-NEW"), m: 0o755}})
	} else {
		binPayload = mkTar(map[string]te{"antigravity-hud": {d: []byte("#!/bin/sh\necho 0.2.0\n"), m: 0o755}})
	}
	plugZip := mkZip(map[string]ze{"plugin.json": {d: []byte(`{"name":"antigravity-hud","version":"0.2.0"}`)}, "hooks.json": {d: []byte(`{"antigravity-hud":{}}`)}})
	csGood := fmt.Sprintf("%s  %s\n%s  %s\n", sha(binPayload), binArc, sha(plugZip), PluginArchiveName); var apiAuth, cdnAuth, mode string
	ft := func(_ context.Context, req FetchRequest) (*FetchResponse, error) {
		if strings.Contains(req.URL, "api.github.com") { apiAuth = req.Headers["Authorization"] }
		switch req.URL {
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/latest":
			if mode == "rl" { return &FetchResponse{StatusCode: 403}, nil }; if mode == "404" { return &FetchResponse{StatusCode: 404}, nil }; if mode == "file-redir" { return &FetchResponse{StatusCode: 302, Location: "file:///etc/passwd"}, nil }; return &FetchResponse{StatusCode: 200, Body: []byte(`{"tag_name":"v0.2.0"}`)}, nil
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/tags/v0.2.0": return &FetchResponse{StatusCode: 429}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/latest": return &FetchResponse{StatusCode: 302, Location: "https://github.com/redpeak5421/antigravity-hud/releases/tag/v0.2.0"}, nil
		case "https://raw.githubusercontent.com/redpeak5421/antigravity-hud/main/plugin.json": return &FetchResponse{StatusCode: 200, Body: []byte(`{"name":"antigravity-hud","version":"0.2.0"}`)}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/checksums.txt":
			c := csGood; if mode == "tamper" { c = strings.Replace(c, sha(binPayload), strings.Repeat("0", 64), 1) }; return &FetchResponse{StatusCode: 200, Body: []byte(c)}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/" + binArc: return &FetchResponse{StatusCode: 302, Location: "https://cdn.example.invalid/" + binArc}, nil
		case "https://cdn.example.invalid/" + binArc: cdnAuth = req.Headers["Authorization"]; return &FetchResponse{StatusCode: 200, Body: binPayload}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/" + PluginArchiveName: return &FetchResponse{StatusCode: 200, Body: plugZip}, nil
		default: return &FetchResponse{StatusCode: 404}, nil
		}
	}
	if res, e := Run(context.Background(), Options{CheckOnly: true, Fetcher: ft}); e != nil || !res.UpdateAvailable || apiAuth != "Bearer tok123" { t.Fatalf("check: %+v %v", res, e) }
	mode = "rl"; if res, e := Run(context.Background(), Options{CheckOnly: true, Fetcher: ft}); e != nil || !res.RateLimitFallback || res.TargetVersion != "0.2.0" { t.Fatalf("rl: %+v %v", res, e) }
	mode = "404"; if res, e := Run(context.Background(), Options{CheckOnly: true, Fetcher: ft}); e != nil || !res.NoReleasesYet || res.TargetVersion != "0.2.0" { t.Fatalf("404: %+v %v", res, e) }
	mode = ""; if res, e := Run(context.Background(), Options{Version: "0.2.0", CheckOnly: true, Fetcher: ft}); e != nil || !res.RateLimitFallback || res.TargetVersion != "0.2.0" { t.Fatalf("pin429: %+v %v", res, e) }
	mode = "file-redir"; if _, e := Run(context.Background(), Options{CheckOnly: true, Fetcher: ft}); e == nil || !strings.Contains(e.Error(), "unsupported scheme") { t.Fatalf("file redirect must fail: %v", e) }
	mode = "tamper"; if _, e := Run(context.Background(), Options{Fetcher: ft}); e == nil || !strings.Contains(e.Error(), "SHA-256 mismatch") { t.Fatalf("tamper: %v", e) }
	mode = ""; if res, e := Run(context.Background(), Options{Fetcher: ft}); e != nil || !res.Updated || cdnAuth != "" || readManifestVer(filepath.Join(plug, "plugin.json")) != "0.2.0" || isReg(staleDup) { t.Fatalf("upd: %+v %v cdn=%q dup=%v", res, e, cdnAuth, isReg(staleDup)) }
	if c, e := ReadUpdateCheckCache(); e != nil || c.LatestVersion != "0.2.0" || c.UpdateAvailable { t.Fatalf("cache: %+v %v", c, e) }

	apiDir, relDir := filepath.Join(r, "api"), filepath.Join(r, "rel"); _ = os.MkdirAll(filepath.Join(apiDir, "repos/redpeak5421/antigravity-hud/releases"), 0o755); _ = os.MkdirAll(relDir, 0o755)
	_ = os.WriteFile(filepath.Join(apiDir, "repos/redpeak5421/antigravity-hud/releases/latest"), []byte(`{"tag_name":"v0.2.0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(relDir, binArc), binPayload, 0o644); _ = os.WriteFile(filepath.Join(relDir, PluginArchiveName), plugZip, 0o644); _ = os.WriteFile(filepath.Join(relDir, ChecksumsFilename), []byte(csGood), 0o644)
	fileURL := func(p string) string {
		path := filepath.ToSlash(p)
		if runtime.GOOS == "windows" { path = "/" + path }
		return (&url.URL{Scheme: "file", Path: path}).String()
	}
	t.Setenv("AGY_HUD_GITHUB_API_URL", fileURL(apiDir)); t.Setenv("AGY_HUD_RELEASE_BASE_URL", fileURL(relDir))
	if res, e := Run(context.Background(), Options{}); e != nil || !res.Updated { t.Fatalf("file:// E2E: %+v %v", res, e) }
	fakeAgy := filepath.Join(r, "agy")
	if runtime.GOOS == "windows" {
		fakeAgy += ".exe"
		src := filepath.Join(r, "agy.go")
		if e := os.WriteFile(src, []byte("package main\nimport \"os\"\nfunc main(){if len(os.Args)!=4 || os.Args[1]!=\"plugin\" || os.Args[2]!=\"install\" {os.Exit(1)}}"), 0o644); e != nil { t.Fatal(e) }
		if out, e := exec.Command("go", "build", "-o", fakeAgy, src).CombinedOutput(); e != nil { t.Fatalf("build fake agy: %v %s", e, out) }
	} else if e := os.WriteFile(fakeAgy, []byte("#!/bin/sh\nexit 0\n"), 0o755); e != nil { t.Fatal(e) }
	if res, e := Run(context.Background(), Options{Main: true, AgyPath: fakeAgy}); e != nil || res.Method != "agy-plugin" { t.Fatalf("agy-plugin: %+v %v", res, e) }
	mainTar := filepath.Join(r, "main.tar.gz"); _ = os.WriteFile(mainTar, mkTar(map[string]te{
		"repo-main/go.mod": {d: []byte("module example.com/m\n\ngo 1.21\n")}, "repo-main/plugin.json": {d: []byte(`{"name":"antigravity-hud","version":"0.3.0"}`)},
		"repo-main/hooks.json": {d: []byte(`{"antigravity-hud":{}}`)}, "repo-main/cmd/antigravity-hud/m.go": {d: []byte("package main\nimport \"fmt\"\nfunc main(){fmt.Println(\"0.3.0\")}\n")}, "repo-main/docs/BLOAT.md": {d: []byte("no")},
	}), 0o644)
	t.Setenv("AGY_HUD_MAIN_TARBALL_URL", fileURL(mainTar))
	if mr, e := Run(context.Background(), Options{Main: true}); e != nil || mr.Method != "main-tarball" || mr.TargetVersion != "0.3.0" || isReg(filepath.Join(plug, "docs", "BLOAT.md")) { t.Fatalf("main: %+v %v", mr, e) }
	liveDir := plug
	if runtime.GOOS == "windows" { liveDir = data }
	if out, e := exec.Command(filepath.Join(liveDir, "bin", binName(runtime.GOOS)), "--version").CombinedOutput(); e != nil || !strings.Contains(string(out), "0.3.0") { t.Fatalf("main bin: %v %s", e, out) }
	_ = os.RemoveAll(plug); gc := filepath.Join(r, "gc"); _ = os.MkdirAll(filepath.Join(gc, ".git"), 0o755); gExe := filepath.Join(gc, binName(runtime.GOOS)); if e := os.WriteFile(gExe, []byte("x"), 0o755); e != nil { t.Fatal(e) }
	sameFile := func(a, b string) bool {
		ai, ae := os.Stat(a)
		bi, be := os.Stat(b)
		return ae == nil && be == nil && os.SameFile(ai, bi)
	}
	if _, e := Run(context.Background(), Options{ExecutablePath: gExe, Fetcher: ft}); e == nil || !strings.Contains(e.Error(), "git checkout") { t.Fatalf("git guard: %v", e) }
	if sr, e := Run(context.Background(), Options{ExecutablePath: gExe, Force: true, Fetcher: ft}); e != nil || !sameFile(sr.StandaloneBinaryPath, gExe) || sr.CachedBinaryPath == "" { t.Fatalf("standalone force: %+v %v", sr, e) }

	stDir := core.SessionStateDir(); _ = os.MkdirAll(stDir, 0o700); _ = core.WriteJSONAtomic(core.SessionStatePath("s1"), core.SessionUIState{ConversationID: "s1", HostPID: 424242, DockPID: 434343})
	_ = os.WriteFile(filepath.Join(stDir, "dock-434343.pid"), []byte("434343\n"), 0o600); _ = os.WriteFile(filepath.Join(stDir, "dock-0.pid"), []byte("0\n"), 0o600); _ = core.WriteJSONCompactAtomic(core.SnapshotCachePath("s1"), core.HudSnapshot{ConversationID: "s1"})
	origSig, signaled := sendSessionSIGWINCH, []int{}; sendSessionSIGWINCH = func(pid int) error { signaled = append(signaled, pid); return nil }; t.Cleanup(func() { sendSessionSIGWINCH = origSig })
	if n := NotifyActiveSessions(); n != 2 || len(signaled) != 2 || isReg(filepath.Join(stDir, "dock-0.pid")) { t.Fatalf("notify: n=%d sigs=%v", n, signaled) }
	InvalidateSnapshotCaches(); called := false; if sr, e := Run(context.Background(), Options{ExecutablePath: gExe, Force: true, Fetcher: ft, OnUpdated: func(*Result) { called = true }}); e != nil || !sr.Updated || !called || isReg(core.SnapshotCachePath("s1")) { t.Fatalf("OnUpdated: %+v %v %v", sr, e, called) }
}

func TestUpdaterFetcherFallbackAndWindowsCmdPreservation(t *testing.T) {
	// 1. Verify wget header parser & curl -> wget -> pwsh fallback chain.
	if c, l := parseWgetHeaders("  HTTP/1.1 302 Found\r\n  Location: https://cdn.example/a.zip\r\n"); c != 302 || l != "https://cdn.example/a.zip" { t.Fatalf("parseWgetHeaders: %d %q", c, l) }
	if runtime.GOOS != "windows" {
		tmp := t.TempDir()
		fakeWget := filepath.Join(tmp, "wget")
		_ = os.WriteFile(fakeWget, []byte("#!/bin/sh\nout=''\nwhile [ $# -gt 0 ]; do case \"$1\" in -O) out=\"$2\"; shift ;; esac; shift; done\nprintf 'WGET_BODY' > \"$out\"\nprintf '  HTTP/1.1 200 OK\\r\\n' >&2\n"), 0o755)
		fakePwsh := filepath.Join(tmp, "pwsh")
		_ = os.WriteFile(fakePwsh, []byte("#!/bin/sh\nprintf 'PWSH_BODY:%s' \"$AGY_FETCH_URL\" > \"$AGY_FETCH_OUT\"\nprintf '200\\n\\n'\n"), 0o755)
		origLP := lookPathFn; t.Cleanup(func() { lookPathFn = origLP })
		lookPathFn = func(name string) (string, error) { if name == "wget" { return fakeWget, nil }; return "", exec.ErrNotFound }
		resp, err := defaultFetch(context.Background(), FetchRequest{URL: "https://example.invalid/a", Headers: map[string]string{"Accept": "application/json"}, MaxBytes: 1024})
		if err != nil || resp.StatusCode != 200 || string(resp.Body) != "WGET_BODY" { t.Fatalf("wget fallback: %+v %v", resp, err) }
		lookPathFn = func(name string) (string, error) { if name == "pwsh" { return fakePwsh, nil }; return "", exec.ErrNotFound }
		resp, err = defaultFetch(context.Background(), FetchRequest{URL: "https://example.invalid/b", Headers: map[string]string{"User-Agent": "hud/0.6.7"}, MaxBytes: 1024})
		if err != nil || resp.StatusCode != 200 || string(resp.Body) != "PWSH_BODY:https://example.invalid/b" { t.Fatalf("pwsh fallback: %+v %v", resp, err) }
		lookPathFn = func(string) (string, error) { return "", exec.ErrNotFound }
		if _, err := defaultFetch(context.Background(), FetchRequest{URL: "https://example.invalid/c"}); err == nil { t.Fatal("expected error when no HTTP client exists") }
	}

	// 2. Verify Windows plugin update preserves bin/antigravity-hud.cmd alongside bin/antigravity-hud.exe.
	r := t.TempDir(); cfg := filepath.Join(r, "cfg"); plug := filepath.Join(cfg, "plugins", core.PluginName); data := filepath.Join(cfg, "data")
	for _, d := range []string{filepath.Join(plug, "bin"), filepath.Join(data, "bin")} { _ = os.MkdirAll(d, 0o755) }
	for _, kv := range [][2]string{{"HOME", r}, {"AGY_GEMINI_CONFIG_DIR", cfg}, {"AGY_HUD_DATA_DIR", data}, {"PLUGIN_DATA", data}, {"AGY_HUD_GITHUB_API_URL", ""}, {"AGY_HUD_RELEASE_BASE_URL", ""}} { t.Setenv(kv[0], kv[1]) }
	origV := core.Version; core.Version = "0.1.0"; t.Cleanup(func() { core.Version = origV })
	cmdContent := "@echo off\r\nrem Antigravity HUD portable Windows launcher\r\n"
	_ = os.WriteFile(filepath.Join(plug, "plugin.json"), []byte(`{"name":"antigravity-hud","version":"0.1.0"}`), 0o644)
	_ = os.WriteFile(filepath.Join(plug, "bin", "antigravity-hud.cmd"), []byte(cmdContent), 0o644)
	_ = os.WriteFile(filepath.Join(plug, "bin", "antigravity-hud.exe"), []byte("MZ-OLD"), 0o755)
	mkZip := func(fs map[string][]byte) []byte {
		var b bytes.Buffer; zw := zip.NewWriter(&b)
		for k, d := range fs { w, _ := zw.Create(k); _, _ = w.Write(d) }
		_ = zw.Close(); return b.Bytes()
	}
	sha := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	winBinArc := arcName("0.2.0", "windows", "amd64")
	winBinZip := mkZip(map[string][]byte{"antigravity-hud.exe": []byte("MZ-NEW")})
	// Plugin zip intentionally omits bin/antigravity-hud.cmd to prove preservation fallback works too.
	plugZip := mkZip(map[string][]byte{"plugin.json": []byte(`{"name":"antigravity-hud","version":"0.2.0"}`), "hooks.json": []byte(`{"antigravity-hud":{}}`), "bin/antigravity-hud": []byte("#!/bin/sh\n")})
	cs := fmt.Sprintf("%s  %s\n%s  %s\n", sha(winBinZip), winBinArc, sha(plugZip), PluginArchiveName)
	ft := func(_ context.Context, req FetchRequest) (*FetchResponse, error) {
		switch req.URL {
		case "https://api.github.com/repos/redpeak5421/antigravity-hud/releases/latest": return &FetchResponse{StatusCode: 200, Body: []byte(`{"tag_name":"v0.2.0"}`)}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/checksums.txt": return &FetchResponse{StatusCode: 200, Body: []byte(cs)}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/" + winBinArc: return &FetchResponse{StatusCode: 200, Body: winBinZip}, nil
		case "https://github.com/redpeak5421/antigravity-hud/releases/download/v0.2.0/" + PluginArchiveName: return &FetchResponse{StatusCode: 200, Body: plugZip}, nil
		default: return &FetchResponse{StatusCode: 404}, nil
		}
	}
	res, err := Run(context.Background(), Options{GOOS: "windows", GOARCH: "amd64", Fetcher: ft})
	if err != nil || !res.Updated || !res.PluginUpdated { t.Fatalf("win update: %+v %v", res, err) }
	if b, e := os.ReadFile(filepath.Join(data, "bin", "antigravity-hud.exe")); e != nil || string(b) != "MZ-NEW" { t.Fatalf("win data live exe: %q %v", b, e) }
	if b, e := os.ReadFile(filepath.Join(data, "bin", "antigravity-hud-v0.2.0-windows-amd64.exe")); e != nil || string(b) != "MZ-NEW" { t.Fatalf("win data versioned exe: %q %v", b, e) }
	if _, e := os.Stat(filepath.Join(plug, "bin", "antigravity-hud.exe")); !os.IsNotExist(e) { t.Fatalf("windows plugin dir must stay .exe-free to avoid rename locks, stat err=%v", e) }
	if b, e := os.ReadFile(filepath.Join(plug, "bin", "antigravity-hud.cmd")); e != nil || string(b) != cmdContent { t.Fatalf("win cmd not preserved: %q %v", b, e) }
	if !isLauncherFile(filepath.Join(plug, "bin", "antigravity-hud.cmd")) { t.Fatal("expected .cmd recognized by isLauncherFile") }
}
