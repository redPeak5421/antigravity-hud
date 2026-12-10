# Antigravity HUD Configuration Reference / 配置参考手册

> **Complete Bilingual Reference (`English` & `简体中文`) for 100% of `antigravity-hud` configuration keys (137 fields), free-layout `{variable}` templates, custom emojis/icons (`icons`), 13 progress bar styles with width/height customization, usage bar modes, 4-layer merge precedence, presets, 8-language secondary menus, themes, thresholds, colors, and CLI commands.**  
> **完整双语配置手册：涵盖 `antigravity-hud` 全部 137 个配置字段、自由组合 `{变量}` 模板布局（`lines`）、自定义 Emoji/图标（`icons`）、13 种进度条样式与宽高定制、配额进度条模式、四层配置合并优先级、预设、8 语言二级菜单、纯前景色主题、告警阈值、色彩令牌与 CLI 配置命令。**

---

## Table of Contents / 目录

1. [Configuration Files & 4-Layer Merge Precedence / 配置文件与四层合并优先级](#1-configuration-files--4-layer-merge-precedence--配置文件与四层合并优先级)
2. [Top-Level Settings (`Config`, 13 Fields) / 顶层配置项](#2-top-level-settings-config-13-fields--顶层配置项)
   - [Density Presets (`preset`) / 密度预设](#density-presets-preset--密度预设)
   - [Secondary-Menu Localization (`language`) / 二级菜单多语言](#secondary-menu-localization-language--二级菜单多语言)
   - [Built-In Themes (`theme`) / 内置纯前景色主题](#built-in-themes-theme--内置纯前景色主题)
   - [Element Identifiers (`elementOrder`) / 元素顺序标识](#element-identifiers-elementorder--元素顺序标识)
3. [Free Layout Composition & `{variable}` Reference (`lines`) / 全元素变量与自由组合布局](#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局)
4. [Git Settings (`git` / `gitStatus`, 10 Fields) / Git 遥测配置](#4-git-settings-git--gitstatus-10-fields--git-遥测配置)
5. [Display Settings (`display`, 45 Fields) / 显示、进度条与配额配置](#5-display-settings-display-45-fields--显示进度条与配额配置)
   - [All 13 Progress Bar Styles (`barStyle` / `quotaBarStyle`) / 全部 13 种进度条样式](#all-13-progress-bar-styles-barstyle--quotabarstyle--全部-13-种进度条样式)
   - [Quota / Usage Bar Display Modes (`quotaDisplay`) / 用量配额进度条展示模式](#quota--usage-bar-display-modes-quotadisplay--用量配额进度条展示模式)
6. [Thresholds (`thresholds`, 9 Fields) / 语义告警阈值](#6-thresholds-thresholds-9-fields--语义告警阈值)
7. [Checkpoints (`checkpoints`, 3 Fields) / Git 影子检查点配置](#7-checkpoints-checkpoints-3-fields--git-影子检查点配置)
8. [Colors (`colors`, 24 Fields) / 自定义色彩令牌](#8-colors-colors-24-fields--自定义色彩令牌)
9. [Custom Emojis & Icons (`icons`, 33 Fields) / 自定义 Emoji 与图标](#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标)
10. [CLI Configuration Commands & Complete JSON Template / CLI 配置命令与完整 JSON 模板](#10-cli-configuration-commands--complete-json-template--cli-配置命令与完整-json-模板)

---

## 1. Configuration Files & 4-Layer Merge Precedence / 配置文件与四层合并优先级

Configuration is resolved from **lowest to highest precedence** across 4 layers (inspect active paths on your machine anytime with `antigravity-hud config path --all`):  
配置按**从低到高**的优先级通过四层合并生效（可随时运行 `antigravity-hud config path --all` 查看当前生效路径）：

| Precedence / 优先级 | Layer / 层级 | Path / Source / 路径与来源 | Notes / 说明 |
| :---: | :--- | :--- | :--- |
| **1 (Lowest)** | **Built-in Defaults**<br>内置默认值 | `core.DefaultConfig()` | Hardcoded zero-config `standard` preset defaults.<br>开箱即用的内置 `standard` 默认值。 |
| **2** | **User Config**<br>用户级全局配置 | 1. `~/.gemini/config/plugin_data/antigravity-hud/config.json` *(Windows: `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\config.json`; primary save target, or `$AGY_HUD_DATA_DIR/config.json` / `$PLUGIN_DATA/config.json`)*<br>2. `~/.gemini/antigravity-cli/hud/config.json` *(or `$ANTIGRAVITY_APP_DATA_DIR/hud/config.json`)* | Written atomically (`0600`) by `antigravity-hud config set`, Dashboard Tab 4 (`4: Global Settings`), and `/hud`.<br>由 `antigravity-hud config set`、控制面板 Tab 4（`4: 全局设置`）与 `/hud` 自动原子写入。 |
| **3** | **Project Override**<br>项目与工作区覆盖 | 1. `<workspace>/.agents/antigravity-hud.json` *(team/repo config)*<br>2. `<workspace>/.antigravity-hud.json` *(workspace root override)* | Scoped to the active project directory; overrides user defaults cleanly.<br>仅作用于当前工作区项目，便于团队共享或单仓库定制。 |
| **4 (Highest)** | **Explicit File & Environment Overrides**<br>显式路径与环境变量覆盖 | `$AGY_HUD_CONFIG` *(explicit JSON path, also overrides save target)* + Env vars below:<br>`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANGUAGE`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH` | Highest-precedence session overrides without modifying saved JSON files.<br>临时会话级最高优先级覆盖，不污染已保存的配置文件。 |

> **Tip / 提示:** If you keep a personal config at another path (for example `~/.gemini/antigravity-hud/config.json`), set `export AGY_HUD_CONFIG="$HOME/.gemini/antigravity-hud/config.json"` (PowerShell: `$env:AGY_HUD_CONFIG = "$HOME\.gemini\antigravity-hud\config.json"`) so both reads and `antigravity-hud config set` writes target that file.  
> 若希望将全局配置放在自定义路径（例如 `~/.gemini/antigravity-hud/config.json`），设置 `export AGY_HUD_CONFIG="$HOME/.gemini/antigravity-hud/config.json"`（PowerShell：`$env:AGY_HUD_CONFIG = "$HOME\.gemini\antigravity-hud\config.json"`）即可统一读写位置。

### Partial JSON Deep-Merge & Fault-Tolerant Validation / 局部 JSON 深度合并与容错校验

- **Partial JSON Preserves Unspecified Fields / 局部 JSON 保留未指定字段:** Every config file is decoded through pointer-backed partial structs. Omitted booleans and nested keys remain untouched from lower layers—you never need to copy the entire schema just to change one toggle.
- **Preset-First Within Each Layer / 单文件内先套用预设再应用显式开关:** If a JSON file specifies `"preset"` alongside explicit `display.*` or `git.*` toggles, `preset` is applied first and your explicit toggles override the preset cleanly.
- **Section-Isolated Fault Tolerance / 分节容错绝不崩溃:** Each top-level section is decoded independently and passed through `config.Validate()`. A syntax error, wrong type, unknown enum, or out-of-range number in one section falls back safely to defaults/clamped bounds without discarding valid sibling sections or causing `render` to exit non-zero.

### Environment Variables / 环境变量参考

| Env Var / 环境变量 | Overrides / 覆盖目标 | Valid Values & Behavior / 合法值与行为 |
| :--- | :--- | :--- |
| `AGY_HUD_PRESET` | `preset` | `zen`, `compact`, `standard`, `full` (legacy: `minimal` → `zen`, `essential` → `standard`). Applies preset toggles on top of loaded files.<br>覆盖当前密度预设。 |
| `AGY_HUD_THEME` | `theme` | Any built-in theme name (`antigravity`, `grok-neon`, `catppuccin`, `tokyo-night`, `nord`, `gruvbox`, `zen-mono`, `light`, or `default`).<br>覆盖当前内置主题。 |
| `AGY_HUD_LANG` | `language` | Any supported language code or alias (e.g. `zh-CN`, `zh`, `ja`, `en`). Takes precedence over `AGY_HUD_LANGUAGE` when both are set.<br>覆盖二级菜单语言（优先级高于 `AGY_HUD_LANGUAGE`）。 |
| `AGY_HUD_LANGUAGE` | `language` | Same accepted codes/aliases as `AGY_HUD_LANG`.<br>覆盖二级菜单语言。 |
| `NO_COLOR` | Colors & OSC 8 | Any non-empty value disables all ANSI SGR colors (`TierNone`), forces `osc8Links=false` & `osc8Actions=false`, and disables DEC 2026 sync wrapping.<br>任意非空值即关闭全部颜色、OSC 8 链接与同步帧包裹。 |
| `AGY_HUD_WIDTH` | Terminal width | Positive integer column count (e.g. `120`). Overrides stdin/TTY width detection and sets right-edge safety margin to `0` unless `AGY_HUD_MARGIN` is explicitly set.<br>强制指定 HUD 渲染列宽（默认取消 2 列安全边距）。 |
| `AGY_HUD_MARGIN` | Right safety margin | Non-negative integer (default `2`) subtracted from detected width to prevent right-edge terminal soft-wrap.<br>右侧防折行安全边距列数（默认 `2`）。 |
| `AGY_HUD_CONFIG` | Config file path | Explicit JSON file path (Layer 4 highest file precedence, and save target for `antigravity-hud config set`).<br>显式指定配置文件路径（最高文件优先级及保存目标）。 |
| `AGY_HUD_DATA_DIR` / `PLUGIN_DATA` | Data directory | Overrides persistent plugin data root (default `~/.gemini/config/plugin_data/antigravity-hud`; used as read-only fallback cache `bin/` when `<PluginDir>/bin` is unwritable).<br>覆盖插件数据目录根路径（在 `<PluginDir>/bin` 只读时用作原生二进制回退缓存 `bin/`）。 |
| `AGY_HUD_COLOR_TIER` | Color tier | Force color downsampling tier: `none` (`0`/`off`), `ansi16` (`16`), `ansi256` (`256`), `truecolor` (`24bit`).<br>强制指定色彩降级层级。 |
| `AGY_HUD_OSC8` | OSC 8 probe | Force OSC 8 terminal capability probe: `1`/`true`/`on`/`yes` or `0`/`false`/`off`/`no`.<br>强制覆盖终端 OSC 8 能力探测结果。 |
| `AGY_HUD_REPO` | Updater repository | Default GitHub `owner/repo` used by `antigravity-hud update` (default `redpeak5421/antigravity-hud`; overridden by `--repo`).<br>`antigravity-hud update` 使用的默认 GitHub 仓库（默认 `redpeak5421/antigravity-hud`，可由 `--repo` 覆盖）。 |
| `AGY_HUD_GITHUB_API_URL` | Updater API base | Overrides the GitHub API base URL used by `antigravity-hud update` (default `https://api.github.com`; accepts `file:///...` JSON file or directory for offline/sandbox testing).<br>覆盖 `antigravity-hud update` 的 GitHub API 基地址（支持 `file:///...` 离线或沙箱测试）。 |
| `AGY_HUD_RELEASE_BASE_URL` | Release download base | Overrides the base URL used by `bin/antigravity-hud`, `bin/antigravity-hud.cmd`, and `antigravity-hud update` to fetch release archives and `checksums.txt` (supports `file:///...`).<br>覆盖 `bin/antigravity-hud`、`bin/antigravity-hud.cmd` 与 `antigravity-hud update` 拉取发布包和 `checksums.txt` 的基地址（支持 `file:///...`）。 |
| `AGY_HUD_MAIN_TARBALL_URL` | Updater `main` tarball | Overrides the `main` branch source tarball URL for `antigravity-hud update --main` (supports `file:///...`).<br>覆盖 `antigravity-hud update --main` 的源码压缩包地址（支持 `file:///...`）。 |
| `GITHUB_TOKEN` / `GH_TOKEN` | GitHub API auth | Optional Bearer token sent by `antigravity-hud update` (via zero-`net/http` `curl`/`wget`/`PowerShell` fetcher) to raise GitHub API rate limits (automatically stripped on cross-origin redirects).<br>可选 GitHub Bearer 令牌，用于提高 `antigravity-hud update` 速率限制（跨站重定向时自动剥离）。 |
| `AGY_HUD_FORCE_REBUILD` | Bootstrap rebuild | Set to `1` to force `bin/antigravity-hud` to re-hydrate (installed mode) or recompile `bin/.antigravity-hud-<os>-<arch>` (git-checkout mode).<br>设为 `1` 时强制重新水合或重新编译本机原生二进制。 |
| `AGY_HUD_DEV_MODE` | Bootstrap mode | Set to `1` to force developer git-checkout build mode (`bin/.antigravity-hud-<os>-<arch>`, never self-replacing `bin/antigravity-hud`).<br>设为 `1` 时强制启用开发者源码构建模式（不替换 `bin/antigravity-hud`）。 |
| `AGY_HUD_AUTO_INSTALL` | Zero-touch auto-install | Set to `1` to enable `installer.EnsureInstalled()` auto-wiring outside `<PluginInstallDir>` (set `0` to disable).<br>设为 `1` 时允许在插件安装目录之外触发 `installer.EnsureInstalled()` 自动安装（设为 `0` 关闭）。 |
| `AGY_HUD_SKIP_SHELL_RC` | Multi-shell PTY hook | Set to `1` to skip automatic `agy` PTY wrapper hook installation across `zsh`, `bash`, `fish`, and Windows `PowerShell` profiles.<br>设为 `1` 时跳过向 `zsh`、`bash`、`fish` 与 Windows `PowerShell` 配置文件自动写入 `agy` PTY 封装钩子。 |
| `AGY_HUD_NO_WRAP` | Single-run PTY bypass | Set to `1` to bypass the `agy` PTY/ConPTY wrapper hook for a single invocation and run `agy` directly.<br>设为 `1` 时单次跳过 `agy` PTY/ConPTY 封装钩子并直接运行原生 `agy`。 |
| `AGY_HUD_BIN_LINK_DIR` | CLI `$PATH` link / shim dir | Overrides the target directory for the managed `antigravity-hud` symlink on Unix or the no-admin `antigravity-hud.cmd` PATH shim on Windows (default `~/.local/bin` or first user-writable `PATH` dir under home).<br>覆盖托管 CLI 入口目录：Unix 为 `antigravity-hud` 软链接，Windows 无管理员权限时自动写入 `antigravity-hud.cmd` PATH 垫片。 |
| `AGY_HUD_BG_HYDRATE` | Background hydration | Internal marker (`1`) for non-blocking background binary hydration during upgrades.<br>内部标记（`1`）：升级已有二进制时的非阻塞后台水合标记。 |
| `AGY_HUD_MODAL_CHILD` | Hot-delegated modal child | Internal marker (`1`) for hot-delegated `Alt+h` Dashboard / `Alt+i` Image Viewer child modals inside `wrap`.<br>内部标记（`1`）：`wrap` 热委派新版弹窗子进程时使用。 |

### Multi-Shell Auto-Hooks & Windows No-Admin PATH Shim / 多 Shell 自动钩子与 Windows 免管理员 PATH 垫片

During zero-touch auto-bootstrap (or `antigravity-hud install`), `antigravity-hud` idempotently wires the dynamic path-free `agy` PTY/ConPTY wrapper across all detected shells (`antigravity-hud uninstall` performs a clean uninstall removing every managed hook, plugin file, cache, config, and shim, while prompting whether to delete plugin logs; pass `--delete-logs`, `--keep-logs`, or `--soft` as needed):
- **`zsh`:** `~/.zshrc` (and `$ZDOTDIR/.zshrc`)
- **`bash`:** `~/.bashrc` (and `~/.bash_profile` if already present, pure bash syntax)
- **`fish`:** `~/.config/fish/conf.d/antigravity-hud.fish` (managed when `~/.config/fish` exists or `$SHELL` ends with `/fish`)
- **Windows `PowerShell`:** `Documents\PowerShell\Microsoft.PowerShell_profile.ps1` (PowerShell 7+) and `Documents\WindowsPowerShell\Microsoft.PowerShell_profile.ps1` (Windows PowerShell 5.1)
- **CLI `PATH` Access:** Atomic symlink (`antigravity-hud`) on macOS/Linux/WSL2; automatic no-admin `antigravity-hud.cmd` shim on Windows when `os.Symlink` is unavailable.

在零接触自举（或运行 `antigravity-hud install`）期间，会自动幂等配置全部已检测 Shell 的动态无路径 `agy` PTY/ConPTY 钩子（`zsh`、`bash`、`fish` 与 Windows PowerShell 7 / 5.1），并在 Unix 下创建 `PATH` 软链接、在 Windows 无管理员权限/开发者模式时自动降级写入轻量 `antigravity-hud.cmd` PATH 垫片；运行 `antigravity-hud uninstall`（或 `clean-uninstall` / `purge`）默认执行纯净卸载，一键删除全部插件文件、钩子、配置、缓存与垫片，并对插件日志（`plugin_data/antigravity-hud/logs/`）询问确认是否一并删除（支持 `--delete-logs`、`--keep-logs`、`-y` 与 `--soft`）。

---

## 2. Top-Level Settings (`Config`, 13 Fields) / 顶层配置项

All 13 scalar/slice top-level keys (plus the 6 nested object sections documented in Sections 4–9):  
全部 13 个顶层基础配置项（另有 6 个嵌套对象节详见第 4–9 节）：

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `preset` | `string` | `"standard"` | `"zen"` \| `"compact"` \| `"standard"` \| `"full"` *(legacy aliases: `"minimal"` → `"zen"`, `"essential"` → `"standard"`)*<br>High-level HUD density & widget bundle. 1-clicking `[◈ Std ▾]` cycles `compact` → `standard` → `full` (never accidentally entering `zen`).<br>HUD 整体密度预设。单击状态栏 `[◈ Std ▾]` 仅在 `compact` → `standard` → `full` 间循环，不会误入 `zen`。 |
| `language` | `string` | `"en"` | `"en"` \| `"zh-CN"` \| `"zh-TW"` \| `"ja"` \| `"ko"` \| `"ru"` \| `"fr"` \| `"de"` *(CLI alias: `lang`)*<br>**Applies ONLY to secondary menus** (drawers, 4-Tab Dashboard, and HD Image Preview Sub-Window). Primary inline HUD bar stays compact English/symbol.<br>**仅作用于二级菜单**（抽屉面板、4 标签控制中心与高清图片预览子窗）；主状态栏保持紧凑英文与符号布局。 |
| `theme` | `string` | `"antigravity"` | `"antigravity"` \| `"grok-neon"` \| `"catppuccin"` \| `"tokyo-night"` \| `"nord"` \| `"gruvbox"` \| `"zen-mono"` \| `"light"` *(alias: `"default"` → `"antigravity"`)*<br>Built-in pure-foreground color palette with automatic TrueColor → 256 → ANSI-16 → `NO_COLOR` downsampling.<br>内置纯前景色主题方案，自动适配真彩 / 256 色 / ANSI-16 / 无色终端。 |
| `lineLayout` | `string` | `"expanded"` | `"expanded"` \| `"compact"`<br>`expanded` uses structured multi-row layout (`standard`: 2 rows + optional media row; `full`: 3 rows). `compact` condenses telemetry into 1 row (+ optional media row). Ignored when custom `lines` templates are configured.<br>`expanded` 使用结构化多行布局；`compact` 压缩为单行（配置自定义 `lines` 模板时由 `lines` 接管换行）。 |
| `lineWrap` | `string` | `"hybrid"` | `"fold"` \| `"shed"` \| `"hybrid"`<br>Narrow-terminal overflow strategy: `fold` wraps overflowing segments to new rows; `shed` drops lower-priority segments to stay compact; `hybrid` sheds decorative items first then folds if still needed.<br>窄终端溢出策略：`fold` 自动折行、`shed` 按优先级丢弃次要项、`hybrid` 先裁剪次要项再折行。 |
| `elementOrder` | `string[]` | 14 elements | Ordered list of canonical widget groups (`model`, `project`, `git`, `context`, `quota`, `speed`, `environment`, `tools`, `agents`, `todos`, `media`, `stash`, `ports`, `controls`; legacy `"usage"` → `"quota"`) **or any atomic variable name from §3** (e.g. `plan`, `quota_bar`, `context_bar`, `cost`, `duration`). CLI `config set` accepts comma-separated names.<br>HUD 组件渲染顺序数组（支持全部 14 个组合模块以及第 3 节任意原子变量名，CLI 设置时用英文逗号分隔）。 |
| `lines` | `string[]` | `[]` *(disabled)* | **Free-form multi-line template array using `{variable}` tokens (see §3).** When non-empty, completely replaces the default `lineLayout`/`elementOrder` row arrangement while keeping full click interactivity, hover underlines, multi-row bars, and narrow-width wrapping. Empty `{var}` clauses & empty rows auto-collapse with zero dangling separators. Clear via `antigravity-hud config set lines ""`.<br>**基于 `{变量}` 令牌的自由多行布局模板数组（详见第 3 节）。**非空时完全接管行排布，完整保留单击交互、悬停下划线、多行进度条与自动防溢出；空变量子句与空行自动折叠不留多余分隔符。设为空值可恢复默认预设布局。 |
| `separator` | `string` | `" │ "` | Any non-empty string placed between inline segments (`│` automatically converts to `|` in `ascii` icon mode).<br>组件之间的分隔符字符串（非空；`ascii` 模式下 `│` 自动转为 `|`）。 |
| `pathLevels` | `int` or `"full"` | `2` | `0..6` or `"full"` / `"all"` (mapped to `0`). `0` = full path with `~` contraction; `1` = basename (or `repo/sub`); `2..6` = keep trailing N full segments with fish-style single-grapheme parent abbreviation (`~/D/Project/antigravity-hud`).<br>路径显示层级：`0`/`"full"` 完整路径，`1` 仅目录名，`2..6` 保留末尾 N 级并对上层目录执行 fish 风格缩写。 |
| `iconMode` | `string` | `"unicode"` | `"unicode"` \| `"nerdfont"` \| `"ascii"`<br>Base glyph compatibility set: universal Unicode symbols (default), Nerd Font PUA glyphs, or pure 7-bit ASCII. Any individual icon can be overridden further in `icons` (§9).<br>基础图标字符集：通用 Unicode（默认）、Nerd Font 或纯 ASCII；任意单个图标均可在 `icons`（第 9 节）单独覆盖。 |
| `osc8Links` | `bool` | `false` | Enables OSC 8 hyperlinks (`file://`, `https://`, `cursor://`, `vscode://`, `zed://`) for `Cmd+Click` / `Ctrl+Click` IDE deep-links. Disabled by default to prevent accidental terminal link popups; auto-disabled under `NO_COLOR`, `wrap`, and `dock`.<br>是否开启 OSC 8 外部超链接（默认关闭以避免误触终端弹窗；在 `NO_COLOR`、`wrap` 和 `dock` 中自动关闭）。 |
| `osc8Actions` | `bool` | `false` | Enables `agy-hud://` OSC 8 action hyperlinks on inline pills. Disabled by default because pure-Go PTY `wrap` and `dock` handle bare single-click mouse events directly with zero OS popups.<br>是否开启 `agy-hud://` OSC 8 动作链接（默认关闭，纯 Go PTY `wrap` 与 `dock` 直接处理鼠标原生单击）。 |
| `preferredEditor` | `string` | `"auto"` | `"auto"` \| `"cursor"` \| `"vscode"` \| `"zed"` \| `"idea"` \| `"file"` *(alias: `"code"` → `"vscode"`)*<br>Target URI scheme used when opening code files via `osc8Links` or IDE actions.<br>打开代码文件时的默认编辑器协议方案。 |
| `git` *(alias `gitStatus`)* | `object` | *see §4* | 10 passive git repository telemetry settings.<br>10 项 Git 仓库遥测配置（兼容旧版 `gitStatus` 别名）。 |
| `display` | `object` | *see §5* | 45 per-widget visibility, progress bar style/size, floating toast bubble, and quota bar formatting settings.<br>45 项组件显示、进度条样式/宽高、悬浮气泡提示与配额格式开关。 |
| `thresholds` | `object` | *see §6* | 9 percentage, byte, and USD semantic alert thresholds.<br>9 项上下文、配额、媒体体积与费用告警阈值。 |
| `checkpoints` | `object` | *see §7* | 3 Git Shadow Checkpoint (`/undo`) retention and backup limits.<br>3 项 Git 影子检查点（`/undo`）配置。 |
| `colors` | `object` | `{}` *(see §8)* | 24 per-token color overrides layered on top of `theme`.<br>24 项可覆盖当前主题的自定义色彩令牌。 |
| `icons` | `object` | `{}` *(see §9)* | 33 per-widget emoji/icon overrides (set any key to `"none"` to hide that icon).<br>33 项自定义 Emoji/图标覆盖（设为 `"none"` 可隐藏对应图标）。 |

### Density Presets (`preset`) / 密度预设

| Preset / 预设 | Aliases / 别名 | Layout / 行数 | Key Highlights / 特性摘要 | Click Cycle / 单击循环 |
| :--- | :--- | :--- | :--- | :---: |
| `compact` | — | 1 row (`compact`) | Model (`compact`), project (`pathLevels=1`), git diff + ahead/behind, 6-cell context %, quota, cost. | `compact` → `standard` |
| `standard` *(default)* | `essential` | 2 rows (`expanded`) + optional media row | Balanced daily driver: smooth 8-cell bar (`both` % + tokens), compaction forecast, **plan tier badge (`[Ultra]`/`[Pro]`) + 5-cell green quota progress bar (`██▎░░`)** + multi-window quota (`5h` + `week`) + timers + pace, speed/sparkline, tools, current-conversation agents/swarm, todos, pre-send media `[#1 name W×H 🔍 ×]`, checkpoints, stash, ports, `[◈ Std ▾]` & `[≡]`. | `standard` → `full` |
| `full` | — | 3 rows (`expanded`) | Everything enabled: full model + provider, session name, `pathLevels=3`, 10-cell bar, token breakdown (`In/Cache/Out`), quota progress bar + plan badge (`[Ultra]`/`[Pro]`), duration, config counts, sandbox, git stash count, `[🎨]` theme pill. | `full` → `compact` |
| `zen` | `minimal` | 1 row (`compact`) | Ultra-minimal focus mode: short model, dirty git branch, 6-cell context %, `[◈ Zen ▾]`. Explicitly selected via DrawerTheme, Dashboard Tab 4, or CLI. | Clicking `[◈ Zen ▾]` restores `standard` |

### Secondary-Menu Localization (`language`) / 二级菜单多语言

> [!IMPORTANT]
> **Scope Boundary / 生效范围说明:**  
> **`language` applies ONLY to secondary menus** — the 8 expandable inline inspector drawers, the fullscreen 4-Tab **Dashboard (`1: Current Agents` … `4: Global Settings`)**, and the **Dedicated HD TUI Image Preview Sub-Window**.  
> **The primary inline TUI HUD bar always remains in its compact English & symbol layout** so width budgets and cross-terminal alignment stay deterministic.
>
> **`language` 仅作用于二级菜单**——包括 8 个内联检查抽屉、全屏 4 标签 **控制中心** 与 **独立高清 TUI 图片预览子窗**。**主 HUD 状态栏始终保持紧凑英文与符号布局**。

| Code / 代码 | Native Name / 语言名称 | Short Label / 短标签 | Accepted Aliases / 支持的别名 |
| :--- | :--- | :--- | :--- |
| `en` *(default)* | English | `EN` | `en`, `en-us`, `en-gb`, `english` *(CLI also accepts `default`)* |
| `zh-CN` | 简体中文 | `简中` | `zh`, `zh-cn`, `zh-hans`, `zh-hans-cn`, `cn`, `zh-sg`, `zh-hans-sg`, `chs` |
| `zh-TW` | 繁體中文 | `繁中` | `zh-tw`, `zh-hant`, `zh-hant-tw`, `tw`, `hk`, `zh-hk`, `zh-hant-hk`, `zh-mo`, `cht` |
| `ja` | 日本語 | `日本語` | `ja`, `jp`, `ja-jp`, `japanese` |
| `ko` | 한국어 | `한국어` | `ko`, `kr`, `ko-kr`, `korean` |
| `ru` | Русский | `Рус` | `ru`, `ru-ru`, `russian` |
| `fr` | Français | `FR` | `fr`, `fr-fr`, `fr-ca`, `french` |
| `de` | Deutsch | `DE` | `de`, `de-de`, `de-at`, `de-ch`, `german` |

### Built-In Themes (`theme`) / 内置纯前景色主题

All 8 built-in themes in `core.BuiltInThemes` use **pure foreground styling with zero UI background fills** (`pillBg: ""`, `hoverBg: ""`) so your terminal's native background and transparency stay spotless. Hovering any clickable pill applies **bold + underline (`\x1b[1;4m`)** in `hoverFg`. Color tiers (`TrueColor` → `256` → `ANSI-16` → `NO_COLOR`) are auto-detected across **Windows Terminal (`WT_SESSION`), Ghostty, iTerm2, Kitty, WezTerm, Alacritty, Warp, Rio, Foot, Konsole, Hyper, macOS Terminal.app, VS Code, Cursor, Zed, JetBrains (`JediTerm`), VTE/GNOME Terminal, Contour, Tabby, and ConEmu/Cmder** on Windows, macOS, Linux, and WSL2.

| Theme / 主题名 | Aesthetic / 视觉风格 | Best For / 适用场景 |
| :--- | :--- | :--- |
| `antigravity` *(default, alias `default`)* | Deep space sky-cyan, violet & emerald foregrounds | Default dark terminals (Ghostty, iTerm2, WezTerm, Kitty, Windows Terminal) |
| `grok-neon` | High-contrast cyber mint, electric cyan & hot magenta | High-visibility multi-row telemetry |
| `catppuccin` | Catppuccin Mocha pastel sky, mauve, peach & green | Long coding sessions & Catppuccin terminal themes |
| `tokyo-night` | Storm blue, lavender, cyan & rose | Tokyo Night editors & terminals |
| `nord` | Arctic frost blues, aurora green & muted slate | Calm, cool-toned minimalist setups |
| `gruvbox` | Warm retro aqua, amber, olive & terracotta | Gruvbox dark vim / terminal workflows |
| `zen-mono` | Crisp grayscale hierarchy with amber/red alerts only | Maximum focus & monochrome setups |
| `light` | High-contrast daylight blues, teals, violets & crimsons | Light-background terminal themes |

### Element Identifiers (`elementOrder`) / 元素顺序标识

Default order (`core.DefaultElementOrder()`):

```json
["model", "project", "git", "context", "quota", "speed", "environment", "tools", "agents", "todos", "media", "stash", "ports", "controls"]
```

- Legacy alias `"usage"` is automatically normalized to `"quota"`.
- Both composite groups above **and any atomic variable name from §3** (e.g. `"plan"`, `"quota_bar"`, `"context_bar"`, `"cost"`, `"duration"`) are accepted in `elementOrder`.
- Duplicate or unknown identifiers are stripped automatically; if empty after filtering, defaults are restored.
- `controls` (`[◈ Std ▾]`, `[🎨]`, `[≡]`) is appended if enabled even when omitted from a custom `elementOrder` (use `lines` in §3 for 100% explicit control over every row and element).

---

## 3. Free Layout Composition & `{variable}` Reference (`lines`) / 全元素变量与自由组合布局

Set top-level `"lines"` to an array of template strings to freely compose **which HUD elements appear, in what order, and on which line**! Templates are compiled once into a cached AST (`sync.Map`) for near zero-allocation rendering.  
设置顶层 `"lines"` 字符串数组，即可像搭积木一样**自由决定展示哪些元素、先后顺序、以及分布在哪些行**（模板经 `sync.Map` 一次编译缓存 AST，渲染期近零内存分配）！

### Template Rules / 模板语法规则

1. **Clause Separator (`|` or `│`) / 子句分隔符:** Split each line into clauses with `|` or `│`. Clauses are joined automatically with your configured `separator` (default `" │ "`).
2. **Inline Grouping / 同子句内自由拼接:** Put multiple `{var}` tokens (and optional static text/emojis) in the same clause to display them side by side with a single space, e.g. `{context_bar} {context_pct} ({context_tokens})`.
3. **Smart Auto-Collapse / 空变量自动折叠:** If every `{variable}` inside a clause produces no data (for example `{stash}`, `{ports}`, or `{media}` when empty), the **entire clause is dropped cleanly** without leaving empty separators (`│  │`). If every clause on a line is empty, the entire row is skipped.
4. **Full Click & Hover Support / 完整保留交互与样式:** Every `{variable}` keeps its exact theme colors, custom `icons.*` overrides, custom `barStyle`/`barWidth`/`barHeight`, hover underline, and left/right click actions (including clicking `{project}` to open Finder/Explorer/xdg-open!).
5. **Case- & Hyphen-Insensitive Names / 大小写与连字符不敏感:** `{quota_bar}`, `{quota-bar}`, and `{QUOTA_BAR}` all resolve identically.

### Composite Group Variables (14 Groups) / 组合模块变量（14 个）

| Variable / 变量 | Aliases / 别名 | Renders / 展示内容 | Click / Right-Click Action / 左键与右键交互 |
| :--- | :--- | :--- | :--- |
| `{model}` | — | Model icon + name + provider + effort + cycle mode + vim mode | Left: Theme drawer · Right: Copy model ID |
| `{project}` | `{dir}`, `{cwd}` | Folder icon + formatted directory path + optional session title | **Left: Open folder in Finder (macOS) / Explorer (Windows & WSL2) / `xdg-open` (Linux)** · Right: Copy full path |
| `{git}` | — | Git branch + worktree + dirty `*` + `↑N↓M` + `+A/-D` + file count + `[🛡 Undo]` | Left: Git drawer · Right: Copy branch name |
| `{context}` | — | Context icon + progress bar + %/tokens + breakdown + compaction forecast | Left: Context drawer · Right: Copy context summary |
| `{quota}` | `{usage}` | Quota icon + `[Plan]` + quota bar + `Gem`/`C/G` `5h` & `week` + timers + pace + banked resets | Left: Quota drawer · Right: Copy quota summary |
| `{speed}` | — | Token/s velocity + Braille sparkline + session USD cost | — |
| `{environment}` | `{env}` | Sandbox badge + customization counts (`MCPs`/`skills`/`hooks`) + session duration | — |
| `{tools}` | — | Active running tool + top completed tool counts + error count | Left: Tools drawer |
| `{agents}` | `{swarm}` | Current-conversation subagents & `/swarm` roster summary | Left: Agents drawer |
| `{todos}` | `{steps}` | Active `update_steps` checklist progress | Left: Tools drawer |
| `{media}` | — | Clipboard guard + recent screenshot + pre-send pasted/staged media tray (`[🔍]`, `[×]`) | Left: Image preview / delete / stage |
| `{stash}` | — | Parked prompt + media stash `[📌 Pop]` pill | Left: Pop stash · Right: Delete stash |
| `{ports}` | — | Listening localhost dev server ports (`🌐 :5173`) | Left: Open URL · Right: Copy URL |
| `{controls}` | — | Toast banner + `[◈ Std ▾]` preset + `[🎨]` theme + `[≡]` dashboard | Left: Cycle / open · Right: Theme drawer |

### Atomic Element Variables (31 Fine-Grained Tokens) / 原子元素变量（31 个细粒度变量）

| Category / 分类 | Variable / 变量 | Aliases / 别名 | Renders / 展示内容 |
| :--- | :--- | :--- | :--- |
| **Model & Mode**<br>模型与模式 | `{model_name}` | — | Model icon + formatted model name only (clickable) / 仅模型图标与名称（可点击） |
| | `{effort}` | — | Reasoning effort badge (`[Med]`, `[High]`, `[XHigh]`) / 推理强度标签 |
| | `{provider}` | — | Provider/product tag when non-default / 供应商标签 |
| | `{mode}` | `{cycle_mode}` | Cycle/approval mode (`[Auto]`, `[Plan]`, `[Accept]`) or `[⚠ Confirm]` / 运行审批模式 |
| | `{vim}` | — | Active Vim editing mode (`[NORMAL]`, `[INSERT]`) / Vim 模式 |
| **Workspace & Git**<br>目录与 Git | `{session}` | `{title}` | Conversation title (`"Fix auth..."`) / 当前会话标题 |
| | `{git_branch}` | — | Git icon + worktree badge + branch name + dirty `*` (clickable) / Git 分支与脏标记 |
| | `{git_ahead_behind}` | — | Upstream divergence (`↑2 ↓1`) / 领先落后提交数 |
| | `{git_diff}` | `{git_stats}` | Working tree line diff (`+148/-19`) / 行级增删统计 |
| | `{git_files}` | — | Changed files badge (`(4f ▾)`) / 变更文件数 |
| | `{git_stash}` | — | Native git stash count (`{stash:2}`) / 原生 git stash 数量 |
| | `{undo}` | `{checkpoint}` | `[🛡 Undo]` shadow checkpoint rollback button / 影子检查点一键回滚按钮 |
| **Context**<br>上下文窗口 | `{context_bar}` | — | Context icon + progress bar (`barStyle`/`barWidth`/`barHeight`, clickable) / 上下文图标与进度条 |
| | `{context_pct}` | — | Context used percentage (`32%`, clickable) / 上下文占用百分比 |
| | `{context_tokens}` | — | Token ratio (`335k/1.0M`) / Token 占用比 |
| | `{context_remaining}` | — | Remaining context percentage (`68% left`) / 上下文剩余百分比 |
| | `{token_breakdown}` | `{cache}` | `In:…·Cache:…(%)·Out:…` breakdown / 输入、缓存命中与输出细分 |
| | `{forecast}` | `{compact_eta}` | Compaction turns forecast (`~14t`) or `[⚡ compact soon]` / `[⚠ /compact]` / 自动压缩预测 |
| **Quota & Plan**<br>配额与套餐 | `{plan}` | `{plan_tier}` | Plan tier badge (`[Ultra]`, `[Pro]`, `[Free]`) / 订阅套餐徽章 |
| | `{quota_bar}` | `{usage_bar}` | Quota icon + binding-window progress bar (`quotaBarStyle`/`quotaBarWidth`/`barHeight`, clickable) / 配额图标与进度条 |
| | `{quota_gem}` | `{gemini_quota}` | Gemini model-group `5h` & `week` quota (follows `quotaDisplay`) / Gemini 组配额 |
| | `{quota_3p}` | `{claude_quota}` | Claude/GPT (`C/G`) model-group `5h` & `week` quota (follows `quotaDisplay`) / Claude/GPT 组配额 |
| | `{credits}` | — | Remaining account credits (`Cr:1200`) / 剩余积分 |
| | `{pace}` | `{quota_pace}` | Quota burn pace indicator (`▲safe` / `▼fast`) / 配额消耗速率指示 |
| | `{banked_resets}` | — | Banked reset counter (`+2↻`) / 储备重置次数 |
| **Velocity, Cost & Env**<br>速率、费用与环境 | `{tok_rate}` | `{tps}` | Output speed (`⚡ 94 tok/s`) / 输出速率 |
| | `{sparkline}` | — | Braille turn-velocity sparkline (`⣀⣄⣤⣦⣶`) / 盲文速率微图 |
| | `{cost}` | — | Session USD cost (`$0.08`, respects `costMinUsd`) / 会话费用 |
| | `{sandbox}` | — | Sandbox badge (`🔒 Sandbox`) / 沙箱状态 |
| | `{config_counts}` | `{customizations}` | Loaded `rules·MCPs·skills·hooks` counts / 自定义项计数 |
| | `{duration}` | `{timer}` | Elapsed session duration (`⏱ 12m40s`) / 会话耗时 |
| **Tools, Media & Controls**<br>工具、媒体与控件 | `{active_tool}` | — | Currently executing tool & target file (clickable) / 当前运行中工具 |
| | `{tool_counts}` | — | Top completed tools & error counts (clickable) / 已完成工具统计 |
| | `{clipboard}` | — | OS clipboard image guard pill with `[🔍][⚡][×]` / 剪贴板图片检测胶囊 |
| | `{screenshot}` | — | Recent screenshot pill with `[+Stage]` / 近期截图胶囊 |
| | `{staged}` | `{attachments}` | Pre-send pasted/staged media pills `[#1 name 🔍 ×]` / 待发送图片托盘 |
| | `{toast}` | — | Transient inline action confirmation toast (`✓ Copied...`). Renders inline **only** when `display.toastStyle` is `"inline"`; automatically suppressed in `"bubble"` (default floating popover), `"line"`, and `"off"` modes so widgets never shift / 操作结果提示条（仅当 `display.toastStyle` 为 `"inline"` 时在行内渲染；默认 `"bubble"` 悬浮气泡、`"line"` 及 `"off"` 模式下自动隐藏，避免挤占控件位置） |
| | `{preset}` | — | Clickable `[◈ Std ▾]` preset cycler button / 预设切换按钮 |
| | `{theme}` | — | Clickable `[🎨]` theme cycler button / 主题切换按钮 |
| | `{dashboard}` | — | Clickable `[≡]` 4-Tab Dashboard button / 控制中心按钮 |

### Free-Layout Examples / 自由组合布局示例

```json
// Example 1: Minimal single-row bar with Finder-clickable folder + pure progress bars
// 示例 1：极简单行 + 点击目录打开 Finder/Explorer + 纯进度条展示
{
  "lines": [
    "{model_name} {effort} | {project} | {git_branch} {git_diff} | {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
  ]
}
```

```json
// Example 2: Custom 3-row cockpit separating workspace, metrics, and active tasks/media
// 示例 2：三行驾驶舱布局（第 1 行工作区，第 2 行上下文/配额/速率，第 3 行任务/媒体/控件）
{
  "lines": [
    "{model_name} {effort} {mode} | {project} | {git_branch} {git_ahead_behind} {git_diff} {undo}",
    "{context_bar} {context_pct} ({context_tokens}) {forecast} | {plan} {quota_bar} {quota_gem} {quota_3p} {pace} | {tok_rate} {cost} {duration}",
    "{active_tool} | {agents} | {todos} | {staged} | {stash} | {ports} | {preset} {theme} {dashboard}"
  ]
}
```

```sh
# Set via CLI using newline or `;;` to separate rows (clear with `""` to restore preset layout)
# 通过 CLI 设置（使用 `;;` 分隔多行；设为空字符串 `""` 恢复默认预设布局）
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {preset} {dashboard}"
antigravity-hud config set lines ""   # restore default preset layout / 恢复默认布局
```

---

## 4. Git Settings (`git` / `gitStatus`, 10 Fields) / Git 遥测配置

All 10 fields under `"git"` (legacy alias `"gitStatus"` also accepted for `claude-hud` compatibility):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `git.enabled` | `bool` | `true` | Enable passive `git --no-optional-locks` repository enrichment.<br>开启被动 Git 仓库状态采集（使用 `--no-optional-locks` 零锁冲突）。 |
| `git.showDirty` | `bool` | `true` | Show dirty marker (`*`) when uncommitted changes exist.<br>存在未提交改动时在分支后显示 `*` 脏状态标记。 |
| `git.showAheadBehind` | `bool` | `true` | Show upstream commit divergence (`↑N↓M`).<br>显示领先/落后上游分支的提交数（`↑N↓M`）。 |
| `git.showFileStats` | `bool` | `true` | Show working-tree line diff summary (`+added/-deleted`) and changed file count.<br>显示工作区行级增删统计（`+added/-deleted`）与变更文件数。 |
| `git.showStash` | `bool` | `false` | Show native `git stash` count badge (`{stash:N}`) on wide terminals (enabled in `full` preset).<br>在宽终端显示原生 `git stash` 数量（`full` 预设默认开启）。 |
| `git.showWorktree` | `bool` | `true` | Indicate linked Git worktrees when active.<br>在 Git Worktree 工作树中显示工作树标识。 |
| `git.showCheckpoints` | `bool` | `true` | Enable Git Shadow Checkpoint count & `[🛡 Undo]` integration inside the Git segment.<br>在 Git 区域联动显示影子检查点与 `[🛡 Undo]` 按钮。 |
| `git.useIcon` | `bool` | `true` | Prefix branch name with the active `iconMode` / `icons.git` glyph.<br>在分支名前显示 Git 图标（可通过 `icons.git` 自定义）。 |
| `git.timeoutMs` | `int` | `150` | `20..5000` (ms). Subprocess timeout for passive git status/diff commands.<br>Git 子进程查询超时毫秒数（范围 `20..5000`）。 |
| `git.cacheTtlSeconds` | `int` | `2` | `0..300` (seconds). Mtime-gated cache TTL for git telemetry (`0` = always refresh).<br>基于 mtime 的 Git 状态缓存 TTL 秒数（范围 `0..300`）。 |

---

## 5. Display Settings (`display`, 45 Fields) / 显示、进度条与配额配置

All 45 fields under `"display"` (`antigravity-hud config set` accepts both `display.<key>` and shorthand `<key>`, e.g. `display.barStyle` or `barStyle`):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `display.showModel` | `bool` | `true` | Show active model badge (e.g. `✦ Gemini 4 Carbon`).<br>显示当前模型徽章。 |
| `display.modelFormat` | `string` | `"compact"` | `"full"` \| `"compact"` \| `"short"` — Verbosity of the model display name.<br>模型名称格式：完整（`full`）、紧凑（`compact`）或简写（`short`）。 |
| `display.showProvider` | `bool` | `false` | Prefix model badge with provider name (enabled in `full` preset).<br>在模型名称前显示供应商名称（`full` 预设默认开启）。 |
| `display.showPlanTier` *(alias `showPlan`)* | `bool` | `true` | Show subscription plan tier badge (`[Ultra]` / `[Pro]` / `[Free]`) next to the quota icon in `standard` & `full` presets.<br>在配额图标旁显示订阅套餐徽章（`[Ultra]` / `[Pro]` / `[Free]`；`standard` 与 `full` 预设默认开启）。 |
| `display.showEffort` | `bool` | `true` | Show reasoning effort level (e.g. `Med`, `High`, `XHigh`).<br>显示当前模型推理强度级别。 |
| `display.showProject` | `bool` | `true` | Show active workspace/project directory path formatted by `pathLevels`. **Left-clicking opens the directory in Finder (macOS), Explorer (Windows/WSL2), or `xdg-open` (Linux); right-clicking copies the full path.**<br>显示当前工作区目录路径（受 `pathLevels` 控制）。**左键单击直接打开系统文件管理器（macOS Finder / Windows & WSL2 Explorer / Linux `xdg-open`），右键复制完整路径。** |
| `display.showSessionName` | `bool` | `false` | Show conversation title alongside project path (enabled in `full` preset).<br>在项目路径旁显示当前会话标题（`full` 预设默认开启）。 |
| `display.showLaunchDir` | `bool` | `true` | Fall back to launch/current working directory when workspace root is absent.<br>当缺少工作区根目录时显示启动目录路径。 |
| `display.showContextBar` | `bool` | `true` | Show visual context window progress meter bar.<br>显示上下文窗口可视化进度条。 |
| `display.barWidth` | `int` | `8` | `0..40` cells. `0` = responsive auto (`4..10` cells by terminal width); `1..40` = custom width (auto-clamped on narrow terminals).<br>上下文进度条宽度列数（`0..40`；`0` 为按终端宽度自适应，默认 `8`）。 |
| `display.barHeight` | `int` | `1` | `1..3` terminal rows. `1` = standard single-row bar; `2` or `3` = vertically stacked multi-row thick progress bar rendered seamlessly across continuation rows right underneath the bar's exact column.<br>进度条高度行数（`1..3`；`1` 为单行，设为 `2` 或 `3` 可渲染多行加厚立体进度条，自动精确对齐列位置）。 |
| `display.barStyle` | `string` | `"smooth"` | One of **13 built-in pure-foreground styles** (see table below; default `"smooth"` preserves the signature green sub-cell bar `████▎░░░`).<br>13 种内置纯前景色进度条样式之一（见下表；默认保留经典平滑绿色进度条 `smooth`）。 |
| `display.contextValue` | `string` | `"both"` | `"percent"` \| `"tokens"` \| `"remaining"` \| `"both"` (`32% (335k/1.0M)`). Auto-simplifies `both` → `percent` on narrow terminals.<br>上下文数值显示格式：百分比、Token 数、剩余百分比或同时显示。 |
| `display.showTokenBreakdown` | `bool` | `false` | Show inline `In:…·Cache:…(%)·Out:…` breakdown on wide terminals (enabled in `full` preset).<br>在宽终端显示输入/缓存命中率/输出细分（`full` 预设默认开启）。 |
| `display.showCompactionForecast` | `bool` | `true` | Show estimated remaining turns before auto-compaction (`~14t`).<br>显示距离自动压缩（`/compact`）的预计剩余轮数。 |
| `display.showQuota` *(alias `showUsage`)* | `bool` | `true` | Show plan & model-group-aware multi-window quota (`5h` + `week`, e.g. `Gem 5h:85.8% week:44.1% · C/G ...`).<br>显示按套餐与模型组区分的多窗口配额（兼容旧键 `showUsage`）。 |
| `display.quotaBarEnabled` *(alias `usageBarEnabled`)* | `bool` | `true` | Render the summary progress bar beside `[Ultra]` in `standard` & `full` presets (e.g. `🔋 [Ultra] ██▎░░`).<br>在 `[Ultra]` 旁显示配额摘要绿色进度条（`standard` 与 `full` 预设默认开启；兼容旧键 `usageBarEnabled`）。 |
| `display.quotaBarWidth` *(alias `usageBarWidth`)* | `int` | `5` | `1..40` cells. Width of quota/usage progress bars.<br>配额/用量进度条宽度列数（`1..40`，默认 `5`）。 |
| `display.quotaBarStyle` *(alias `usageBarStyle`)* | `string` | `""` *(inherits `barStyle`)* | Optional independent bar style for quota/usage bars (any of the 13 `barStyle` values; empty string inherits `display.barStyle`).<br>配额进度条独立样式（支持全部 13 种样式；留空则继承 `display.barStyle`）。 |
| `display.quotaDisplay` *(alias `usageDisplay`)* | `string` | `"summary"` | `"summary"` \| `"bar"` \| `"bar-only"` \| `"bar-percent"` \| `"percent"` — Controls whether each quota window (`5h`, `week`) shows text percentages, pure progress bars, or bar + percentage (see table below).<br>配额/用量展示模式：支持将文字百分比替换为进度条（详见下表）。 |
| `display.showResetTimer` | `bool` | `true` | Show countdown timer until quota window reset (e.g. `(3d14h)`).<br>显示配额窗口重置倒计时。 |
| `display.showQuotaPace` | `bool` | `true` | Show quota burn pace indicator (`▲safe` / `▼fast`) computed from the active group's binding window.<br>显示配额消耗速率评估指示（`▲safe` / `▼fast`）。 |
| `display.showBankedResets` | `bool` | `true` | Show banked quota reset count (`+N↻`) when available.<br>显示可用储备重置次数（`+N↻`）。 |
| `display.showCost` | `bool` | `true` | Show session USD cost (hidden below `thresholds.costMinUsd`).<br>显示当前会话美元费用（低于 `thresholds.costMinUsd` 时隐藏）。 |
| `display.showSpeed` | `bool` | `true` | Show real-time output generation velocity (`tok/s`).<br>显示模型实时输出速率（`tok/s`）。 |
| `display.showSparkline` | `bool` | `true` | Show Braille turn-velocity sparkline (`⣀⣄⣤⣦⣶`) beside speed.<br>在速率旁显示盲文趋势微图（Sparkline）。 |
| `display.showDuration` | `bool` | `true` | Show elapsed session duration (`⏱ 12m40s`).<br>显示会话累计耗时。 |
| `display.showConfigCounts` | `bool` | `false` | Show loaded Antigravity customization counts (skills, hooks, MCP servers; enabled in `full` preset).<br>显示已加载的 Skills / Hooks / MCP 数量（`full` 预设开启）。 |
| `display.showSandbox` | `bool` | `false` | Show sandbox status badge (`🔒 Sandbox`) when active (enabled in `full` preset).<br>显示沙箱状态标识（`full` 预设开启）。 |
| `display.showCycleMode` | `bool` | `true` | Show `agy` cycle/approval mode badge (e.g. `[Auto]`).<br>显示 `agy` 运行/审批模式标识。 |
| `display.showVimMode` | `bool` | `true` | Show Vim editing mode indicator (`[NORMAL]` / `[INSERT]`) when active.<br>开启 Vim 模式时显示当前编辑模式状态。 |
| `display.showTools` | `bool` | `true` | Show active & completed tool execution pill.<br>显示正在执行及已完成工具调用胶囊。 |
| `display.showAgents` | `bool` | `true` | Show active subagent count/status pill strictly scoped to the current conversation.<br>显示仅限当前会话的活跃子代理状态胶囊。 |
| `display.showSwarm` | `bool` | `true` | Show native `/swarm` worker roster & board sequence pill strictly scoped to the current conversation.<br>显示仅限当前会话的原生 `/swarm` 集群状态胶囊。 |
| `display.showTodos` | `bool` | `true` | Show active `update_steps` checklist progress pill (`▸ Step (2/5)`).<br>显示 `update_steps` 任务清单进度胶囊。 |
| `display.showMedia` | `bool` | `true` | Show pre-submission pasted/dragged/staged image tray pills (`[#1 name W×H 🔍 ×]`, `[×All]`).<br>显示发送前粘贴/拖拽/暂存的图片托盘胶囊。 |
| `display.showClipboard` | `bool` | `false` | Opt-in pre-paste OS clipboard image guard pill (`📋 Clip [🔍][⚡][×]`). Off by default.<br>粘贴前系统剪贴板图片检测栏（默认关闭）。 |
| `display.showRecentScreenshots` | `bool` | `false` | Opt-in auto-detector pill for screenshots captured within the last 90 seconds (`📸 Shot [+Stage]`). Off by default.<br>90 秒内新截图自动发现胶囊（默认关闭）。 |
| `display.showCheckpoints` | `bool` | `true` | Show Git Shadow Checkpoint `[🛡 Undo]` quick-rollback pill when checkpoints exist.<br>存在影子检查点时显示 `[🛡 Undo]` 快速回滚按钮。 |
| `display.showStash` | `bool` | `true` | Show parked prompt + media stash pill (`[📌 Pop]`) when stashes exist.<br>存在已暂存 Prompt 草稿时显示 `[📌 Pop]` 快捷按钮。 |
| `display.showPorts` | `bool` | `true` | Show listening localhost dev-server ports (`🌐 :5173`).<br>显示本地监听开发端口。 |
| `display.showPresetPill` | `bool` | `true` | Show clickable `[◈ Std ▾]` preset cycler pill (left-click cycles `compact` → `standard` → `full`; right-click opens Theme/Language drawer).<br>显示可点击预设切换按钮 `[◈ Std ▾]`。 |
| `display.showThemePill` | `bool` | `false` | Show dedicated clickable `[🎨]` theme cycler pill (auto-shown in `full` preset and `dock` mode).<br>显示独立 `[🎨]` 主题切换按钮。 |
| `display.showToast` | `bool` | `true` | Enable transient action confirmation feedback (`✓ Language: zh-CN`, `✓ Opened in Finder: ...`). Set `false` to disable all action status toasts.<br>开启操作完成后的短暂状态反馈提示；设为 `false` 可彻底关闭状态提示。 |
| `display.toastStyle` | `string` | `"bubble"` | `"bubble"` *(default, aliases `float`/`popup`)* \| `"line"` *(aliases `row`/`bottom`)* \| `"inline"` \| `"off"`<br>• `"bubble"`: Renders a **floating rounded popover bubble with smooth TrueColor fade-out** in the top-right viewport inside `wrap` (zero HUD layout shift, zero extra line wraps, zero `SIGWINCH` on fade-out, click or scroll to dismiss; falls back to `"line"` outside `wrap`).<br>• `"line"`: Renders a dedicated standalone line at the very bottom of the HUD, auto-cleared after 2s.<br>• `"inline"`: Appends to the unused right-hand tail of the bottom row without shifting widgets.<br>• `"off"`: Disables action status toasts.<br>状态提示样式：`"bubble"`（默认，`wrap` 内右上角悬浮圆角气泡并平滑淡出，完全不挤占 HUD 布局且消失时不触发重排；非 `wrap` 自动回退 `"line"`）、`"line"`（末尾独立一行定时清除）、`"inline"`（末行尾随空闲列）、`"off"`（关闭）。 |

### All 13 Progress Bar Styles (`barStyle` / `quotaBarStyle`) / 全部 13 种进度条样式

Every style uses strictly 1-cell pure-foreground glyphs (zero background rectangles) and adapts cleanly to `barWidth` (`0..40`), `quotaBarWidth` (`1..40`), and `barHeight` (`1..3`):

| `barStyle` | Aliases / 别名 | Preview (60%, width 8) / 预览效果 | Description / 风格说明 |
| :--- | :--- | :---: | :--- |
| `smooth` *(default)* | — | `████▊░░░` | High-resolution 1/8 sub-cell block (`▏▎▍▌▋▊▉█` + `░`) — signature default green bar / 1/8 亚像素平滑块（默认经典绿色进度条） |
| `block` | — | `█████░░░` | Classic full-cell solid block (`█` / `░`) / 经典实心方块 |
| `shaded` | `shade` | `▓▓▓▓▒░░░` | Soft 3-step gradient density (`▓` / `▒` / `░`) / 柔和网点渐变 |
| `parallelogram` | `slant` | `▰▰▰▰▰▱▱▱` | Sleek slanted telemetry capsules (`▰` / `▱`) / 倾斜平行四边形遥测条 |
| `pill` | `capsule` | `━━━━━───` | Heavy-to-light rounded line bar (`━` / `─`) / 粗细对比极简线条 |
| `pipe` | `vertical` | `┃┃┃┃┃┆┆┆` | Vertical equalizer meters (`┃` / `┆`) / 竖条均衡器风格 |
| `segmented` | `segment` | `▪▪▪▪▪▫▫▫` | Crisp micro-square LED segments (`▪` / `▫`) / 精致小方块分段 |
| `diamond` | `gem` | `◆◆◆◆◆◇◇◇` | Geometric diamond markers (`◆` / `◇`) / 菱形几何刻度 |
| `dot` | `dots` | `●●●●●···` | Minimalist circular dots (`●` / `·`) / 极简圆点 |
| `star` | `spark` | `✦✦✦✦✦···` | Antigravity 4-point star sparks (`✦` / `·`) / 星芒微光风格 |
| `thin` | `half` | `▄▄▄▄▄───` | Sleek lower-half bar (`▄` / `─`) / 底部半高细条 |
| `braille` | — | `⣿⣿⣿⣿⣿⣄░░` | 8-dot ultra-smooth vertical Braille (`⣀⣄⣤⣦⣶⣷⣿` / `░`) / 8 点盲文高精度渐进条 |
| `ascii` | — | `#####---` | Universal 7-bit ASCII (`#` / `-`) — auto-used in `iconMode: "ascii"` / 通用纯 ASCII |

> **Multi-Row Height (`display.barHeight: 2` or `3`) / 多行高度定制:**  
> Setting `barHeight` to `2` or `3` stacks additional aligned bar rows directly beneath every context/quota bar for a bold, dashboard-grade visual meter (works in both default layout and custom `lines` templates).

### Quota / Usage Bar Display Modes (`quotaDisplay`) / 用量配额进度条展示模式

| `display.quotaDisplay` | Visual Example / 渲染示例 | Description / 效果说明 |
| :--- | :--- | :--- |
| `summary` *(default)* | `🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h) week:44.1%(3d14h)` | Plan badge + summary green bar (controlled by `quotaBarEnabled`) + percentage readouts per window.<br>默认样式：套餐徽章 + 顶部绿色总进度条 + 各窗口精确百分比与倒计时。 |
| `bar` | `🔋 [Ultra] Gem 5h:████▎(3h) week:██▏░░(3d14h)` | **Replaces each window's percentage text with a pure progress bar** (plus reset timer if enabled).<br>**将各窗口（`5h`/`week`）的百分比直接替换为进度条**（保留重置倒计时）。 |
| `bar-percent` *(aliases `both`, `bar+percent`)* | `🔋 [Ultra] Gem 5h:████▎ 85.8%(3h) week:██▏░░ 44.1%(3d14h)` | Shows **both** an inline progress bar and the exact percentage for every quota window.<br>每个配额窗口同时显示进度条与百分比数值。 |
| `bar-only` *(alias `baronly`)* | `🔋 [Ultra] ████▎░░░` | Ultra-compact **pure bar only** representing the active group's binding quota window (hides `5h:`/`week:` text).<br>极简纯进度条模式：仅显示套餐与当前最紧配额窗口进度条，隐藏所有文字读数。 |
| `percent` *(alias `text`)* | `🔋 [Ultra] Gem 5h:85.8%(3h) week:44.1%(3d14h)` | Text percentages only (hides the quota bar even when `quotaBarEnabled` is `true`).<br>纯文字百分比模式，不显示配额进度条。 |

---

## 6. Thresholds (`thresholds`, 9 Fields) / 语义告警阈值

All 9 fields under `"thresholds"` (`config.Validate()` enforces monotonic ordering: `contextWarning <= contextCompactSoon <= contextCritical` and `quotaLowCritical <= quotaLowWarning`):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `thresholds.contextWarning` | `float64` | `60` | `(0, 100)` (CLI `1..100`). Context used % at which meter switches to `warning` color.<br>上下文占用进入警告色（黄/琥珀）的百分比阈值。 |
| `thresholds.contextCompactSoon` | `float64` | `80` | `(0, 100)` (CLI `1..100`). Context used % at which `[⚡ compact soon]` alert appears.<br>触发 `[⚡ compact soon]` 即将自动压缩提示的百分比阈值。 |
| `thresholds.contextCritical` | `float64` | `90` | `(0, 100]` (CLI `1..100`). Context used % at which `[⚠ /compact]` critical red alert appears.<br>触发 `[⚠ /compact]` 危急红色告警的百分比阈值。 |
| `thresholds.quotaLowWarning` | `float64` | `30` | `(0, 100)` (CLI `1..100`). Remaining quota % at or below which quota switches to `warning` color.<br>剩余配额低于等于该百分比时显示警告色。 |
| `thresholds.quotaLowCritical` | `float64` | `10` | `(0, 100)` (CLI `1..100`). Remaining quota % at or below which quota switches to `critical` red color.<br>剩余配额低于等于该百分比时显示危急红色。 |
| `thresholds.usageWarning` | `float64` | `70` | `(0, 100)` (CLI `1..100`). Used-quota % warning alias (complement of `quotaLowWarning`).<br>已用配额警告百分比兼容字段（与 `quotaLowWarning` 互补）。 |
| `thresholds.usageCritical` | `float64` | `90` | `(0, 100]` (CLI `1..100`). Used-quota % critical alias (complement of `quotaLowCritical`).<br>已用配额危急百分比兼容字段（与 `quotaLowCritical` 互补）。 |
| `thresholds.mediaLargeBytes` | `int64` | `1048576` *(1 MiB)* | `> 0` bytes. Image byte threshold that highlights clipboard/media compression hints.<br>触发剪贴板/大图压缩建议的字节体积阈值（默认 1 MiB）。 |
| `thresholds.costMinUsd` | `float64` | `0.005` | `>= 0` USD. Signal-to-noise floor; session cost is hidden until it reaches this value.<br>会话费用显示下限（美元），低于此值时隐藏以减少噪音。 |

---

## 7. Checkpoints (`checkpoints`, 3 Fields) / Git 影子检查点配置

All 3 fields under `"checkpoints"` controlling turn-by-turn off-branch Git Shadow Checkpoints (`/undo`):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `checkpoints.autoCheckpoint` | `bool` | `true` | Automatically capture a `<10ms` `git stash create` shadow snapshot (zero mutation to `HEAD`, `.git/index`, or `refs/stash`) on each `PreInvocation` turn.<br>是否在每轮 `PreInvocation` 自动创建无感 Git 影子检查点（不触碰 `HEAD`、暂存区与 `refs/stash`）。 |
| `checkpoints.maxCheckpoints` | `int` | `25` | `1..500`. Maximum rolling checkpoints retained per conversation.<br>每个会话保留的最大检查点滚动数量（范围 `1..500`）。 |
| `checkpoints.maxUntrackedFileBytes` | `int64` | `1048576` *(1 MiB)* | `> 0` bytes. Maximum size per untracked file backed up alongside a checkpoint.<br>随检查点备份的单个未跟踪文件最大字节数（默认 1 MiB）。 |

---

## 8. Colors (`colors`, 24 Fields) / 自定义色彩令牌

Every field under `"colors"` defaults to `""` (inherit from the active `theme`).  
**Pure Foreground Design / 纯前景色设计:** All 8 built-in themes leave `pillBg` and `hoverBg` empty (`""`) for zero background fill rectangles—clickable elements show **bold + underline** in `hoverFg` on mouse hover.

### Accepted Color Token Formats / 支持的色彩格式

- **Hex TrueColor / 十六进制真彩:** `"#RRGGBB"` or `"#RGB"` (e.g. `"#38BDF8"`, `"#0ff"`). Automatically downsampled on 256-color and ANSI-16 terminals.
- **256-Color Index / 256 色编号:** String `"0"`..`"255"` or raw JSON integer `0`..`255`.
- **ANSI-16 Named Tokens / ANSI-16 颜色名:** `"black"`, `"red"`, `"green"`, `"yellow"` (`"amber"`, `"orange"`), `"blue"`, `"magenta"` (`"purple"`), `"cyan"`, `"white"`, `"brightBlack"` (`"gray"`, `"grey"`), `"brightRed"`, `"brightGreen"`, `"brightYellow"`, `"brightBlue"`, `"brightMagenta"`, `"brightCyan"`, `"brightWhite"`, `"dim"`, or `""` / `"none"` / `"default"` to inherit from the active theme.

### All 24 Color Keys / 全部 24 个色彩键

| JSON Key / 配置键 | Default (`antigravity` theme) | Role / 用途说明 (English / 简体中文) |
| :--- | :--- | :--- |
| `colors.model` | `""` *(inherits `#38BDF8`)* | Model name & Dashboard `[≡]` icon foreground / 模型名称与 `[≡]` 控制中心按钮前景色 |
| `colors.effort` | `""` *(inherits `#A78BFA`)* | Reasoning effort badge & `[🎨]` theme icon / 推理强度与主题图标颜色 |
| `colors.project` | `""` *(inherits `#60A5FA`)* | Workspace / project path text / 项目工作区路径颜色 |
| `colors.gitBranch` | `""` *(inherits `#C084FC`)* | Git branch name & worktree badge / Git 分支名与工作树颜色 |
| `colors.gitDirty` | `""` *(inherits `#FBBF24`)* | Git dirty marker (`*`) / Git 未提交脏状态标记颜色 |
| `colors.gitAdded` | `""` *(inherits `#34D399`)* | Git added lines (`+N`) / Git 新增行数颜色 |
| `colors.gitDeleted` | `""` *(inherits `#F43F5E`)* | Git deleted lines (`-N`) / Git 删除行数颜色 |
| `colors.ok` | `""` *(inherits `#34D399`)* | Healthy context/quota, pace `▲safe`, active ports, toast banner / 健康状态、安全速率、端口与成功提示色 |
| `colors.warning` | `""` *(inherits `#FBBF24`)* | Warning threshold context/quota, pace `▼fast`, optimize bolt / 警告级上下文/配额与压缩提示色 |
| `colors.compactSoon` | `""` *(inherits `#F97316`)* | `[⚡ compact soon]` alert tier / 即将自动压缩告警色 |
| `colors.critical` | `""` *(inherits `#F43F5E`)* | Critical context/quota alerts, `[×]` delete & `[✕]` close buttons / 危急告警与删除/关闭按钮颜色 |
| `colors.muted` | `""` *(inherits `#94A3B8`)* | Separators, brackets, secondary metadata, dim labels / 分隔符、括号与次要辅助文字颜色 |
| `colors.border` | `""` *(inherits `#64748B`)* | Drawer & Dashboard box-drawing borders / 抽屉与控制面板边框颜色 |
| `colors.accent` | `""` *(inherits `#818CF8`)* | Drawer titles, `[◈ Std ▾]` preset pill, `[🛡 Undo]`, `[🔍]` preview icon / 标题、预设按钮、撤销与预览图标强调色 |
| `colors.pillBg` | `""` *(pure foreground — none)* | Optional pill background fill / 可选胶囊背景填充色（默认空，纯前景色无背景框） |
| `colors.pillFg` | `""` *(inherits `#E2E8F0`)* | Default pill label foreground / 胶囊默认前景文字色 |
| `colors.hoverBg` | `""` *(pure foreground — none)* | Optional hover background fill / 可选鼠标悬停背景色（为空时采用加粗+下划线+`hoverFg`） |
| `colors.hoverFg` | `""` *(inherits `#38BDF8`)* | Mouse-hover foreground highlight on clickable pills & buttons / 鼠标悬停高亮前景色 |
| `colors.toolRunning` | `""` *(inherits `#38BDF8`)* | Currently running tool spinner & name / 运行中工具状态色 |
| `colors.toolDone` | `""` *(inherits `#34D399`)* | Completed tool counter (`✓N`) / 已完成工具计数色 |
| `colors.toolError` | `""` *(inherits `#F43F5E`)* | Failed tool indicator (`✗`) / 失败工具错误色 |
| `colors.agent` | `""` *(inherits `#A78BFA`)* | Current-conversation subagent & `/swarm` roster pill / 当前会话子代理与集群成员胶囊色 |
| `colors.media` | `""` *(inherits `#2DD4BF`)* | Pre-send pasted/staged image pills, clipboard guard & screenshots / 待发送图片、剪贴板与截图胶囊色 |
| `colors.stash` | `""` *(inherits `#F59E0B`)* | Prompt draft stash pill (`[📌 Pop]`) / 草稿暂存保险箱胶囊色 |

---

## 9. Custom Emojis & Icons (`icons`, 33 Fields) / 自定义 Emoji 与图标

Every icon/emoji across the HUD can be customized independently under `"icons"`!  
HUD 内的全部 33 个图标与 Emoji 均支持在 `"icons"` 中单独自定义：

- **Leave empty (`""`) / 留空:** Inherits the active `iconMode` default (`unicode`, `nerdfont`, or `ascii`).
- **Set any emoji, symbol, or short label / 自定义任意 Emoji 或文字:** E.g. `"🤖"`, `"🚀"`, `"💎"`, `"CTX"`, `"BAT"`. Case and Unicode emoji are preserved verbatim!
- **Hide an icon completely / 完全隐藏某个图标:** Set its value to `"none"` or `"off"` (or `"-"`) — spacing automatically collapses so no extra leading spaces remain.
- **Friendly CLI Aliases / 快捷别名:** `icons.brain` → `icons.context`, `icons.battery` / `icons.usage` → `icons.quota`, `icons.folder` / `icons.dir` → `icons.project`.

| JSON Key / 配置键 | Aliases / 别名 | Unicode Default | Nerd Font Default | ASCII Default | Purpose / 用途 |
| :--- | :--- | :---: | :---: | :---: | :--- |
| `icons.model` | — | `✦` | `󰚩` | `*` | Model badge icon / 模型图标 |
| `icons.project` | `folder`, `dir` | `📁` | `󰉋` | `@` | Project directory icon (Finder/Explorer click) / 项目目录图标 |
| `icons.git` | — | `🌿` | `` | `git:` | Git branch icon / Git 分支图标 |
| `icons.worktree` | — | `⎇` | `` | `wt:` | Git worktree indicator / Worktree 图标 |
| `icons.context` | `brain` | `🧠` | `󰍛` | `CTX` | Context window icon / 上下文窗口图标 |
| `icons.quota` | `battery`, `usage` | `🔋` | `󰁹` | `Q:` | Account quota / usage icon / 套餐配额图标 |
| `icons.speed` | — | `⚡` | `󱐋` | `~` | Token/s speed icon / 输出速率图标 |
| `icons.cost` | — | `$` | `$` | `$` | Cost prefix symbol / 费用货币前缀 |
| `icons.timer` | — | `⏱` | `󰔛` | `t:` | Session duration icon / 会话耗时图标 |
| `icons.sandbox` | — | `🔒` | `󰒃` | `SBX` | Sandbox indicator / 沙箱图标 |
| `icons.toolRunning` | — | `◐` | `󰔟` | `~` | Active running tool icon / 运行中工具图标 |
| `icons.toolDone` | — | `✓` | `✓` | `ok` | Completed tool / toast checkmark / 完成标记 |
| `icons.toolError` | — | `✗` | `✗` | `!` | Tool error icon / 工具错误标记 |
| `icons.agent` | — | `🤖` | `󰚩` | `AG` | Subagent icon / 子代理图标 |
| `icons.swarm` | — | `🐝` | `󰠠` | `SW` | `/swarm` cluster icon / 集群图标 |
| `icons.stepActive` | — | `▸` | `▸` | `>` | Active checklist step / 进行中步骤 |
| `icons.stepDone` | — | `✓` | `✓` | `ok` | Completed checklist step / 已完成步骤 |
| `icons.media` | — | `🖼` | `󰋩` | `IMG` | Media attachment icon / 图片附件图标 |
| `icons.clipboard` | — | `📋` | `󰅍` | `CLIP` | Clipboard image guard icon / 剪贴板图片图标 |
| `icons.screenshot` | — | `📸` | `󰄀` | `SHOT` | Recent screenshot icon / 新截图图标 |
| `icons.checkpoint` | — | `🛡` | `󰦛` | `UNDO` | Shadow checkpoint `/undo` icon / 检查点撤销图标 |
| `icons.stash` | — | `📌` | `󰐃` | `PIN` | Draft stash `/stash` icon / 草稿暂存图标 |
| `icons.port` | — | `🌐` | `󰖟` | `:` | Localhost dev port icon / 本地端口图标 |
| `icons.preset` | — | `◈` | `◈` | `#` | Preset switcher pill icon / 预设切换图标 |
| `icons.theme` | — | `🎨` | `󰏘` | `T` | Theme cycler button icon / 主题按钮图标 |
| `icons.dashboard` | — | `≡` | `󰕮` | `=` | Dashboard `[≡]` button icon / 控制中心图标 |
| `icons.warning` | — | `⚠` | `󰀪` | `!` | Critical warning icon / 告警图标 |
| `icons.compactBolt` | — | `⚡` | `󱐋` | `!` | Compact-soon / optimize bolt icon / 压缩预警与优化图标 |
| `icons.ahead` | — | `↑` | `↑` | `^` | Git ahead commits arrow / Git 领先提交箭头 |
| `icons.behind` | — | `↓` | `↓` | `v` | Git behind commits arrow / Git 落后提交箭头 |
| `icons.reset` | — | `↻` | `󰑐` | `R` | Banked reset counter icon / 储备重置图标 |
| `icons.paceSafe` | — | `▲safe` | `▲safe` | `safe` | Safe quota burn pace label / 安全消耗速率标识 |
| `icons.paceFast` | — | `▼fast` | `▼fast` | `fast` | Fast quota burn pace label / 过快消耗速率标识 |

```sh
# Customize or hide any emoji live (hot-applies immediately)
# 在线自定义或隐藏任意 Emoji（立即热生效）
antigravity-hud config set icons.context "🧬"          # or icons.brain "🧬"
antigravity-hud config set icons.quota "⚡"            # or icons.battery "⚡"
antigravity-hud config set icons.project "📂"          # or icons.folder "📂"
antigravity-hud config set icons.model "🚀"
antigravity-hud config set icons.git "none"            # hide Git emoji completely / 隐藏 Git 图标
antigravity-hud config set icons.context ""            # restore default 🧠 / 恢复默认图标
```

---

## 10. CLI Configuration Commands & Complete JSON Template / CLI 配置命令与完整 JSON 模板

### CLI Commands / 命令行管理

`antigravity-hud config` reads all merged layers, atomically saves mutations (`0600`) to your primary user config file (ignoring transient env overrides so they never leak into saved JSON), and broadcasts `SIGWINCH` (`NotifyActiveSessions`) so running `agy` and `dock` sessions hot-apply changes immediately without restarting `agy`:  
`antigravity-hud config` 读取全部合并层并以 `0600` 原子写入主配置文件，同时广播 `SIGWINCH`，无需重启 `agy` 即可立即热生效：

```sh
# List all flattened dot-notation keys and active values (supports --json and --dir <path>)
antigravity-hud config list

# Print complete resolved JSON configuration
antigravity-hud config show

# Read any key (supports icons.*, colors.*, lines, and friendly aliases)
antigravity-hud config get language
antigravity-hud config get display.barStyle
antigravity-hud config get icons.context

# Update any key atomically (booleans accept true|1|yes|on|enable / false|0|no|off|disable)
antigravity-hud config set language zh-CN
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram
antigravity-hud config set display.barWidth 12
antigravity-hud config set display.barHeight 2
antigravity-hud config set display.quotaDisplay bar
antigravity-hud config set display.quotaBarWidth 8
antigravity-hud config set display.quotaBarStyle pill
antigravity-hud config set icons.context "🧬"
antigravity-hud config set icons.quota "🔋"
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"

# Reset user configuration back to core.DefaultConfig()
antigravity-hud config reset

# Show primary save path (or --all for every merged layer in precedence order)
antigravity-hud config path
antigravity-hud config path --all

# Convenient top-level preset & theme shorthands
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [antigravity|grok-neon|catppuccin|tokyo-night|nord|gruvbox|zen-mono|light|next|list]
```

### Complete Copy-Pasteable `config.json` (All 137 Default Fields) / 完整全字段默认配置模板

Every single field in `internal/core/core.go` shown with its exact built-in default value (100% valid JSON ready to copy-paste):

```json
{
  "preset": "standard",
  "lineLayout": "expanded",
  "lineWrap": "hybrid",
  "elementOrder": [
    "model",
    "project",
    "git",
    "context",
    "quota",
    "speed",
    "environment",
    "tools",
    "agents",
    "todos",
    "media",
    "stash",
    "ports",
    "controls"
  ],
  "lines": [],
  "separator": " │ ",
  "pathLevels": 2,
  "iconMode": "unicode",
  "osc8Links": false,
  "osc8Actions": false,
  "preferredEditor": "auto",
  "theme": "antigravity",
  "language": "en",
  "git": {
    "enabled": true,
    "showDirty": true,
    "showAheadBehind": true,
    "showFileStats": true,
    "showStash": false,
    "showWorktree": true,
    "showCheckpoints": true,
    "useIcon": true,
    "timeoutMs": 150,
    "cacheTtlSeconds": 2
  },
  "display": {
    "showModel": true,
    "modelFormat": "compact",
    "showProvider": false,
    "showPlanTier": true,
    "showEffort": true,
    "showProject": true,
    "showSessionName": false,
    "showLaunchDir": true,
    "showContextBar": true,
    "barWidth": 8,
    "barHeight": 1,
    "barStyle": "smooth",
    "contextValue": "both",
    "showTokenBreakdown": false,
    "showCompactionForecast": true,
    "showQuota": true,
    "quotaBarEnabled": true,
    "quotaBarWidth": 5,
    "quotaBarStyle": "",
    "quotaDisplay": "summary",
    "showResetTimer": true,
    "showQuotaPace": true,
    "showBankedResets": true,
    "showCost": true,
    "showSpeed": true,
    "showSparkline": true,
    "showDuration": true,
    "showConfigCounts": false,
    "showSandbox": false,
    "showCycleMode": true,
    "showVimMode": true,
    "showTools": true,
    "showAgents": true,
    "showSwarm": true,
    "showTodos": true,
    "showMedia": true,
    "showClipboard": false,
    "showRecentScreenshots": false,
    "showCheckpoints": true,
    "showStash": true,
    "showPorts": true,
    "showPresetPill": true,
    "showThemePill": false,
    "showToast": true,
    "toastStyle": "bubble"
  },
  "thresholds": {
    "contextWarning": 60,
    "contextCompactSoon": 80,
    "contextCritical": 90,
    "quotaLowWarning": 30,
    "quotaLowCritical": 10,
    "usageWarning": 70,
    "usageCritical": 90,
    "mediaLargeBytes": 1048576,
    "costMinUsd": 0.005
  },
  "checkpoints": {
    "autoCheckpoint": true,
    "maxCheckpoints": 25,
    "maxUntrackedFileBytes": 1048576
  },
  "colors": {
    "model": "",
    "effort": "",
    "project": "",
    "gitBranch": "",
    "gitDirty": "",
    "gitAdded": "",
    "gitDeleted": "",
    "ok": "",
    "warning": "",
    "compactSoon": "",
    "critical": "",
    "muted": "",
    "border": "",
    "accent": "",
    "pillBg": "",
    "pillFg": "",
    "hoverBg": "",
    "hoverFg": "",
    "toolRunning": "",
    "toolDone": "",
    "toolError": "",
    "agent": "",
    "media": "",
    "stash": ""
  },
  "icons": {
    "model": "",
    "project": "",
    "git": "",
    "worktree": "",
    "context": "",
    "quota": "",
    "speed": "",
    "cost": "",
    "timer": "",
    "sandbox": "",
    "toolRunning": "",
    "toolDone": "",
    "toolError": "",
    "agent": "",
    "swarm": "",
    "stepActive": "",
    "stepDone": "",
    "media": "",
    "clipboard": "",
    "screenshot": "",
    "checkpoint": "",
    "stash": "",
    "port": "",
    "preset": "",
    "theme": "",
    "dashboard": "",
    "warning": "",
    "compactBolt": "",
    "ahead": "",
    "behind": "",
    "reset": "",
    "paceSafe": "",
    "paceFast": ""
  }
}
```
