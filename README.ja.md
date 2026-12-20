<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Google Antigravity CLI (`agy`) 向けのステータスライン HUD、PTY マウスラッパー、ターミナル内画像ビューア、ターンごとの Git シャドウチェックポイントツール。

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-外部依存ゼロ-00ADD8?style=flat-square&logo=go)](#インストール)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#プラットフォームと端末対応)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#アーキテクチャ)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · **日本語** · [한국어](README.ko.md) · [Русский](README.ru.md) · [Français](README.fr.md) · [Deutsch](README.de.md)

[プラットフォームと端末対応](#プラットフォームと端末対応) · [インストール](#インストール) · [アップデート](#アップデートと再起動不要の即時反映) · [クリーンアンインストール](#クリーンアンインストール) · [使い方](#使い方) · [設定](#設定リファレンス) · [CLI リファレンス](#cli-リファレンス)

</div>

---

`antigravity-hud` は `agy` の `statusLine` JSON とローカルの `transcript.jsonl`、`/swarm`、Git 状態を読み取り、**Windows（ネイティブ ConPTY + Win32 コンソール）、macOS、Linux、WSL2** 上で 3 ms 未満でターミナル HUD を描画します。Go 1.25+ 標準ライブラリのみで実装されており（サードパーティ依存ゼロ、CGO ゼロ、`net/http` / `crypto/tls` 肥大化ゼロ）、**事前の外部ツールは一切不要**です。通常動作中にネットワーク通信を行わず、`render` および `hook` パスでは常に終了コード `0` を返すため、`agy` のステータスライン遮断機能（circuit breaker）が作動しません。

Pure Go 製 PTY/ConPTY ラッパー（`antigravity-hud wrap`。`zsh`、`bash`、`fish`、Windows `PowerShell` へ `agy` 関数として自動導入）経由で `agy` を起動すると、`tmux` や OSC 8 リンク確認ダイアログなしでファーストクラスのマウス操作が利用できます：

- HUD カプセルにマウスオーバーすると下線が表示され、クリックでクォータ・コンテキスト・Git・画像・サブエージェント・ツール・チェックポイント・テーマの各インラインドロワーを開けます。**ローカルディレクトリカプセル（`📁 ...`）をクリックするとファイルマネージャー（macOS Finder / Windows & WSL2 Explorer / Linux `xdg-open`）で直接開き、右クリックでフルパスをコピーできます**。
- ラッパー内で**ドラッグ選択がリアルタイムにハイライトされ、ボタンを離すとシステムクリップボードへ自動コピーされます**（Windows & WSL2 はネイティブ Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell、macOS は `pbcopy`、Linux は `wl-copy`/`xclip`/`xsel`、`tmux` / GNU `screen` の OSC 52 DCS パススルーにも対応）。ダブルクリックで単語・パス・URL をコピーでき、ホイールやトラックパッドのスクロールはターミナル標準のスクロールバックへ自然に譲ります。
- DEC 2026（`?2026h`/`?2026l`）同期フレーム合成により複数行のちらつきを防ぎ、コンパイル済みキャッシュ AST によってカスタム `{変数}` 複数行テンプレート（`lines`）をほぼゼロアロケーションで評価します。
- メインバー、`Agents` ドロワー、ダッシュボード Tab 1（`1: Current Agents`）には現在の会話のサブエージェントと `/swarm` メンバーのみを表示し、ワークスペース横断セッションとグローバルエージェントは Tab 4（`4: Global Settings`）にまとめて表示します。
- デフォルトの `standard` / `full` プリセットではプランバッジ（`[Ultra]`/`[Pro]`）と緑色のクォータバー（`██▎░░`）を表示し、アクティブモデル群（Gemini は `Gem`、Claude/GPT は `C/G`）ごとに `5h`・`week` 枠、リセット残り時間、消費ペース（`▲safe`/`▼fast`）、繰越リセットを表示します（`display.quotaDisplay` でパーセント表示をバー表示に置き換え可能）。
- 見た目とレイアウトを自在にカスタマイズ可能：**13 種類のプログレスバースタイル**（`smooth`、`block`、`shaded`、`parallelogram`、`pill`、`pipe`、`segmented`、`diamond`、`dot`、`star`、`thin`、`braille`、`ascii`）、幅（`0..40`）・複数行の高さ（`1..3`）、**33 種の絵文字／アイコン（`icons.*`）**、自由な `{変数}` 複数行レイアウト（`lines`）に対応しています。
- 貼り付け（`Cmd+V`/`Ctrl+V`/`Alt+V`）、ドラッグ、ステージされた送信前画像は `[#1 ui.png 1440×900 🔍 ×]` として表示されます。`Alt+i` または `[🔍]` でフローティング画像プレビュー（Kitty Graphics / iTerm2 OSC 1337、または 24-bit 半ブロック `▀`）を開き、100%〜400% ズーム・パン・フィルムストリップ切替・ピン留め（`p`）・送信前の個別削除（`[×]`）が行えます。`Enter` を押すと残りの画像が送信され、未固定のエントリがクリアされます。
- 各ターンでブランチを汚さない Git シャドウチェックポイント（`git stash create`。`HEAD`・`.git/index`・`refs/stash` には一切触れません）を作成して `/undo` で復元でき、`/stash` でプロンプト下書きと画像をまとめて退避できます。
- ドロワー・ダッシュボード・画像ビューアの UI は日本語を含む 8 言語に対応しています（メイン HUD バー自体は英語と記号でコンパクトに保たれます）。

## プレビュー

デフォルトの `standard` プリセット（2 行 + 任意の送信前メディアトレイ行）：

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

4 つのプリセットが利用可能です：`compact`（1 行）、`standard`（デフォルト 2 行）、`full`（トークン内訳・プランバッジ・経過時間・カスタム数を含む 3 行）、`zen`（最小限の 1 行フォーカスバー）。`[◈ Std ▾]` をクリックすると `compact -> standard -> full` の順で切り替わり、意図せず `zen` に入るのを防ぎます。

フローティング画像プレビューウィンドウ（`Alt+i`、`[🔍]`、または `antigravity-hud media view`）：

```text
╭─ 🖼 画像プレビュー [1/2] · ui-mockup.png ────────────────────────────────── [✕ 閉じる Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ 前へ] [次へ ▶] [+] [-] [全体] [📌 固定] [🗑 削除 ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty Graphics / iTerm2 OSC 1337 / 24-bit ▀ キャンバス ]                 │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- ズーム · 0/f 全体 · 矢印/WASD 移動 · m HD/24b · p 固定 · x 削除 · 1-9 切替 · Esc ────╯
```

## プラットフォームと端末対応

Go、Node、Python、`tmux`、WSL/Git Bash、管理者権限のいずれも不要で、全デスクトップ OS でそのまま動作します：

| プラットフォーム | ネイティブ PTY / コンソールエンジン | シェル自動フック & PATH | クリップボード・スクショ・ファイラー |
| :--- | :--- | :--- | :--- |
| **Windows 10/11** (`amd64`, `arm64`) | Pure-Go **ConPTY** (`CreatePseudoConsole`) + **Win32 コンソール** raw/VT モード & 120 ms リサイズ監視 (`kernel32.dll` / `user32.dll`, CGO ゼロ) | ゼロタッチ **PowerShell 7 & Windows PowerShell 5.1** `agy` フック + `bin/antigravity-hud.cmd`（`PATHEXT` で `antigravity-hud.exe` へ自動解決）+ **非管理者 `antigravity-hud.cmd` PATH シム** | ネイティブ Win32 UTF-16 `CF_UNICODETEXT` + PowerShell 画像クリップボード、`%USERPROFILE%\Pictures\Screenshots` / OneDrive 検出、Explorer |
| **macOS** (`arm64`, `amd64`) | Pure-Go `/dev/ptmx` PTY、raw `termios`、`TIOCGWINSZ`、リアルタイム `SIGWINCH` | ゼロタッチ **`zsh`** / **`bash`** / **`fish`** `agy` フック + `~/.local/bin/antigravity-hud` シンボリックリンク | `pbcopy`/`pbpaste` + OSC 52、macOS スクショ検出、Finder |
| **Linux** (`amd64`, `arm64`) & **WSL2** | Pure-Go `/dev/ptmx` PTY、raw `termios`、`TIOCGWINSZ`、リアルタイム `SIGWINCH` | ゼロタッチ **`zsh`** / **`bash`** / **`fish`** `agy` フック + `~/.local/bin/antigravity-hud` シンボリックリンク | `wl-copy`/`wl-paste`、`xclip`、`xsel` + WSL2 自動フォールバック（`clip.exe`/`powershell.exe`）、XDG スクショ検出、`xdg-open` / WSL2 Explorer |

主要モダンターミナルを自動判別し、TrueColor・SGR マウス・DEC 2026 同期出力・最適な画像プロトコルを自動選択します：

- **Kitty Graphics Protocol (Retina HD)：** Kitty、Ghostty、WezTerm、Konsole
- **iTerm2 インライン画像 (OSC 1337)：** iTerm2、WezTerm、Rio、Tabby
- **24-bit TrueColor ハーフブロック (`▀`) & 汎用モード：** Windows Terminal、Alacritty、Warp、Foot、Hyper、macOS Terminal.app、VS Code、Cursor、Zed、JetBrains (`JediTerm`)、VTE/GNOME Terminal、Contour、ConEmu/Cmder、`tmux`、GNU `screen`（OSC 52 DCS パススルー対応）、Zellij

**Windows** — CMD や `agy` フックのないシェルでは `antigravity-hud wrap` でクリック操作を有効にします。`AGY_HUD_ALTSCREEN=0` で代替画面への自動切り替えを無効にできます。Mintty では PATH に `stty.exe` が必要です。

## インストール

**Windows（PowerShell / CMD / Git Bash）、macOS、Linux、WSL2** のすべてで外部依存ゼロ・手動セットアップスクリプト不要のワンコマンドインストールが可能です：

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

特定のタグやブランチを指定するには末尾に `/tree/<ref>`（例：`.../antigravity-hud/tree/v0.1.0`）を付けます。再度 `agy plugin install` を実行するとその場でアップグレードされます。

`agy plugin install` 実行後に `agy` を起動するだけで、インストールとアップグレード同期がすべて自動完了します：
- **クロスプラットフォーム起動ブートストラップ (`mcp_config.json`)：** `agy` 起動直後に `/bin/sh` 依存ゼロ・ツールゼロ・コンテキストトークン消費ゼロの stdio ブートストラッパー（`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`）が非ブロッキングのバックグラウンドハイドレーションを実行するため、低速・オフライン環境でも `agy` の起動が遅延しません：
  - **macOS / Linux / WSL2 / Git Bash：** `bin/antigravity-hud` が `checksums.txt` で SHA-256 検証済みのリリースバイナリを取得し（Go 1.25+ がある場合はローカルビルド、それ以外は最新検証済みリリースへフォールバック）、自身をアトミックに置換してランタイム不要ファイル（`.git`・ソースコード・ドキュメント等）を整理します。
  - **Windows (PowerShell & CMD)：** 初回コールドスタート時は Windows の `PATHEXT` により `./bin/antigravity-hud` がゼロ依存の `bin/antigravity-hud.cmd` へ自動解決され、標準の `curl.exe` と `tar.exe`（PowerShell フォールバック付き）で SHA-256 検証済みアーカイブを取得し、`%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe` へ配置します（`plugins\antigravity-hud` 外に置くことで Windows のファイルロックによる `install`/`uninstall` 失敗を防ぎます）。
- **ゼロタッチのマルチシェル & PATH 自動配線 (`installer.EnsureInstalled()`)：**
  - `~/.gemini/antigravity-cli/settings.json`（Windows は `%USERPROFILE%\.gemini\antigravity-cli\settings.json`）へ `statusLine` をアトミックに書き込み（既存設定を保持し、元のコマンドを `uninstall --restore` 用にバックアップ）、デフォルトの `config.json` を作成します（リンクポップアップを防ぐため `osc8Links` / `osc8Actions` は初期値オフ）。
  - Unix では `~/.local/bin/antigravity-hud` シンボリックリンク、Windows では管理者権限や開発者モード不要の `antigravity-hud.cmd` PATH シムを自動作成します。
  - **`zsh`**（`~/.zshrc` & `$ZDOTDIR/.zshrc`）、**`bash`**（`~/.bashrc` & 既存の `~/.bash_profile`）、**`fish`**（`~/.config/fish/conf.d/antigravity-hud.fish`）、**Windows `PowerShell`**（PS 7 & PS 5.1）へ動的 `agy` ラッパーフックを冪等に書き込みます（`AGY_HUD_SKIP_SHELL_RC=1` または `--shell-hook=false` で無効化可）。
  - 初回起動時に `settings.json` にまだ `statusLine` が無かった場合、`/statusline on` を実行するか `agy` を一度再起動すると表示されます。新しいターミナルタブを開く（またはシェル設定を再読み込みする）とマウスクリック対応のラッパーが有効になります。
- カスタムオプション（`agy` 既定バーの下に重ねる `--stack` 等）や手動修復が必要な場合は `antigravity-hud install [--stack] [--shell-hook=false]` を、ネットワークを使わない自己診断には `antigravity-hud doctor` を利用できます。

ソースコードからのインストール：

```sh
# ローカル Git クローン（./bin/antigravity-hud はビルドを bin/.antigravity-hud-<os>-<arch> にキャッシュし、git status を汚しません）
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# Go ツールチェーンから単体インストール（Go 1.25+、$GOPATH/bin に配置）
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## アップデートと再起動不要の即時反映

`antigravity-hud update`（エイリアス：`upgrade`、`self-update`）で GitHub から検証済みアップデートを適用できます：

```sh
antigravity-hud update --check              # ファイルを変更せず最新リリースを確認
antigravity-hud update                      # 最新の検証済み GitHub Release へ更新
antigravity-hud update --version v0.2.0     # 指定バージョンを固定インストール
antigravity-hud update --main               # main ブランチ最新へ直接更新
```

主なフラグ：`--force`、`--repo <owner/repo>`（`$AGY_HUD_REPO` 上書き）、`--json`。すべての更新と設定変更（`update`、`agy plugin install`、`config set`、`preset`、`theme`）は、`agy` の再起動やシェルの再読み込みなしで即座に反映されます：
- 上書きアップグレード時は `AGY_HUD_BG_HYDRATE=1` によりバックグラウンドで更新し、実行中の `render`/`hook` は即答してフレーム落ちやタイムアウトを防ぎます。
- 更新・設定変更後はアクティブセッションへ再描画通知（Unix では `SIGWINCH`）を送り、開いている `agy` ウィンドウを即座に更新します。
- 長時間起動中の `antigravity-hud wrap` はディスク上の新バイナリを検出し、`agy` を止めずに `agy-hud://` クリック、`Alt+h` ダッシュボード、`Alt+i` 画像ビューア（`AGY_HUD_MODAL_CHILD=1`）を新バイナリへホット委譲します。`dock` も `syscall.Exec` でインプレース再起動します。
- 更新チェッカー・ダウンローダーは `net/http` を使わず `curl` → `wget` → `powershell.exe`/`pwsh` のフォールバックチェーンで `checksums.txt` の SHA-256 を検証し、失敗時は自動ロールバックします。

## クリーンアンインストール

`antigravity-hud uninstall`（エイリアス：`clean-uninstall`、`purge`、`remove`）はデフォルトで**クリーンアンインストール（完全削除）**を実行し、プラグイン本体・フック・PATH リンク／シム・OS プロトコルハンドラ・ディスクへ書き出された全プラグイン関連ファイルを自動削除します。**プラグインログファイルについては、削除するかどうかを対話式で確認します**。

```sh
antigravity-hud uninstall                   # 対話式クリーンアンインストール（ログがある場合 [y/N] で確認）
antigravity-hud uninstall --keep-logs       # プラグインログ（plugin_data/antigravity-hud/logs/）を残して完全削除
antigravity-hud uninstall --delete-logs     # 確認なしでプラグインログも含めて完全削除
antigravity-hud uninstall --soft            # 従来の簡易解除：フックと statusLine のみ外し、プラグイン・データは保持
```

| フラグ | デフォルト（クリーン） | 説明 |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | 対話確認 `[y/N]` | 確認なしでプラグインログ（`plugin_data/antigravity-hud/logs/` およびデータ直下の `*.log`/`*.jsonl`）を削除 |
| `--keep-logs` | — | 確認なしでプラグインログを保持 |
| `-y`, `--yes` | `false` | 非対話確認（ログ削除も含めて `yes`） |
| `--restore` | `true`（クリーン）/ `false`（`--soft`） | `settings.json` の以前バックアップした `statusLine` を自動復元 |
| `--soft`, `--keep-data` | `false` | `statusLine` とシェルフックのみ解除し、`plugins/antigravity-hud` と `plugin_data/antigravity-hud` を残す |
| `--json` | `false` | 構造化 JSON クリーンアップレポート（`CleanUninstallReport`）を出力 |

- **`agy` 内の `/hud` や `/plugins` からの削除：**
  - `/hud` へアンインストールを依頼すると、Agent がまずログを削除するか確認してから `--keep-logs` または `--delete-logs` を実行します。
  - Antigravity 標準の `/plugins` UI または `agy plugin uninstall antigravity-hud` で削除した場合も、次回のフック／ステータスライン確認時に残存データのクリーンアップを自動実行します（ログは明示削除まで保持）。
- **自動削除される対象：**
  1. `agy plugin uninstall antigravity-hud` を実行し、`~/.gemini/config/plugins/antigravity-hud` と残存する `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*` を削除。
  2. 稼働中の `dock-*.pid` プロセスを停止し、`settings.json` の `statusLine` を削除／復元（他のユーザー設定や大きな整数値の精度は完全保持）。
  3. `zsh`、`bash`、`fish`、Windows PowerShell 7 / 5.1（OneDrive `Documents` を含む）の受管 `agy` フックを削除（HUD 専用に作成され中身が空になった PowerShell / `fish` 設定ファイルと空ディレクトリも削除）。
  4. `~/.local/bin/antigravity-hud`、ユーザー `PATH` 内のシンボリックリンク、Windows `.cmd` シムを削除。
  5. OS の `agy-hud://` ハンドラを登録解除（macOS `lsregister -u`）して削除（`.app`、Windows `HKCU` レジストリ、Linux `.desktop`）。
  6. `plugin_data/antigravity-hud/` 配下の `config.json`、`bin/`、`cache/`、`state/`、`staged/`、`stashes/`、`checkpoints/`、`integrations/`、各種スタンプ類、旧 `~/.gemini/antigravity-cli/hud/config.json`、カスタム `$AGY_HUD_CONFIG`、`brain/*/scratch/hud-staged`、`/tmp`・`%TEMP%` 一時ファイルを消去。
  7. Windows で実行中の `.exe` は NTFS 同一ボリュームリネームで `%TEMP%` へ退避し、`plugin_data\antigravity-hud` を同期削除したうえで終了 1 秒後にバックグラウンドで後始末します（`.cmd` シムは単一行 `"..." %* & exit /b` でバッチ消失エラーを防ぎます）。
- **保護境界：** Antigravity CLI 本体のログ（`~/.gemini/antigravity-cli/log/`）および会話トランスクリプト／成果物（`transcript*.jsonl` 等）は一切変更・削除しません。

## 使い方

| サーフェス | 起動方法 | 用途 |
| :--- | :--- | :--- |
| `wrap`（デフォルト） | `agy`（シェルフック経由）または `antigravity-hud wrap` | ホバー下線・単クリックドロワー・ネイティブスクロールバック譲与・DEC 2026 同期出力を備えた Pure-Go PTY ラッパー。 |
| `media view` | `Alt+i`、`[🔍]`、または `antigravity-hud media view` | フローティング画像ビューア（Kitty / iTerm2 / 24-bit `▀`）。100%〜400% ズーム・パン・フィルムストリップ・ピン留め・送信前削除。 |
| `dashboard` | `Alt+h`、`[≡]`、または `antigravity-hud dashboard` | 4 タブ全画面コントロールセンター：`1: 現在のエージェント`、`2: 文脈 & クォータ`、`3: Git/画像/スタッシュ`、`4: グローバル設定`。 |
| `dock` | `antigravity-hud dock` | `tmux`、WezTerm、Kitty、Zellij 向けの任意 2 行ボトムペイン。 |
| `render` | `settings.json` の `statusLine` から自動起動 | 終了コード `0` 保証のステートレス stdin→stdout ANSI レンダラー。 |

主なキーボードショートカット：

| コンテキスト | キー | 操作 |
| :--- | :--- | :--- |
| `wrap` 内 | `Alt+i` / `Alt+h` | 画像プレビューを開く / 4 タブダッシュボードを切替 |
| 画像プレビュー | `+` `-` `0` `f` | 100%〜400% ズーム / 画面に合わせる |
| 画像プレビュー | 矢印、`hjkl`、`wasd`、ホイール | 拡大時はパン移動、100% 時は前後の画像へ切替 |
| 画像プレビュー | `1`-`9`、`[` `]`、`Tab` | フィルムストリップの画像を切替 |
| 画像プレビュー | `m` / `p` / `x` / `Esc` | HD / 24-bit 切替 / ピン留め / 送信前画像を削除 / 閉じる |
| ダッシュボード | `1`-`4`、`Tab` / `j` `k` | タブ切替 / 項目選択 |
| ダッシュボード | `p` / `t` / `g` / `u` / `q` | プリセット / テーマ / UI 言語 / 最新チェックポイント復元 / 閉じる |

`agy` 内のバンドル済みスラッシュスキル：
- `/hud`：プリセット、テーマ、UI 言語、ウィジェット表示切替、更新、クリーンアンインストール、`doctor` を操作します。
- `/img`：画像の検査・最適化（`media optimize`、Retina クリップボード画像を `<= 1280px` へ縮小）・テキスト保持のままクリップボード画像削除・プレビューを行います。
- `/undo`：ターンごとの Git シャドウチェックポイントを一覧・差分確認・復元します（`checkpoint list`、`checkpoint diff <n>`、`checkpoint restore <n> [file...]`）。
- `/stash`：プロンプト下書きとステージ済み画像をまとめて退避・復元します（`stash push "<msg>"`、`stash list`、`stash pop <id>`）。

## 設定リファレンス

全 **137 設定項目**、**45+ レイアウト `{変数}`**、**33 種の絵文字カスタム (`icons.*`)**、**13 種のプログレスバースタイル**、環境変数、コピペ可能な `config.json` 完全テンプレートは **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)** にまとまっています。

設定は次の 4 層でディープマージされます（下ほど優先）：
1. 組み込みデフォルト（`core.DefaultConfig()`）
2. ユーザー設定：`~/.gemini/config/plugin_data/antigravity-hud/config.json`（互換パス：`~/.gemini/antigravity-cli/hud/config.json`）
3. プロジェクト設定：`<workspace>/.agents/antigravity-hud.json` → `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` および環境変数（`AGY_HUD_PRESET`、`AGY_HUD_THEME`、`AGY_HUD_LANG`、`NO_COLOR`、`AGY_HUD_WIDTH` 等）

### 設定セクション概要

| セクション | 項目数 | 主なオプション | 詳細ドキュメント |
| :--- | :---: | :--- | :--- |
| **トップレベル (`Config`)** | 13 | `preset`（4 種）、`theme`（8 種の純前景色テーマ）、`language`（8 言語）、`lineLayout`、`lineWrap`、`elementOrder`、`lines`（`{変数}` テンプレート）、`separator`、`pathLevels`（`0..6`）、`iconMode`、`osc8Links`/`osc8Actions`、`preferredEditor` | [§2 トップレベル](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **自由レイアウト (`lines`)** | 45+ 変数 | `{model}`、`{project}`、`{git}`、`{context}`、`{quota}` などの複合変数（14 種）と `{model_name}`、`{effort}`、`{git_branch}`、`{context_bar}`、`{plan}`、`{quota_bar}`、`{quota_gem}`、`{cost}`、`{duration}` などの個別変数（31 種）を自由に配置可能 | [§3 レイアウト変数](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **表示・バー (`display`)** | 45 | 全ウィジェット表示スイッチ（`showPlanTier`、`quotaBarEnabled`、`showToast`、`toastStyle`: `bubble`/`line`/`inline`/`off`、`showClipboard` 等）、**13 種のバースタイル**（`barStyle`）、サイズ（`barWidth` `0..40`、`barHeight` `1..3`）、**クォータバー表示**（`quotaDisplay`: `summary`/`bar`/`bar-only`/`bar-percent`/`percent`、`quotaBarWidth`、`quotaBarStyle`） | [§5 表示設定](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **絵文字・アイコン (`icons`)** | 33 | すべての絵文字・アイコンを変更または `"none"` で非表示化（`icons.context` / `brain`、`icons.quota` / `battery`、`icons.project` / `folder`、`icons.model`、`icons.git`、`icons.speed` 等） | [§9 アイコン](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`、`showDirty`、`showAheadBehind`、`showFileStats`、`showStash`、`showWorktree`、`showCheckpoints`、`useIcon`、`timeoutMs`、`cacheTtlSeconds` | [§4 Git 設定](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **しきい値・チェックポイント** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`、`quotaLowWarning`/`quotaLowCritical`、`mediaLargeBytes`、`costMinUsd`; `autoCheckpoint`、`maxCheckpoints`、`maxUntrackedFileBytes` | [§6 & §7 しきい値](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **カラー (`colors`)** | 24 | アクティブなテーマ上の任意の色トークンを上書き（`#RRGGBB`、256 色番号、ANSI-16 名） | [§8 カラー](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

```sh
antigravity-hud config list
antigravity-hud config set language ja                          # サブメニューを日本語に設定
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram       # 13 種のバースタイル
antigravity-hud config set display.barWidth 12                  # バー幅 0..40
antigravity-hud config set display.barHeight 2                  # バー高さ 1..3 行
antigravity-hud config set display.quotaDisplay bar             # クォータ残量をバー表示へ置換
antigravity-hud config set icons.context "🧬"                   # 🧠 絵文字をカスタム（"none" で非表示）
antigravity-hud config set icons.quota "⚡"                     # 🔋 絵文字をカスタム
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## CLI リファレンス

```text
antigravity-hud [render]                              stdin JSON から HUD を描画 (<3ms)
antigravity-hud wrap [agy args...]                    Pure-Go PTY ラッパー内で agy を実行 (エイリアス: start, agy)
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                4 タブコマンドセンターを開く
antigravity-hud dock [spawn|toggle|--once]            任意の 2 行マルチプレクサドックを起動
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              プロンプト下書きと画像スタッシュを管理
antigravity-hud config [list|show|get|set|reset|path] 設定の確認・変更
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                アクション URI を実行
antigravity-hud install [--stack] [--shell-hook=false]  カスタムオプション指定や手動修復（初回起動時に自動設定済み）
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   クリーンアンインストール（全ファイルとフックを自動削除、ログは確認）
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                クリーンアンインストールのエイリアス (`purge`)
antigravity-hud setup-links                           tmux・WezTerm・OS の agy-hud:// ハンドラを生成
antigravity-hud doctor                                CLI・設定・バイナリ・更新キャッシュの自己診断
antigravity-hud hook <event>                          hooks.json 用ライフサイクルフックハンドラ
antigravity-hud mcp                                   mcp_config.json 用ゼロツール stdio 自動ブートストラップ MCP サーバー
antigravity-hud bench [--runs 50]                     描画レイテンシを計測
antigravity-hud version                               バージョン表示
```

## アーキテクチャ

コールド状態の `render` レイテンシは p99 で約 `1.8-2.7 ms`（変更のないトランスクリプト末尾では `< 0.05 ms`）で動作し、**外部 Go 依存ゼロ**、`CGO_ENABLED=0`、**`net/http` / `crypto/tls` バイナリ肥大ゼロ**、Windows では Pure-Go ConPTY & Win32 Console API、Unix では `/dev/ptmx`、さらにコンパイル済みレイアウトテンプレート AST キャッシュ（`sync.Map`）と実行時ネットワーク通信ゼロを実現しています。全 20 Go パッケージ構成、PTY/ConPTY と DEC 2026 の内部設計、ゼロタッチ自動導入、非ブロッキングバックグラウンドハイドレーション、再起動不要ホット適用、`curl`/`wget`/`PowerShell`/`file://` 更新とロールバック機構の詳細は [ARCHITECTURE.md](ARCHITECTURE.md) を参照してください。

## ライセンス

[MIT](LICENSE) (c) 2026 redpeak5421.
