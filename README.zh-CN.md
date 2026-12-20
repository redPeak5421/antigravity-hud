<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

面向 Google Antigravity CLI (`agy`) 的状态栏 HUD、PTY 鼠标封装器、终端内图片预览器与轮次 Git 影子检查点工具。

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-零外部依赖-00ADD8?style=flat-square&logo=go)](#一键安装)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#跨平台与全终端支持)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#架构概览)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · **简体中文** · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Русский](README.ru.md) · [Français](README.fr.md) · [Deutsch](README.de.md)

[跨平台与全终端支持](#跨平台与全终端支持) · [一键安装](#一键安装) · [在线更新](#在线更新与免重启热生效) · [纯净卸载](#纯净卸载) · [使用说明](#使用说明) · [配置说明](#配置说明与明细) · [命令行参考](#命令行参考)

</div>

---

`antigravity-hud` 读取 `agy` 的 `statusLine` JSON 以及本地 `transcript.jsonl`、`/swarm` 和 Git 状态，在 **Windows（原生 ConPTY + Win32 控制台）、macOS、Linux 与 WSL2** 上以低于 3 ms 的延迟渲染终端 HUD。项目仅使用 Go 1.25+ 标准库编写（零第三方依赖、零 CGO、零 `net/http` 与 `crypto/tls` 体积膨胀），**无需任何前置依赖**，正常运行时不发起网络请求，并在 `render` 与 `hook` 路径下始终返回 `0` 退出码，确保 `agy` 状态栏熔断器保持静默稳定。

通过纯 Go PTY/ConPTY 封装器（`antigravity-hud wrap`，安装后自动作为 `agy` 函数注入 `zsh`、`bash`、`fish` 与 Windows `PowerShell`）启动 `agy` 时，无需依赖 `tmux`，也彻底告别 OSC 8 链接安全确认弹窗，即可享受完整的一等公民鼠标交互：

- 鼠标悬停 HUD 胶囊时自动显示下划线，单击即可展开配额、上下文、Git、媒体、子代理、工具、检查点与主题等内联抽屉；**单击本地目录胶囊（`📁 ...`）可直接打开系统文件管理器（macOS Finder / Windows 与 WSL2 Explorer / Linux `xdg-open`），右键点击复制完整路径**。
- 封装器内支持**鼠标拖选正文实时高亮并松手自动复制到系统剪贴板**（Windows 与 WSL2 使用原生 Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell，macOS 使用 `pbcopy`，Linux 使用 `wl-copy`/`xclip`/`xsel`，并支持 `tmux` 与 GNU `screen` 的 OSC 52 DCS 透传），双击选词/路径/URL 自动复制，触控板与滚轮平滑回退到终端原生历史滚动。
- 使用 DEC 2026（`?2026h`/`?2026l`）同步帧合并防止多行渲染闪烁，并通过编译缓存 AST 让自定义 `{变量}` 多行模板（`lines`）保持近零内存分配。
- 主状态栏、`Agents` 抽屉以及控制中心 Tab 1（`1: Current Agents`）仅显示当前对话的子代理与 `/swarm` 成员状态，跨工作区会话和全局活跃代理统一归类在 Tab 4（`4: Global Settings`）。
- 默认 `standard` 与 `full` 预设即可显示账号套餐徽章（`[Ultra]`/`[Pro]`）与绿色配额进度条（`██▎░░`），配额按活跃模型组拆分（`Gem` 为 Gemini，`C/G` 为 Claude 与 GPT），同时显示 `5h` 与 `week` 窗口余量、重置倒计时、消耗速率（`▲safe`/`▼fast`）与结余次数，并支持通过 `display.quotaDisplay` 将百分比读数替换为纯进度条。
- 视觉与布局高度可定制：提供 **13 种进度条样式**（`smooth`、`block`、`shaded`、`parallelogram`、`pill`、`pipe`、`segmented`、`diamond`、`dot`、`star`、`thin`、`braille`、`ascii`）、可调宽度（`0..40`）与多行加厚高度（`1..3`）、**33 个可自定义 Emoji/图标（`icons.*`）**，以及自由组合多行 `{变量}` 布局模板（`lines`）。
- 粘贴（`Cmd+V`/`Ctrl+V`/`Alt+V`）、拖入或暂存的待发送图片会显示为发送前胶囊（`[#1 ui.png 1440×900 🔍 ×]`）。按 `Alt+i` 或点击 `[🔍]` 可打开悬浮图片预览窗（优先 Kitty Graphics / iTerm2 OSC 1337，否则回退 24 位半块字符 `▀`），支持 100%-400% 缩放、平移、胶片条切换、固定（`p`）与发送前单张移除（`[×]`）；按 `Enter` 提交剩余图片并清理未固定条目。
- 每轮对话通过 `git stash create` 创建离分支 Git 影子检查点供 `/undo` 随时回滚（绝不改动 `HEAD`、暂存区或 `refs/stash`）；`/stash` 可将 Prompt 草稿连同待发图片一并暂存与恢复。
- 二级菜单（内联抽屉、控制中心、图片预览窗）支持简体中文等 8 种语言，主状态栏保持紧凑英文与图标。

## 效果预览

默认 `standard` 预设（两行状态栏 + 可选发送前图片托盘行）：

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

提供四种内置预设：`compact`（1 行）、`standard`（默认 2 行）、`full`（3 行完整版，含 Token 构成、套餐徽章、耗时与定制统计）与 `zen`（极简单行专注模式）。点击 `[◈ Std ▾]` 会在 `compact -> standard -> full` 之间循环切换，避免误入极简 `zen` 模式。

悬浮图片预览窗（按 `Alt+i`、点击 `[🔍]` 或运行 `antigravity-hud media view` 打开）：

```text
╭─ 🖼 图片预览 [1/2] · ui-mockup.png ───────────────────────────────────────── [✕ 关闭 Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ 上一张] [下一张 ▶] [+] [-] [适应] [📌 固定] [🗑 删除 ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty 图形协议 / iTerm2 OSC 1337 / 24 位半块 ▀ 画布 ]                    │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- 缩放 · 0/f 适应 · 方向键/WASD 平移 · m 高清/字符 · p 固定 · x 删除 · 1-9 切换 · Esc ──╯
```

## 跨平台与全终端支持

无需预先安装 Go、Node、Python、`tmux`、WSL/Git Bash 或管理员权限，全平台开箱即用：

| 平台 | 原生 PTY 与控制台引擎 | 多 Shell 自动钩子与 PATH 接入 | 剪贴板、截图与文件管理器 |
| :--- | :--- | :--- | :--- |
| **Windows 10/11**（`amd64`、`arm64`） | 纯 Go **ConPTY**（`CreatePseudoConsole`）+ **Win32 控制台** 原始/VT 模式与 120 ms 窗口尺寸实时监听（`kernel32.dll` / `user32.dll`，零 CGO） | 零接触 **PowerShell 7 与 Windows PowerShell 5.1** `agy` 封装 + `bin/antigravity-hud.cmd` 零依赖自举（水合后 `PATHEXT` 自动运行 `antigravity-hud.exe`）+ **免管理员权限 `antigravity-hud.cmd` PATH 垫片** | 原生 Win32 UTF-16 `CF_UNICODETEXT` + PowerShell 图片剪贴板、`%USERPROFILE%\Pictures\Screenshots` / OneDrive 截图发现、Explorer |
| **macOS**（`arm64`、`amd64`） | 纯 Go `/dev/ptmx` PTY、原始 `termios`、`TIOCGWINSZ`、实时 `SIGWINCH` | 零接触 **`zsh`**、**`bash`**、**`fish`** `agy` 封装 + `~/.local/bin/antigravity-hud` 软链接 | `pbcopy`/`pbpaste` + OSC 52、macOS 截图发现、Finder |
| **Linux**（`amd64`、`arm64`）与 **WSL2** | 纯 Go `/dev/ptmx` PTY、原始 `termios`、`TIOCGWINSZ`、实时 `SIGWINCH` | 零接触 **`zsh`**、**`bash`**、**`fish`** `agy` 封装 + `~/.local/bin/antigravity-hud` 软链接 | `wl-copy`/`wl-paste`、`xclip`、`xsel` + WSL2 自动回退 `clip.exe`/`powershell.exe`、XDG 截图发现、`xdg-open` / WSL2 Explorer |

全面适配所有现代终端（自动识别真彩/色彩降级、SGR 鼠标、DEC 2026 同步帧与最佳图片渲染协议）：

- **Kitty 图形协议（Retina 高清）：** Kitty、Ghostty、WezTerm、Konsole
- **iTerm2 内联图像（OSC 1337）：** iTerm2、WezTerm、Rio、Tabby
- **24 位真彩半块字符（`▀`）与通用模式：** Windows Terminal、Alacritty、Warp、Foot、Hyper、macOS Terminal.app、VS Code、Cursor、Zed、JetBrains（`JediTerm`）、VTE/GNOME Terminal、Contour、ConEmu/Cmder、`tmux`、GNU `screen`（含 OSC 52 DCS 透传）与 Zellij

**Windows** — 在 CMD 或未加载 `agy` 钩子的 Shell 中，运行 `antigravity-hud wrap` 启用单击。设置 `AGY_HUD_ALTSCREEN=0` 可关闭自动切换备用屏幕。Mintty 需要能从 PATH 找到 `stty.exe`。

## 一键安装

在 **Windows（PowerShell / CMD / Git Bash）、macOS、Linux 与 WSL2** 上均零前置依赖、无需克隆仓库或手动运行安装脚本，单条命令即可直接从 GitHub 安装：

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

需要固定版本或分支时，在地址后追加 `/tree/<ref>`（例如 `.../antigravity-hud/tree/v0.1.0`）；重复执行 `agy plugin install` 会原地升级。

执行 `agy plugin install` 后直接打开 `agy`，即自动完成全部安装与升级同步（全程无需手工执行 `install`）：
- **跨平台启动自举（`mcp_config.json`）：** 在 `agy` 启动时（早于首条对话）直接以 `"command": "./bin/antigravity-hud"`、`"args": ["mcp"]`、`"cwd": "${PLUGIN_ROOT}"` 拉起无 `/bin/sh` 依赖、零工具、零上下文 Token 占用的自举进程，采用零阻塞握手 + 后台水合（绝不拖慢或阻塞 `agy` 启动）：
  - **macOS / Linux / WSL2 / Git Bash：** `bin/antigravity-hud` 自动下载并按 `checksums.txt` 校验 SHA-256 的预编译原生二进制（装有 Go 1.25+ 时可回退本地 `go build`，否则回退最新已验证 GitHub Release），原地原子替换自身并清理非运行期仓库文件（仅保留 `plugin.json`、`hooks.json`、`mcp_config.json`、`bin/antigravity-hud`、`bin/antigravity-hud.cmd`、`skills/`、`assets/` 与 `LICENSE`）。
  - **Windows（PowerShell / CMD）：** 首次冷启动时由 Windows `PATHEXT` 自动将 `./bin/antigravity-hud` 解析到零依赖批处理启动器 `bin/antigravity-hud.cmd`，通过系统自带 `curl.exe` 与 `tar.exe`（回退 PowerShell）下载并校验 SHA-256 后，将运行时二进制写入 `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe`（位于 `plugins\antigravity-hud` 外部，彻底避免 `agy plugin install` / 卸载时出现 Windows 文件锁冲突）。
- **零接触多 Shell 钩子与免管理员 PATH 接入（`installer.EnsureInstalled()`）：** 带版本戳自动同步首次安装及后续每次升级：
  - 原子写入 `~/.gemini/antigravity-cli/settings.json`（Windows 为 `%USERPROFILE%\.gemini\antigravity-cli\settings.json`）的 `statusLine`（无损保留已有配置，并备份原有 `statusLine` 命令供卸载时还原）、生成默认 `config.json`（默认关闭 `osc8Links`/`osc8Actions` 彻底避免终端链接弹窗，可选 OS 协议处理器需显式运行 `antigravity-hud setup-links`）。
  - Unix 平台在 `~/.local/bin`（或用户可写 `$PATH` 目录）维护 `antigravity-hud` 软链接；**Windows 平台在无管理员权限/未开启开发者模式时自动降级写入轻量 `antigravity-hud.cmd` PATH 垫片**。
  - 自动幂等写入无硬编码路径动态 `agy` PTY 封装钩子，全面覆盖 **`zsh`**（`~/.zshrc` 及 `$ZDOTDIR/.zshrc`）、**`bash`**（`~/.bashrc` 及已有 `~/.bash_profile`）、**`fish`**（`~/.config/fish/conf.d/antigravity-hud.fish`）与 **Windows `PowerShell`**（PowerShell 7 与 Windows PowerShell 5.1 配置文件，可通过 `AGY_HUD_SKIP_SHELL_RC=1` 或 `--shell-hook=false` 关闭），并通知活跃会话立即重绘。
  - 若全新机器首次启动 `agy` 时 `settings.json` 原先尚无 `statusLine` 而未在当次立即显示，运行一次 `/statusline on` 或重开一次 `agy` 即可；新开终端标签页（或重载一次 Shell 配置）即可启用直连 PTY/ConPTY 鼠标单击抽屉。
- 如需自定义参数（例如将 HUD 叠加在默认栏下方、或禁用 PTY 封装）或手动修复，仍可运行 `antigravity-hud install [--stack] [--shell-hook=false]`；使用 `antigravity-hud doctor` 进行零网络系统诊断。

从源码或独立 Go 工具链安装：

```sh
# 本地 Git 仓库安装（./bin/antigravity-hud 会将构建缓存放在 bin/.antigravity-hud-<os>-<arch>，保持 git 工作区干净）
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# 独立 Go 二进制安装（需 Go 1.25+，安装到 $GOPATH/bin）
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## 在线更新与免重启热生效

使用 `update`（别名 `upgrade`、`self-update`）从 GitHub 一键检查并安装已校验更新：

```sh
antigravity-hud update --check              # 仅检查最新版本，不改动本地文件
antigravity-hud update                      # 更新到最新 GitHub Release（SHA-256 校验，失败自动回滚）
antigravity-hud update --version v0.2.0     # 安装指定版本
antigravity-hud update --main               # 直接更新到 main 分支最新代码
```

常用参数：`--force`（在 Git 仓库内强制重装/覆盖）、`--repo <owner/repo>`（覆盖 `$AGY_HUD_REPO`，默认 `redpeak5421/antigravity-hud`）与 `--json`（结构化 JSON 输出）。

所有更新与配置修改（`antigravity-hud update`、`agy plugin install`、`config set`、`preset`、`theme`）均采用免重启、免重载环境的热生效机制，无需重启 `agy` 或重载 Shell 配置：
- 覆盖升级已有二进制时，`bin/antigravity-hud` / `bin/antigravity-hud.cmd` 执行非阻塞后台水合（`AGY_HUD_BG_HYDRATE=1`），被动 `render`/`hook` 调用立即返回，不掉帧、不超时。
- 更新与配置变更会自动通知活跃会话（Unix 下广播 `SIGWINCH`），运行中的 `agy` 窗口立即重绘新版本与新设置。
- 长驻 `antigravity-hud wrap` 会检测磁盘上的新版二进制，在不重启 `agy` 的情况下将 `agy-hud://` 点击、`Alt+h` 控制中心与 `Alt+i` 图片预览弹窗（`AGY_HUD_MODAL_CHILD=1`）热委派给新二进制。
- 长驻 `antigravity-hud dock` 会在同一复用器窗格内通过 `syscall.Exec` 原地热重启。
- 动态 `agy` Shell 钩子（`zsh` / `bash` / `fish` / `PowerShell`）与 PATH 软链接 / Windows `antigravity-hud.cmd` 垫片自动解析升级后的二进制，全程无需重新加载环境。

发布更新保持零 `net/http`/`crypto/tls` 依赖，自动按 `curl` → `wget` → `powershell.exe`/`pwsh`（`Invoke-WebRequest`）链式回退，校验 `checksums.txt` SHA-256 后原子切换插件包（`antigravity-hud-plugin.zip`，Windows 下同步保留 `bin/antigravity-hud.cmd` 与 `bin/antigravity-hud.exe`）与原生二进制，失败自动回滚；若仓库尚未发布 Release，则自动回退到 `--main` 流程。`doctor` 只读取本地缓存的检查结果（`update-check.json`），诊断时不访问网络。

## 纯净卸载

`antigravity-hud uninstall`（别名：`clean-uninstall`、`purge`、`remove`）默认执行**纯净卸载**——自动删除全部插件文件、Hook、PATH 软链/垫片、系统协议处理器以及插件导致落盘的所有数据与缓存；对于**插件日志文件，会交互式询问用户确认是否一并删除**。

```sh
antigravity-hud uninstall                   # 交互式纯净卸载（存在插件日志时弹出 [y/N] 确认）
antigravity-hud uninstall --keep-logs       # 纯净卸载并保留插件日志（plugin_data/antigravity-hud/logs/）
antigravity-hud uninstall --delete-logs     # 纯净卸载并直接删除插件日志（免交互确认）
antigravity-hud uninstall --soft            # 旧版软卸载：仅移除 statusLine 与 Shell Hook，保留插件与数据
```

| 参数 | 默认值（纯净卸载） | 说明 |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | 交互询问 `[y/N]` | 免确认直接删除插件日志（`plugin_data/antigravity-hud/logs/` 及插件数据根目录下的 `*.log`/`*.jsonl`） |
| `--keep-logs` | — | 免确认保留插件日志文件 |
| `-y`, `--yes` | `false` | 非交互直接确认（配合默认策略一并删除日志） |
| `--restore` | `true`（纯净卸载）/ `false`（`--soft`） | 若存在卸载前备份的 `statusLine`，自动还原到 `settings.json` |
| `--soft`, `--keep-data` | `false` | 仅解绑 `settings.json` 与 Shell Hook，保留 `plugins/antigravity-hud` 与 `plugin_data/antigravity-hud` |
| `--json` | `false` | 输出结构化 JSON 清理报告（`CleanUninstallReport`） |

- **在 `agy` 内通过 `/hud` 或 `/plugins` 卸载：**
  - 让 `/hud` 执行卸载时，Agent 会先询问用户是否删除日志，再对应调用 `--keep-logs` 或 `--delete-logs`。
  - 通过 `agy` 原生 `/plugins` 界面或 `agy plugin uninstall antigravity-hud` 卸载插件后，下一次 `settings.json` Hook/状态栏触发时也会自动完成纯净清理（保留日志直到显式删除）。
- **自动清理清单：**
  1. 调用 `agy plugin uninstall antigravity-hud` 注销插件，并彻底删除 `~/.gemini/config/plugins/antigravity-hud` 及升级残留的 `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*` 目录。
  2. 停止正在运行的 `dock-*.pid` 后台进程，清理或还原 `settings.json` 中的 `statusLine`（无损保留其他所有用户配置项与大整数精度）。
  3. 清理 `zsh`、`bash`、`fish` 与 Windows PowerShell 7 / 5.1（含 OneDrive `Documents`）中的所有托管 `agy` Hook；若 PowerShell 或 `fish` 配置文件原本仅由插件创建且移除后为空，则一并删除空文件及空目录。
  4. 移除 `~/.local/bin/antigravity-hud`、用户 `PATH` 目录软链接以及 Windows `.cmd` 垫片。
  5. 反注册（macOS `lsregister -u`）并删除系统 `agy-hud://` 协议处理器（`.app`、Windows `HKCU` 注册表项、Linux `.desktop` 文件）。
  6. 清空 `plugin_data/antigravity-hud/` 下的 `config.json`、`bin/`、`cache/`、`state/`、`staged/`、`stashes/`、`checkpoints/`、`integrations/` 与各类状态标记文件，兼容清理旧版 `~/.gemini/antigravity-cli/hud/config.json`、自定义 `$AGY_HUD_CONFIG`（文件名含 `antigravity-hud`）、各会话 `brain/*/scratch/hud-staged` 以及 `/tmp` / `%TEMP%` 临时文件。
  7. Windows 运行中 `.exe` 自删防锁：通过 NTFS 同盘重命名将当前 `antigravity-hud.exe` 移至 `%TEMP%`，使 `plugin_data\antigravity-hud` 可同步删净，退出后由分离的隐藏后台 `cmd.exe` 延迟 1 秒完成收尾删除（`.cmd` 垫片采用单行 `"..." %* & exit /b`，杜绝 `找不到批处理文件。` 报错）。
- **安全边界：** 绝不触碰或删除 Antigravity CLI 自身日志（`~/.gemini/antigravity-cli/log/`）及任何会话记录文件（`transcript*.jsonl`）。

## 使用说明

| 运行界面 | 启动方式 | 用途 |
| :--- | :--- | :--- |
| `wrap`（默认） | `agy`（通过 Shell 钩子）或 `antigravity-hud wrap` | 纯 Go PTY/ConPTY 封装器，支持鼠标悬停下划线、单击抽屉、滚轮原生回退与 DEC 2026 防闪烁帧合并。 |
| `media view` | `Alt+i`、`[🔍]` 或 `antigravity-hud media view` | 悬浮图片预览窗（Kitty / iTerm2 / 24 位 `▀`），支持 100%-400% 缩放、平移、胶片条、固定与发送前删除。 |
| `dashboard` | `Alt+h`、`[≡]` 或 `antigravity-hud dashboard` | 四标签全屏控制中心：`1: 当前代理`、`2: 上下文与配额`、`3: Git/媒体/暂存`、`4: 全局设置`。 |
| `dock` | `antigravity-hud dock` | `tmux`、WezTerm、Kitty 或 Zellij 内的可选双行底部常驻窗格。 |
| `render` | 由 `settings.json` `statusLine` 自动触发 | 无状态 stdin→stdout ANSI 渲染器，保证返回 `0`，不做 PTY 封装。 |

常用快捷键：

| 所在界面 | 快捷键 | 功能 |
| :--- | :--- | :--- |
| `wrap` 内 | `Alt+i` / `Alt+h` | 打开图片预览窗 / 切换四标签控制中心 |
| 图片预览窗 | `+` `-` `0` `f` | 缩放 100%-400% / 适应窗口 |
| 图片预览窗 | 方向键、`hjkl`、`wasd`、滚轮 | 放大后平移画布；100% 比例下切换上/下一张 |
| 图片预览窗 | `1`-`9`、`[` `]`、`Tab` | 在底部胶片条间快速切换图片 |
| 图片预览窗 | `m` / `p` / `x` / `Esc` | 切换高清/24 位画质 / 固定图片 / 移除待发送图片 / 关闭预览 |
| 控制中心 | `1`-`4`、`Tab` / `j` `k` | 切换标签页 / 移动光标 |
| 控制中心 | `p` / `t` / `g` / `u` / `q` | 循环切换预设 / 主题 / 二级菜单语言 / 回滚最新检查点 / 关闭 |

内置斜杠技能（直接在 `agy` 对话中使用）：
- `/hud`：切换预设、主题、二级菜单语言、组件开关、在线更新、纯净卸载与 `doctor` 诊断。
- `/img`：检查、优化图片体积（`media optimize`，自动将 Retina 剪贴板截图缩放至 `<= 1280px`）、仅清空剪贴板图片保留文本或预览待发附件。
- `/undo`：列出、对比并恢复每轮对话的 Git 影子检查点（`checkpoint list`、`checkpoint diff <n>`、`checkpoint restore <n> [file...]`）。
- `/stash`：将未发出的 Prompt 草稿连同已暂存图片一起寄存与弹出恢复（`stash push "<msg>"`、`stash list`、`stash pop <id>`）。

## 配置说明与明细

全部 **137 项配置字段**、**45+ 自由布局 `{变量}`**、**33 项自定义 Emoji（`icons.*`）**、**13 种进度条样式**、环境变量与完整 `config.json` 模板均详见双语手册 **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**。

配置采用 4 层深度合并（优先级由低到高）：
1. 内置默认值（`core.DefaultConfig()`）
2. 用户配置：`~/.gemini/config/plugin_data/antigravity-hud/config.json`（兼容旧路径：`~/.gemini/antigravity-cli/hud/config.json`）
3. 项目配置：`<workspace>/.agents/antigravity-hud.json` 与 `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` 与环境变量（`AGY_HUD_PRESET`、`AGY_HUD_THEME`、`AGY_HUD_LANG`、`NO_COLOR`、`AGY_HUD_WIDTH` 等）

### 配置模块概览

| 配置模块 | 字段数 | 核心可配置项 | 详细文档 |
| :--- | :---: | :--- | :--- |
| **顶层配置 (`Config`)** | 13 | `preset`（4 种预设）、`theme`（8 套纯前景色主题）、`language`（8 种二级菜单语言）、`lineLayout`、`lineWrap`、`elementOrder`、`lines`（`{变量}` 自由多行模板）、`separator`、`pathLevels`（`0..6`）、`iconMode`、`osc8Links`/`osc8Actions`、`preferredEditor` | [§2 顶层配置](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **自由布局变量 (`lines`)** | 45+ 变量 | 自由组合 `{model}`、`{project}`、`{git}`、`{context}`、`{quota}` 等 14 个组合模块，以及 `{model_name}`、`{effort}`、`{git_branch}`、`{context_bar}`、`{plan}`、`{quota_bar}`、`{quota_gem}`、`{cost}`、`{duration}` 等 31 个原子变量，空子句与空行自动折叠 | [§3 全元素变量](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **显示与进度条 (`display`)** | 45 | 全部组件开关（`showPlanTier`、`quotaBarEnabled`、`showToast`、`toastStyle` 悬浮气泡/独立末行、`showClipboard` 等）、**13 种进度条样式**（`barStyle`：`smooth` / `block` / `shaded` / `parallelogram` / `pill` / `pipe` / `segmented` / `diamond` / `dot` / `star` / `thin` / `braille` / `ascii`）、宽高定制（`barWidth` `0..40`、`barHeight` `1..3`）、**用量配额进度条模式**（`quotaDisplay`：`summary` / `bar` / `bar-only` / `bar-percent` / `percent`、`quotaBarWidth`、`quotaBarStyle`） | [§5 显示与进度条](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **自定义 Emoji (`icons`)** | 33 | 自定义或隐藏（`"none"`）全部图标与 Emoji，例如 `icons.context`（别名 `brain`）、`icons.quota`（别名 `battery`）、`icons.project`（别名 `folder`）、`icons.model`、`icons.git`、`icons.speed`、`icons.swarm`、`icons.checkpoint` 等 | [§9 自定义图标](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`、`showDirty`、`showAheadBehind`、`showFileStats`、`showStash`、`showWorktree`、`showCheckpoints`、`useIcon`、`timeoutMs`、`cacheTtlSeconds` | [§4 Git 配置](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **阈值与检查点** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`、`quotaLowWarning`/`quotaLowCritical`、`mediaLargeBytes`、`costMinUsd`；`autoCheckpoint`、`maxCheckpoints`、`maxUntrackedFileBytes` | [§6 & §7 阈值与检查点](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **色彩令牌 (`colors`)** | 24 | 基于当前主题覆写任意语义颜色令牌（支持 `#RRGGBB`、256 色序号与 ANSI-16 名称） | [§8 自定义色彩](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

常用 CLI 配置示例：

```sh
antigravity-hud config list
antigravity-hud config set language zh-CN                       # 切换二级菜单中文
antigravity-hud config set theme tokyo-night                    # 切换主题
antigravity-hud config set display.barStyle parallelogram       # 切换进度条样式（共 13 种）
antigravity-hud config set display.barWidth 12                  # 自定义进度条宽度（0..40）
antigravity-hud config set display.barHeight 2                  # 多行加厚进度条（1..3 行）
antigravity-hud config set display.quotaDisplay bar             # 用量配额替换为进度条
antigravity-hud config set icons.context "🧬"                   # 自定义 🧠 Emoji（设为 none 隐藏）
antigravity-hud config set icons.quota "⚡"                     # 自定义 🔋 Emoji
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## 命令行参考

```text
antigravity-hud [render]                              从 stdin JSON 渲染状态栏 HUD（<3ms）
antigravity-hud wrap [agy 参数...]                    在纯 Go PTY 封装器内启动 agy（别名：start、agy）
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                打开四标签控制中心
antigravity-hud dock [spawn|toggle|--once]            启动可选双行终端底部停靠窗格
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              管理 Prompt 草稿与暂存图片
antigravity-hud config [list|show|get|set|reset|path] 查看或修改配置
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                执行交互式动作 URI
antigravity-hud install [--stack] [--shell-hook=false]  自定义参数安装或手动修复（首次会话已自动完成）
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   纯净卸载（自动清理所有文件与钩子，日志交互确认）
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                纯净卸载别名（purge）
antigravity-hud setup-links                           生成 tmux、WezTerm 与系统 agy-hud:// 处理器
antigravity-hud doctor                                运行 CLI、配置、二进制与缓存更新诊断
antigravity-hud hook <event>                          hooks.json 生命周期钩子处理器
antigravity-hud mcp                                   mcp_config.json 零工具 stdio 启动自举 MCP 服务
antigravity-hud bench [--runs 50]                     测量渲染延迟
antigravity-hud version                               输出版本号
```

## 架构概览

冷启动 `render` p99 延迟约 `1.8-2.7 ms`（未变化的对话尾部 `< 0.05 ms`），**零外部 Go 依赖**、`CGO_ENABLED=0`、**零 `net/http` / `crypto/tls` 体积膨胀**，在 Windows 采用纯 Go ConPTY 与 Win32 Console API、Unix 采用 `/dev/ptmx`，内置编译缓存自定义布局 AST（`sync.Map`），运行期 0 网络请求。全部 20 个 Go 包结构、PTY/ConPTY 与 DEC 2026 渲染细节、全平台零接触自举、多 Shell 钩子、无阻塞后台水合、免重启热生效以及 `curl`/`wget`/`PowerShell`/`file://` 更新回滚机制详见 [ARCHITECTURE.md](ARCHITECTURE.md)。

## 开源协议

[MIT](LICENSE) (c) 2026 redpeak5421.
