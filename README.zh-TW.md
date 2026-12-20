<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

專為 Google Antigravity CLI (`agy`) 打造的狀態列 HUD、PTY 滑鼠封裝器、終端機內圖片預覽器與輪次 Git 影子檢查點工具。

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-零外部依賴-00ADD8?style=flat-square&logo=go)](#一鍵安裝)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#跨平台與全終端支援)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#架構概覽)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · [简体中文](README.zh-CN.md) · **繁體中文** · [日本語](README.ja.md) · [한국어](README.ko.md) · [Русский](README.ru.md) · [Français](README.fr.md) · [Deutsch](README.de.md)

[跨平台與全終端支援](#跨平台與全終端支援) · [一鍵安裝](#一鍵安裝) · [線上更新](#線上更新與免重啟熱生效) · [純淨卸載](#純淨卸載) · [使用說明](#使用說明) · [設定說明](#設定說明與明細) · [命令列參考](#命令列參考)

</div>

---

`antigravity-hud` 讀取 `agy` 的 `statusLine` JSON 以及本機 `transcript.jsonl`、`/swarm` 與 Git 狀態，在 **Windows（原生 ConPTY + Win32 主控台）、macOS、Linux 與 WSL2** 上以低於 3 ms 的延遲繪製終端機 HUD。專案僅使用 Go 1.25+ 標準函式庫編寫（零第三方依賴、零 CGO、零 `net/http` 與 `crypto/tls` 體積膨脹），**無需任何前置依賴**，正常執行期間不發起網路連線，且在 `render` 與 `hook` 路徑下始終回傳 `0` 結束碼，確保 `agy` 狀態列熔斷器維持靜默穩定。

透過純 Go PTY/ConPTY 封裝器（`antigravity-hud wrap`，安裝後自動以 `agy` 函式注入 `zsh`、`bash`、`fish` 與 Windows `PowerShell`）啟動 `agy` 時，無需依賴 `tmux`，也無需面對 OSC 8 連結安全確認彈窗，即可獲得完整的一等公民滑鼠互動體驗：

- 滑鼠懸停在 HUD 膠囊上時會顯示底線，單擊即可展開配額、上下文、Git、媒體、子代理、工具、檢查點與主題等內聯抽屜；**單擊本機目錄膠囊（`📁 ...`）可直接開啟系統檔案管理員（macOS Finder / Windows 與 WSL2 Explorer / Linux `xdg-open`），右鍵點擊複製完整路徑**。
- 封裝器內支援**滑鼠拖曳選取文字即時高亮，放開滑鼠左鍵自動複製到系統剪貼簿**（Windows 與 WSL2 採用原生 Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell，macOS 採用 `pbcopy`，Linux 採用 `wl-copy`/`xclip`/`xsel`，並支援 `tmux` 與 GNU `screen` 的 OSC 52 DCS 透傳），雙擊選詞／路徑／URL 自動複製，觸控板與滾輪平滑回退至終端機原生歷史捲動。
- 採用 DEC 2026（`?2026h`/`?2026l`）同步幀合併避免多行閃爍，並透過編譯快取 AST 讓自訂 `{變數}` 多行版面模板（`lines`）維持近零記憶體配置。
- 主狀態列、`Agents` 抽屜與控制中心 Tab 1（`1: Current Agents`）僅顯示目前對話的子代理與 `/swarm` 成員狀態，跨工作區工作階段與全域運行中代理集中於 Tab 4（`4: Global Settings`）。
- 預設 `standard` 與 `full` 預設集即會顯示帳號方案徽章（`[Ultra]`/`[Pro]`）與綠色配額進度條（`██▎░░`），配額依活躍模型群組拆分（`Gem` 為 Gemini，`C/G` 為 Claude 與 GPT），並顯示 `5h` 與 `week` 視窗餘量、重設倒數、消耗速率（`▲safe`/`▼fast`）與儲備重設次數，亦可透過 `display.quotaDisplay` 將百分比讀數替換為純進度條。
- 視覺與版面高度可自訂：提供 **13 種進度條樣式**（`smooth`、`block`、`shaded`、`parallelogram`、`pill`、`pipe`、`segmented`、`diamond`、`dot`、`star`、`thin`、`braille`、`ascii`）、可調寬度（`0..40`）與多行加厚高度（`1..3`）、**33 個可自訂 Emoji／圖示（`icons.*`）**，以及自由組合多行 `{變數}` 版面模板（`lines`）。
- 貼上（`Cmd+V`/`Ctrl+V`/`Alt+V`）、拖曳或暫存的待發送圖片會顯示為發送前膠囊（`[#1 ui.png 1440×900 🔍 ×]`）。按 `Alt+i` 或點擊 `[🔍]` 可開啟懸浮圖片預覽視窗（優先 Kitty Graphics / iTerm2 OSC 1337，否則回退 24 位元半塊字元 `▀`），支援 100%-400% 縮放、平移、膠片條切換、釘選（`p`）與發送前單張移除（`[×]`）；按 `Enter` 送出剩餘圖片並清理未釘選項目。
- 每輪對話透過 `git stash create` 建立離分支 Git 影子檢查點供 `/undo` 隨時還原（絕不更動 `HEAD`、暫存區或 `refs/stash`）；`/stash` 可將 Prompt 草稿連同待發圖片一併暫存與取出。
- 次級選單（內聯抽屜、控制中心、圖片預覽視窗）支援繁體中文等 8 種語言，主狀態列維持精簡英文與符號。

## 效果預覽

預設 `standard` 預設集（兩行狀態列 + 可選發送前圖片托盤行）：

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

提供四種內建預設集：`compact`（1 行）、`standard`（預設 2 行）、`full`（3 行完整版，含 Token 組成、方案徽章、耗時與自訂統計）與 `zen`（極簡單行專注模式）。點擊 `[◈ Std ▾]` 會在 `compact -> standard -> full` 之間循環切換，不會誤入極簡 `zen` 模式。

懸浮圖片預覽視窗（按 `Alt+i`、點擊 `[🔍]` 或執行 `antigravity-hud media view` 開啟）：

```text
╭─ 🖼 圖片預覽 [1/2] · ui-mockup.png ───────────────────────────────────────── [✕ 關閉 Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ 上一張] [下一張 ▶] [+] [-] [符合] [📌 釘選] [🗑 刪除 ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty 圖形協議 / iTerm2 OSC 1337 / 24 位元半塊 ▀ 畫布 ]                  │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- 縮放 · 0/f 符合 · 方向鍵/WASD 平移 · m 高畫質/字元 · p 釘選 · x 刪除 · 1-9 切換 · Esc ─╯
```

## 跨平台與全終端支援

無需預先安裝 Go、Node、Python、`tmux`、WSL/Git Bash 或系統管理員權限，全平台開箱即用：

| 平台 | 原生 PTY 與主控台引擎 | 多 Shell 自動掛鉤與 PATH 接入 | 剪貼簿、螢幕截圖與檔案管理員 |
| :--- | :--- | :--- | :--- |
| **Windows 10/11**（`amd64`、`arm64`） | 純 Go **ConPTY**（`CreatePseudoConsole`）+ **Win32 主控台** 原始/VT 模式與 120 ms 視窗尺寸即時監聽（`kernel32.dll` / `user32.dll`，零 CGO） | 零接觸 **PowerShell 7 與 Windows PowerShell 5.1** `agy` 封裝 + `bin/antigravity-hud.cmd` 零依賴自舉（水合後 `PATHEXT` 自動執行 `antigravity-hud.exe`）+ **免系統管理員權限 `antigravity-hud.cmd` PATH 墊片** | 原生 Win32 UTF-16 `CF_UNICODETEXT` + PowerShell 圖片剪貼簿、`%USERPROFILE%\Pictures\Screenshots` / OneDrive 截圖探索、Explorer |
| **macOS**（`arm64`、`amd64`） | 純 Go `/dev/ptmx` PTY、原始 `termios`、`TIOCGWINSZ`、即時 `SIGWINCH` | 零接觸 **`zsh`**、**`bash`**、**`fish`** `agy` 封裝 + `~/.local/bin/antigravity-hud` 符號連結 | `pbcopy`/`pbpaste` + OSC 52、macOS 截圖探索、Finder |
| **Linux**（`amd64`、`arm64`）與 **WSL2** | 純 Go `/dev/ptmx` PTY、原始 `termios`、`TIOCGWINSZ`、即時 `SIGWINCH` | 零接觸 **`zsh`**、**`bash`**、**`fish`** `agy` 封裝 + `~/.local/bin/antigravity-hud` 符號連結 | `wl-copy`/`wl-paste`、`xclip`、`xsel` + WSL2 自動回退 `clip.exe`/`powershell.exe`、XDG 截圖探索、`xdg-open` / WSL2 Explorer |

全面適配各類現代終端機（自動偵測真彩／色彩降級、SGR 滑鼠、DEC 2026 同步輸出與最佳圖片協定）：

- **Kitty 圖形協議（Retina 高畫質）：** Kitty、Ghostty、WezTerm、Konsole
- **iTerm2 內聯圖像（OSC 1337）：** iTerm2、WezTerm、Rio、Tabby
- **24 位元真彩半塊字元（`▀`）與通用模式：** Windows Terminal、Alacritty、Warp、Foot、Hyper、macOS Terminal.app、VS Code、Cursor、Zed、JetBrains（`JediTerm`）、VTE/GNOME Terminal、Contour、ConEmu/Cmder、`tmux`、GNU `screen`（含 OSC 52 DCS 透傳）與 Zellij

**Windows** — 在 CMD 或未載入 `agy` 掛鉤的 Shell 中，執行 `antigravity-hud wrap` 啟用單擊。設定 `AGY_HUD_ALTSCREEN=0` 可關閉自動切換替代畫面。Mintty 需要能從 PATH 找到 `stty.exe`。

## 一鍵安裝

在 **Windows（PowerShell / CMD / Git Bash）、macOS、Linux 與 WSL2** 上均零前置依賴、無需複製倉庫或手動執行安裝指令稿，單條指令即可從 GitHub 安裝：

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

需要指定版本或分支時，在網址後加上 `/tree/<ref>`（例如 `.../antigravity-hud/tree/v0.1.0`）；重複執行 `agy plugin install` 會原地升級。

執行 `agy plugin install` 後直接啟動 `agy`，即可自動完成所有安裝與升級同步（全程無需手動執行 `install`）：
- **跨平台啟動自舉（`mcp_config.json`）：** 在 `agy` 啟動時（早於首輪對話）直接以 `"command": "./bin/antigravity-hud"`、`"args": ["mcp"]`、`"cwd": "${PLUGIN_ROOT}"` 拉起無 `/bin/sh` 依賴、零工具、零上下文 Token 佔用的自舉行程，採用零阻塞握手 + 背景水合（絕不拖慢 `agy` 啟動速度）：
  - **macOS / Linux / WSL2 / Git Bash：** `bin/antigravity-hud` 自動下載並依 `checksums.txt` 驗證 SHA-256 的預編譯原生二進位檔（裝有 Go 1.25+ 時可回退本機 `go build`，否則回退最新已驗證 GitHub Release），原地原子替換自身並清除非執行期倉庫檔案（僅保留 `plugin.json`、`hooks.json`、`mcp_config.json`、`bin/antigravity-hud`、`bin/antigravity-hud.cmd`、`skills/`、`assets/` 與 `LICENSE`）。
  - **Windows（PowerShell / CMD）：** 首次冷啟動時由 Windows `PATHEXT` 自動將 `./bin/antigravity-hud` 解析到零依賴批次啟動器 `bin/antigravity-hud.cmd`，透過內建 `curl.exe` 與 `tar.exe`（回退 PowerShell）下載並驗證 SHA-256 後，將執行期二進位檔寫入 `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe`（位於 `plugins\antigravity-hud` 外部，徹底避免 `agy plugin install` / 卸載時發生檔案鎖定錯誤）。
- **零接觸多 Shell 掛鉤與免管理員 PATH 接入（`installer.EnsureInstalled()`）：** 附帶版本戳自動同步首次安裝及後續每次升級：
  - 原子寫入 `~/.gemini/antigravity-cli/settings.json`（Windows 為 `%USERPROFILE%\.gemini\antigravity-cli\settings.json`）的 `statusLine`（無損保留現有設定，並備份原有 `statusLine` 指令供卸載時還原）、產生預設 `config.json`（預設關閉 `osc8Links`/`osc8Actions` 以避免終端機連結彈窗，系統級協議處理器需明確執行 `antigravity-hud setup-links` 啟用）。
  - Unix 平台於 `~/.local/bin`（或可寫入的 `$PATH` 目錄）維護 `antigravity-hud` 符號連結；**Windows 平台在無系統管理員權限／未開啟開發人員模式時自動改為寫入輕量 `antigravity-hud.cmd` PATH 墊片**。
  - 自動冪等寫入無寫死路徑的動態 `agy` PTY 封裝掛鉤，完整涵蓋 **`zsh`**（`~/.zshrc` 與 `$ZDOTDIR/.zshrc`）、**`bash`**（`~/.bashrc` 與現有 `~/.bash_profile`）、**`fish`**（`~/.config/fish/conf.d/antigravity-hud.fish`）與 **Windows `PowerShell`**（PowerShell 7 與 Windows PowerShell 5.1 設定檔，可透過 `AGY_HUD_SKIP_SHELL_RC=1` 或 `--shell-hook=false` 停用），並通知活躍工作階段立即重繪。
  - 若全新環境首次啟動 `agy` 時因 `settings.json` 原先尚無 `statusLine` 而未於當次立刻顯示，執行一次 `/statusline on` 或重新開啟 `agy` 即可；新開終端機分頁（或重載一次 Shell 設定）即可啟用直連 PTY/ConPTY 滑鼠單擊抽屜。
- 若需自訂參數（例如疊加顯示於預設列下方或停用 PTY 封裝）或手動修復，仍可執行 `antigravity-hud install [--stack] [--shell-hook=false]`；使用 `antigravity-hud doctor` 執行零網路系統診斷。

從原始碼或獨立 Go 工具鏈安裝：

```sh
# 本機 Git 倉庫安裝（./bin/antigravity-hud 會將建置快取放在 bin/.antigravity-hud-<os>-<arch>，保持 git 狀態乾淨）
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# 獨立 Go 二進位檔安裝（需 Go 1.25+，安裝至 $GOPATH/bin）
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## 線上更新與免重啟熱生效

使用 `update`（別名 `upgrade`、`self-update`）直接從 GitHub 檢查並安裝已驗證更新：

```sh
antigravity-hud update --check              # 僅檢查最新版本，不異動本機檔案
antigravity-hud update                      # 更新至最新 GitHub Release（SHA-256 驗證，失敗自動回滾）
antigravity-hud update --version v0.2.0     # 安裝指定版本
antigravity-hud update --main               # 直接更新至 main 分支最新程式碼
```

常用參數：`--force`（在 Git 倉庫內強制重裝／覆蓋）、`--repo <owner/repo>`（覆寫 `$AGY_HUD_REPO`，預設 `redpeak5421/antigravity-hud`）與 `--json`（結構化 JSON 輸出）。

所有更新與設定變更（`antigravity-hud update`、`agy plugin install`、`config set`、`preset`、`theme`）皆支援免重啟、免重載環境的熱生效機制，無需重啟 `agy` 或重載 Shell 設定：
- 覆蓋升級現有二進位檔時，`bin/antigravity-hud` / `bin/antigravity-hud.cmd` 執行非阻塞背景水合（`AGY_HUD_BG_HYDRATE=1`），被動 `render`/`hook` 呼叫立即回應，絕不掉幀或逾時。
- 更新與設定變更會自動通知活躍工作階段（Unix 下廣播 `SIGWINCH`），執行中的 `agy` 視窗會立即以新版本與新設定重繪。
- 長駐 `antigravity-hud wrap` 會偵測磁碟上的新版二進位檔，在不重啟 `agy` 的情況下將 `agy-hud://` 點擊、`Alt+h` 控制中心與 `Alt+i` 圖片預覽視窗（`AGY_HUD_MODAL_CHILD=1`）熱委派給新二進位檔執行。
- 長駐 `antigravity-hud dock` 會在同一個多工器窗格內透過 `syscall.Exec` 原地熱重啟。
- 動態 `agy` Shell 掛鉤（`zsh` / `bash` / `fish` / `PowerShell`）與 PATH 符號連結／Windows `antigravity-hud.cmd` 墊片自動解析升級後版本，全程無需重新載入環境。

發佈更新維持零 `net/http`/`crypto/tls` 依賴，依序嘗試 `curl` → `wget` → `powershell.exe`/`pwsh`（`Invoke-WebRequest`），驗證 `checksums.txt` SHA-256 後原子切換外掛套件（`antigravity-hud-plugin.zip`，Windows 下同時保留 `bin/antigravity-hud.cmd` 與 `bin/antigravity-hud.exe`）與原生二進位檔，失敗時自動回滾；若倉庫尚未建立 Release，則自動回退至 `--main` 流程。`doctor` 僅讀取本機快取的檢查結果（`update-check.json`），診斷時不連線網路。

## 純淨卸載

`antigravity-hud uninstall`（別名：`clean-uninstall`、`purge`、`remove`）預設執行**純淨卸載**——自動移除所有外掛檔案、掛鉤、PATH 符號連結／墊片、系統協議處理器以及外掛寫入磁碟的所有資料與快取；對於**外掛記錄檔，則會互動式詢問使用者確認是否一併刪除**。

```sh
antigravity-hud uninstall                   # 互動式純淨卸載（存在外掛日誌時提示 [y/N] 確認）
antigravity-hud uninstall --keep-logs       # 純淨卸載並保留外掛日誌（plugin_data/antigravity-hud/logs/）
antigravity-hud uninstall --delete-logs     # 純淨卸載並直接刪除外掛日誌（免互動確認）
antigravity-hud uninstall --soft            # 舊版軟卸載：僅移除 statusLine 與 Shell 掛鉤，保留外掛與資料
```

| 參數 | 預設值（純淨卸載） | 說明 |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | 互動詢問 `[y/N]` | 免確認直接刪除外掛日誌（`plugin_data/antigravity-hud/logs/` 與外掛資料根目錄的 `*.log`/`*.jsonl`） |
| `--keep-logs` | — | 免確認保留外掛日誌檔案 |
| `-y`, `--yes` | `false` | 非互動確認（一併刪除外掛日誌） |
| `--restore` | `true`（純淨卸載）/ `false`（`--soft`） | 若存在卸載前備份的 `statusLine`，自動還原至 `settings.json` |
| `--soft`, `--keep-data` | `false` | 僅解除 `settings.json` 與 Shell 掛鉤，保留 `plugins/antigravity-hud` 與 `plugin_data/antigravity-hud` |
| `--json` | `false` | 輸出結構化 JSON 清理報告（`CleanUninstallReport`） |

- **在 `agy` 內透過 `/hud` 或 `/plugins` 卸載：**
  - 請 `/hud` 協助卸載時，Agent 會先詢問使用者是否要刪除日誌，再依回覆呼叫 `--keep-logs` 或 `--delete-logs`。
  - 透過 `agy` 原生 `/plugins` 介面或 `agy plugin uninstall antigravity-hud` 卸載外掛後，下次 `settings.json` 觸發檢查時會自動完成純淨清理（日誌預設保留直到明確刪除）。
- **自動清理項目：**
  1. 呼叫 `agy plugin uninstall antigravity-hud` 解除註冊，並徹底刪除 `~/.gemini/config/plugins/antigravity-hud` 與升級殘留的 `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*` 目錄。
  2. 停止執行中的 `dock-*.pid` 背景行程，移除或還原 `settings.json` 中的 `statusLine`（無損保留其餘設定鍵值與大整數精度）。
  3. 清除 `zsh`、`bash`、`fish` 與 Windows PowerShell 7 / 5.1（含 OneDrive `Documents`）中的所有受管 `agy` 掛鉤；若 PowerShell 或 `fish` 設定檔原本僅由外掛建立且移除後為空，則一併刪除空檔與空目錄。
  4. 移除 `~/.local/bin/antigravity-hud`、使用者 `PATH` 目錄符號連結與 Windows `.cmd` 墊片。
  5. 反註冊（macOS `lsregister -u`）並刪除系統 `agy-hud://` 協議處理器（`.app`、Windows `HKCU` 登錄檔項目、Linux `.desktop` 檔案）。
  6. 清空 `plugin_data/antigravity-hud/` 內的 `config.json`、`bin/`、`cache/`、`state/`、`staged/`、`stashes/`、`checkpoints/`、`integrations/` 與各類標記檔，相容清理舊版 `~/.gemini/antigravity-cli/hud/config.json`、自訂 `$AGY_HUD_CONFIG`（檔名含 `antigravity-hud`）、各對話 `brain/*/scratch/hud-staged` 與 `/tmp` / `%TEMP%` 暫存檔。
  7. Windows 執行中 `.exe` 防鎖自刪：透過 NTFS 同磁碟重新命名將目前 `antigravity-hud.exe` 移至 `%TEMP%`，使 `plugin_data\antigravity-hud` 可同步刪淨，結束後由分離的隱藏背景 `cmd.exe` 延遲 1 秒收尾刪除（`.cmd` 墊片採用單行 `"..." %* & exit /b`，避免出現找不到批次檔錯誤）。
- **安全邊界：** 絕不會修改或刪除 Antigravity CLI 自身日誌（`~/.gemini/antigravity-cli/log/`）或任何對話紀錄檔（`transcript*.jsonl`）。

## 使用說明

| 執行介面 | 啟動方式 | 用途 |
| :--- | :--- | :--- |
| `wrap`（預設） | `agy`（透過 Shell 掛鉤）或 `antigravity-hud wrap` | 純 Go PTY/ConPTY 封裝器，支援滑鼠懸停底線、單擊抽屜、滾輪原生回退與 DEC 2026 防閃爍合併幀。 |
| `media view` | `Alt+i`、`[🔍]` 或 `antigravity-hud media view` | 懸浮圖片預覽視窗（Kitty / iTerm2 / 24 位元 `▀`），支援 100%-400% 縮放、平移、膠片條、釘選與發送前刪除。 |
| `dashboard` | `Alt+h`、`[≡]` 或 `antigravity-hud dashboard` | 四分頁全螢幕控制中心：`1: 目前代理`、`2: 上下文與配額`、`3: Git/媒體/暫存`、`4: 全域設定`。 |
| `dock` | `antigravity-hud dock` | `tmux`、WezTerm、Kitty 或 Zellij 內的可選雙行底部停靠窗格。 |
| `render` | 由 `settings.json` `statusLine` 自動觸發 | 無狀態 stdin→stdout ANSI 繪製器，保證回傳 `0`，不進行 PTY 封裝。 |

常用快捷鍵：

| 所在介面 | 快捷鍵 | 功能 |
| :--- | :--- | :--- |
| `wrap` 內 | `Alt+i` / `Alt+h` | 開啟圖片預覽視窗 / 切換四分頁控制中心 |
| 圖片預覽視窗 | `+` `-` `0` `f` | 縮放 100%-400% / 符合視窗 |
| 圖片預覽視窗 | 方向鍵、`hjkl`、`wasd`、滾輪 | 放大後平移畫布；100% 比例下切換上／下一張 |
| 圖片預覽視窗 | `1`-`9`、`[` `]`、`Tab` | 於底部膠片條快速切換圖片 |
| 圖片預覽視窗 | `m` / `p` / `x` / `Esc` | 切換高畫質/24 位元畫質 / 釘選圖片 / 移除待發送圖片 / 關閉預覽 |
| 控制中心 | `1`-`4`、`Tab` / `j` `k` | 切換分頁 / 移動游標 |
| 控制中心 | `p` / `t` / `g` / `u` / `q` | 循環切換預設集 / 主題 / 次級選單語言 / 還原最新檢查點 / 關閉 |

內建斜線技能（直接在 `agy` 對話中使用）：
- `/hud`：切換預設集、主題、次級選單語言、元件開關、線上更新、純淨卸載與 `doctor` 診斷。
- `/img`：檢查、最佳化圖片體積（`media optimize`，自動將 Retina 剪貼簿截圖縮放至 `<= 1280px`）、僅清除剪貼簿圖片保留文字或預覽待發送附件。
- `/undo`：列出、檢視差異並還原每輪對話的 Git 影子檢查點（`checkpoint list`、`checkpoint diff <n>`、`checkpoint restore <n> [file...]`）。
- `/stash`：將尚未發出的 Prompt 草稿連同已暫存圖片一併寄存與取出還原（`stash push "<msg>"`、`stash list`、`stash pop <id>`）。

## 設定說明與明細

全部 **137 項設定欄位**、**45+ 自由版面 `{變數}`**、**33 項自訂 Emoji（`icons.*`）**、**13 種進度條樣式**、環境變數與完整 `config.json` 範本皆詳載於 **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**。

設定檔採用 4 層深度合併（優先權由低到高）：
1. 內建預設值（`core.DefaultConfig()`）
2. 使用者設定：`~/.gemini/config/plugin_data/antigravity-hud/config.json`（相容舊路徑：`~/.gemini/antigravity-cli/hud/config.json`）
3. 專案設定：`<workspace>/.agents/antigravity-hud.json` 與 `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` 與環境變數（`AGY_HUD_PRESET`、`AGY_HUD_THEME`、`AGY_HUD_LANG`、`NO_COLOR`、`AGY_HUD_WIDTH` 等）

### 設定模組概覽

| 設定模組 | 欄位數 | 核心可設定項目 | 詳細文件 |
| :--- | :---: | :--- | :--- |
| **頂層設定 (`Config`)** | 13 | `preset`（4 種預設集）、`theme`（8 套純前景色主題）、`language`（8 種次級選單語言）、`lineLayout`、`lineWrap`、`elementOrder`、`lines`（`{變數}` 自由多行模板）、`separator`、`pathLevels`（`0..6`）、`iconMode`、`osc8Links`/`osc8Actions`、`preferredEditor` | [§2 頂層設定](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **自由版面變數 (`lines`)** | 45+ 變數 | 自由組合 `{model}`、`{project}`、`{git}`、`{context}`、`{quota}` 等 14 個組合模組，以及 `{model_name}`、`{effort}`、`{git_branch}`、`{context_bar}`、`{plan}`、`{quota_bar}`、`{quota_gem}`、`{cost}`、`{duration}` 等 31 個原子變數，空子句與空行自動摺疊 | [§3 全元素變數](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **顯示與進度條 (`display`)** | 45 | 全部元件開關（`showPlanTier`、`quotaBarEnabled`、`showToast`、`toastStyle` 懸浮氣泡/獨立末行、`showClipboard` 等）、**13 種進度條樣式**（`barStyle`：`smooth` / `block` / `shaded` / `parallelogram` / `pill` / `pipe` / `segmented` / `diamond` / `dot` / `star` / `thin` / `braille` / `ascii`）、寬高自訂（`barWidth` `0..40`、`barHeight` `1..3`）、**用量配額進度條模式**（`quotaDisplay`：`summary` / `bar` / `bar-only` / `bar-percent` / `percent`、`quotaBarWidth`、`quotaBarStyle`） | [§5 顯示與進度條](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **自訂 Emoji (`icons`)** | 33 | 自訂或隱藏（`"none"`）全部圖示與 Emoji，例如 `icons.context`（別名 `brain`）、`icons.quota`（別名 `battery`）、`icons.project`（別名 `folder`）、`icons.model`、`icons.git`、`icons.speed`、`icons.swarm`、`icons.checkpoint` 等 | [§9 自訂圖示](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`、`showDirty`、`showAheadBehind`、`showFileStats`、`showStash`、`showWorktree`、`showCheckpoints`、`useIcon`、`timeoutMs`、`cacheTtlSeconds` | [§4 Git 設定](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **門檻與檢查點** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`、`quotaLowWarning`/`quotaLowCritical`、`mediaLargeBytes`、`costMinUsd`；`autoCheckpoint`、`maxCheckpoints`、`maxUntrackedFileBytes` | [§6 & §7 門檻與檢查點](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **色彩權杖 (`colors`)** | 24 | 覆寫目前主題的任一語意顏色權杖（支援 `#RRGGBB`、256 色序號與 ANSI-16 名稱） | [§8 自訂色彩](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

常用 CLI 設定範例：

```sh
antigravity-hud config list
antigravity-hud config set language zh-TW                       # 切換次級選單為繁體中文
antigravity-hud config set theme tokyo-night                    # 切換主題
antigravity-hud config set display.barStyle parallelogram       # 切換進度條樣式（共 13 種）
antigravity-hud config set display.barWidth 12                  # 自訂進度條寬度（0..40）
antigravity-hud config set display.barHeight 2                  # 多行加厚進度條（1..3 行）
antigravity-hud config set display.quotaDisplay bar             # 用量配額替換為進度條
antigravity-hud config set icons.context "🧬"                   # 自訂 🧠 Emoji（設為 none 隱藏）
antigravity-hud config set icons.quota "⚡"                     # 自訂 🔋 Emoji
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## 命令列參考

```text
antigravity-hud [render]                              從 stdin JSON 繪製狀態列 HUD（<3ms）
antigravity-hud wrap [agy 參數...]                    於純 Go PTY 封裝器內啟動 agy（別名：start、agy）
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                開啟四分頁控制中心
antigravity-hud dock [spawn|toggle|--once]            啟動可選雙行終端機底部停靠窗格
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              管理 Prompt 草稿與暫存圖片
antigravity-hud config [list|show|get|set|reset|path] 檢視或修改設定
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                執行互動動作 URI
antigravity-hud install [--stack] [--shell-hook=false]  自訂參數安裝或手動修復（首次啟動已自動完成）
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   純淨卸載（自動清理所有檔案與掛鉤，日誌互動確認）
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                純淨卸載別名（purge）
antigravity-hud setup-links                           產生 tmux、WezTerm 與系統 agy-hud:// 處理器
antigravity-hud doctor                                執行 CLI、設定、二進位檔與快取更新診斷
antigravity-hud hook <event>                          hooks.json 生命週期掛鉤處理器
antigravity-hud mcp                                   mcp_config.json 零工具 stdio 啟動自舉 MCP 服務
antigravity-hud bench [--runs 50]                     測量繪製延遲
antigravity-hud version                               輸出版本號碼
```

## 架構概覽

冷啟動 `render` p99 延遲約 `1.8-2.7 ms`（未變動的對話尾端 `< 0.05 ms`），**零外部 Go 依賴**、`CGO_ENABLED=0`、**零 `net/http` / `crypto/tls` 體積膨脹**，在 Windows 採用純 Go ConPTY 與 Win32 Console API、Unix 採用 `/dev/ptmx`，內建編譯快取自訂版面 AST（`sync.Map`），執行期 0 網路請求。完整 20 個 Go 套件結構、PTY/ConPTY 與 DEC 2026 繪製細節、全平台零接觸自舉、多 Shell 掛鉤、無阻塞背景水合、免重啟熱生效以及 `curl`/`wget`/`PowerShell`/`file://` 更新回滾機制詳見 [ARCHITECTURE.md](ARCHITECTURE.md)。

## 授權條款

[MIT](LICENSE) (c) 2026 redpeak5421.
