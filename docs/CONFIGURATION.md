# Antigravity HUD Configuration Reference / 配置参考手册

> **Complete Bilingual Reference (`English` & `简体中文`) for 100% of `antigravity-hud` configuration keys, merge precedence, presets, 8-language secondary-menu localization, themes, thresholds, colors, and CLI commands.**  
> **完整双语配置手册：涵盖 `antigravity-hud` 全部 96 个配置字段、四层配置合并优先级、预设、8 语言二级菜单本地化、内置纯前景色主题、告警阈值、色彩令牌与 CLI 配置命令。**

---

## Table of Contents / 目录

1. [Configuration Files & 4-Layer Merge Precedence / 配置文件与四层合并优先级](#1-configuration-files--4-layer-merge-precedence--配置文件与四层合并优先级)
2. [Top-Level Settings (`Config`) / 顶层配置项](#2-top-level-settings-config--顶层配置项)
   - [Density Presets (`preset`) / 密度预设](#density-presets-preset--密度预设)
   - [Secondary-Menu Localization (`language`) / 二级菜单多语言](#secondary-menu-localization-language--二级菜单多语言)
   - [Built-In Themes (`theme`) / 内置纯前景色主题](#built-in-themes-theme--内置纯前景色主题)
   - [Element Identifiers (`elementOrder`) / 元素顺序标识](#element-identifiers-elementorder--元素顺序标识)
3. [Git Settings (`git` / `gitStatus`) / Git 遥测配置](#3-git-settings-git--gitstatus--git-遥测配置)
4. [Display Settings (`display`) / 显示与组件开关 (38 Fields)](#4-display-settings-display--显示与组件开关-38-fields)
5. [Thresholds (`thresholds`) / 语义告警阈值 (9 Fields)](#5-thresholds-thresholds--语义告警阈值-9-fields)
6. [Checkpoints (`checkpoints`) / Git 影子检查点配置 (3 Fields)](#6-checkpoints-checkpoints--git-影子检查点配置-3-fields)
7. [Colors (`colors`) / 自定义色彩令牌 (24 Fields)](#7-colors-colors--自定义色彩令牌-24-fields)
8. [CLI Configuration Commands & JSON Examples / CLI 配置命令与 JSON 示例](#8-cli-configuration-commands--json-examples--cli-配置命令与-json-示例)

---

## 1. Configuration Files & 4-Layer Merge Precedence / 配置文件与四层合并优先级

Configuration is resolved from **lowest to highest precedence** across 4 layers (inspect active paths on your machine anytime with `antigravity-hud config path --all`):  
配置按**从低到高**的优先级通过四层合并生效（可随时运行 `antigravity-hud config path --all` 查看当前生效路径）：

| Precedence / 优先级 | Layer / 层级 | Path / Source / 路径与来源 | Notes / 说明 |
| :---: | :--- | :--- | :--- |
| **1 (Lowest)** | **Built-in Defaults**<br>内置默认值 | `core.DefaultConfig()` | Hardcoded zero-config `standard` preset defaults.<br>开箱即用的内置 `standard` 默认值。 |
| **2** | **User Config**<br>用户级全局配置 | 1. `~/.gemini/config/plugin_data/antigravity-hud/config.json` *(primary save target, or `$AGY_HUD_DATA_DIR/config.json` / `$PLUGIN_DATA/config.json`)*<br>2. `~/.gemini/antigravity-cli/hud/config.json` *(or `$ANTIGRAVITY_APP_DATA_DIR/hud/config.json`)* | Written atomically (`0600`) by `antigravity-hud config set`, Dashboard Tab 4 (`4: Global Settings`), and `/hud`.<br>由 `antigravity-hud config set`、控制面板 Tab 4（`4: 全局设置`）与 `/hud` 自动原子写入。 |
| **3** | **Project Override**<br>项目与工作区覆盖 | 1. `<workspace>/.agents/antigravity-hud.json` *(team/repo config)*<br>2. `<workspace>/.antigravity-hud.json` *(workspace root override)* | Scoped to the active project directory; overrides user defaults cleanly.<br>仅作用于当前工作区项目，便于团队共享或单仓库定制。 |
| **4 (Highest)** | **Explicit File & Environment Overrides**<br>显式路径与环境变量覆盖 | `$AGY_HUD_CONFIG` *(explicit JSON path, also overrides save target)* + Env vars below:<br>`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANGUAGE`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH` | Highest-precedence session overrides without modifying saved JSON files.<br>临时会话级最高优先级覆盖，不污染已保存的配置文件。 |

> **Tip / 提示:** If you keep a personal config at another path (for example `~/.gemini/antigravity-hud/config.json`), set `export AGY_HUD_CONFIG="$HOME/.gemini/antigravity-hud/config.json"` so both reads and `antigravity-hud config set` writes target that file.  
> 若希望将全局配置放在自定义路径（例如 `~/.gemini/antigravity-hud/config.json`），设置 `export AGY_HUD_CONFIG="$HOME/.gemini/antigravity-hud/config.json"` 即可统一读写位置。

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
| `AGY_HUD_RELEASE_BASE_URL` | Release download base | Overrides the base URL used by `bin/antigravity-hud` (bootstrap hydration) and `antigravity-hud update` to fetch release archives (`antigravity-hud_<ver>_<os>_<arch>.tar.gz`, `antigravity-hud-plugin.zip`) and `checksums.txt` (default: GitHub Releases for `v<ver>`; supports `file:///...`).<br>覆盖 `bin/antigravity-hud` 首次水合与 `antigravity-hud update` 拉取发布包和 `checksums.txt` 的基地址（支持 `file:///...`）。 |
| `AGY_HUD_MAIN_TARBALL_URL` | Updater `main` tarball | Overrides the `main` branch source tarball URL for `antigravity-hud update --main` (default `https://github.com/<repo>/archive/refs/heads/main.tar.gz`; supports `file:///...` and bypasses `agy plugin install`).<br>覆盖 `antigravity-hud update --main` 的源码压缩包地址（支持 `file:///...` 并跳过 `agy plugin install`）。 |
| `GITHUB_TOKEN` / `GH_TOKEN` | GitHub API auth | Optional Bearer token sent by `antigravity-hud update` to GitHub or the configured API host to raise rate limits (automatically stripped on cross-origin redirects).<br>可选 GitHub Bearer 令牌，用于提高 `antigravity-hud update` 的 API 速率限制（跨站重定向时自动剥离）。 |
| `AGY_HUD_FORCE_REBUILD` | Bootstrap rebuild | Set to `1` to force `bin/antigravity-hud` to re-hydrate (installed mode) or recompile `bin/.antigravity-hud-<os>-<arch>` (git-checkout mode).<br>设为 `1` 时强制重新水合或重新编译本机原生二进制。 |
| `AGY_HUD_DEV_MODE` | Bootstrap mode | Set to `1` to force developer git-checkout build mode (`bin/.antigravity-hud-<os>-<arch>`, never self-replacing `bin/antigravity-hud`).<br>设为 `1` 时强制启用开发者源码构建模式（不替换 `bin/antigravity-hud`）。 |
| `AGY_HUD_AUTO_INSTALL` | Zero-touch auto-install | Set to `1` to enable `installer.EnsureInstalled()` auto-wiring outside the installed plugin directory (by default, auto-install runs automatically only when invoked from `<PluginInstallDir>` and skips when `uninstalled.marker` is newer than `plugin.json`).<br>设为 `1` 时允许在插件安装目录之外触发 `installer.EnsureInstalled()` 自动安装（默认仅在 `<PluginInstallDir>` 内自动运行，并遵守 `uninstalled.marker`）。 |
| `AGY_HUD_BIN_LINK_DIR` | CLI `$PATH` symlink dir | Overrides the target directory for the managed `antigravity-hud` symlink created by auto-install/install (default: `~/.local/bin` when in `$PATH` or alongside `agy`, else first user-writable `$PATH` dir under `$HOME`; never overwrites an unrelated regular file).<br>覆盖自动安装/安装创建的 `antigravity-hud` 托管软链接目标目录（默认优先 `~/.local/bin` 或 `$HOME` 下首个可写 `$PATH` 目录，绝不覆盖非 HUD 普通文件）。 |
| `AGY_HUD_BG_HYDRATE` | Background hydration | Internal marker (`1`) set by `bin/antigravity-hud` when spawning detached non-blocking background hydration during an upgrade over an existing binary, so passive `render`/`hook` calls serve immediately with zero frame drops and atomically swap + broadcast `SIGWINCH` on completion.<br>内部标记（`1`）：覆盖升级已有二进制时由 `bin/antigravity-hud` 派生非阻塞后台水合子进程使用，保证被动 `render`/`hook` 零掉帧并在完成后原子替换与广播 `SIGWINCH`。 |
| `AGY_HUD_MODAL_CHILD` | Hot-delegated modal child | Internal marker (`1`) set by long-running `antigravity-hud wrap` when hot-delegating `Alt+h` Dashboard or `Alt+i` Image Viewer modals to an upgraded binary on disk; instructs the child modal to read piped stdin without re-enabling raw mode and size from stdout `TIOCGWINSZ` or `COLUMNS`/`LINES`.<br>内部标记（`1`）：长驻 `antigravity-hud wrap` 将 `Alt+h` 控制中心或 `Alt+i` 图片预览弹窗热委派给磁盘新版二进制时设置，指示子进程跳过对管道 stdin 启用 raw 模式并从 stdout `TIOCGWINSZ` 或 `COLUMNS`/`LINES` 获取终端尺寸。 |

---

## 2. Top-Level Settings (`Config`) / 顶层配置项

All 12 scalar/slice top-level keys (plus the 5 nested sections documented in Sections 3–7):  
全部 12 个顶层基础配置项（另有 5 个嵌套对象节详见第 3–7 节）：

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `preset` | `string` | `"standard"` | `"zen"` \| `"compact"` \| `"standard"` \| `"full"` *(legacy aliases: `"minimal"` → `"zen"`, `"essential"` → `"standard"`)*<br>High-level HUD density & widget bundle. 1-clicking `[◈ Std ▾]` cycles `compact` → `standard` → `full` (never accidentally entering `zen`).<br>HUD 整体密度预设。单击状态栏 `[◈ Std ▾]` 仅在 `compact` → `standard` → `full` 间循环，不会误入 `zen`。 |
| `language` | `string` | `"en"` | `"en"` \| `"zh-CN"` \| `"zh-TW"` \| `"ja"` \| `"ko"` \| `"ru"` \| `"fr"` \| `"de"` *(CLI alias: `lang`; accepts locale aliases like `zh`, `cn`, `tw`, `hk`, `jp`, `kr` — see below)*<br>**Applies ONLY to secondary menus** (inspector drawers, 4-Tab Dashboard `1: Current Agents` … `4: Global Settings`, and Dedicated HD TUI Image Preview Sub-Window). Primary inline HUD bar stays compact English/symbol.<br>**仅作用于二级菜单**（抽屉面板、4 标签控制中心 `1: 当前会话代理` … `4: 全局设置` 与独立高清 TUI 图片预览子窗）；主 HUD 状态栏保持紧凑英文与符号布局。 |
| `theme` | `string` | `"antigravity"` | `"antigravity"` \| `"grok-neon"` \| `"catppuccin"` \| `"tokyo-night"` \| `"nord"` \| `"gruvbox"` \| `"zen-mono"` \| `"light"` *(alias: `"default"` → `"antigravity"`)*<br>Built-in pure-foreground color palette with automatic TrueColor → 256 → ANSI-16 → `NO_COLOR` downsampling.<br>内置纯前景色主题方案，自动适配真彩 / 256 色 / ANSI-16 / 无色终端。 |
| `lineLayout` | `string` | `"expanded"` | `"expanded"` \| `"compact"`<br>`expanded` uses structured multi-row layout (`standard`: 2 rows + optional media row; `full`: 3 rows). `compact` condenses telemetry into 1 row (+ optional media row).<br>`expanded` 使用结构化多行布局；`compact` 将遥测信息压缩为单行（有图片附件时另起媒体行）。 |
| `lineWrap` | `string` | `"hybrid"` | `"fold"` \| `"shed"` \| `"hybrid"`<br>Narrow-terminal overflow strategy: `fold` wraps overflowing segments to new rows; `shed` drops lower-priority segments to stay compact; `hybrid` sheds decorative items first then folds if still needed.<br>窄终端溢出策略：`fold` 自动折行、`shed` 按优先级丢弃次要项、`hybrid` 先裁剪次要项再折行。 |
| `elementOrder` | `string[]` | 14 elements *(see below)* | Ordered list of canonical widget groups (`model`, `project`, `git`, `context`, `quota`, `speed`, `environment`, `tools`, `agents`, `todos`, `media`, `stash`, `ports`, `controls`; legacy `"usage"` → `"quota"`). CLI `config set` accepts comma-separated names.<br>HUD 组件渲染顺序数组（CLI 设置时用英文逗号分隔）。 |
| `separator` | `string` | `" │ "` | Any non-empty string placed between inline segments (`│` automatically converts to `|` in `ascii` icon mode).<br>组件之间的分隔符字符串（非空；`ascii` 模式下 `│` 自动转为 `|`）。 |
| `pathLevels` | `int` or `"full"` | `2` | `0..6` or `"full"` / `"all"` (mapped to `0`). `0` = full path with `~` home contraction; `1` = basename (or `repo/sub` inside workspace); `2..6` = keep trailing N full segments with fish-style single-grapheme parent abbreviation (`~/D/Project/antigravity-hud`).<br>路径显示层级：`0`/`"full"` 完整路径，`1` 仅目录名，`2..6` 保留末尾 N 级并对上层目录执行 fish 风格缩写。 |
| `iconMode` | `string` | `"unicode"` | `"unicode"` \| `"nerdfont"` \| `"ascii"`<br>Glyph compatibility set: universal Unicode symbols (default, works everywhere), Nerd Font PUA glyphs, or pure 7-bit ASCII.<br>图标字符集模式：通用 Unicode（默认）、Nerd Font 图标字体或纯 ASCII。 |
| `osc8Links` | `bool` | `false` | Enables OSC 8 hyperlinks (`file://`, `https://`, `cursor://`, `vscode://`, `zed://`) for `Cmd+Click` / `Ctrl+Click` IDE deep-links. Disabled by default to prevent accidental terminal link popups; auto-disabled under `NO_COLOR`, `wrap`, and `dock`.<br>是否开启 OSC 8 外部超链接（默认关闭以避免误触终端弹窗；在 `NO_COLOR`、`wrap` 和 `dock` 中自动关闭）。 |
| `osc8Actions` | `bool` | `false` | Enables `agy-hud://` OSC 8 action hyperlinks on inline pills. Disabled by default because pure-Go PTY `wrap` and `dock` handle bare single-click mouse events directly with zero OS popups.<br>是否开启 `agy-hud://` OSC 8 动作链接（默认关闭，纯 Go PTY `wrap` 与 `dock` 直接处理鼠标原生单击）。 |
| `preferredEditor` | `string` | `"auto"` | `"auto"` \| `"cursor"` \| `"vscode"` \| `"zed"` \| `"idea"` \| `"file"` *(alias: `"code"` → `"vscode"`)*<br>Target URI scheme used when opening files via `osc8Links` or IDE actions.<br>打开代码文件时的默认编辑器协议方案。 |
| `git` *(alias `gitStatus`)* | `object` | *see §3* | Passive git repository telemetry settings (`gitStatus` supported as `claude-hud` compatibility alias; `git` takes precedence if both appear).<br>Git 仓库遥测配置对象（兼容旧版 `gitStatus` 别名）。 |
| `display` | `object` | *see §4* | 38 per-widget visibility and formatting toggles.<br>38 项组件显示与格式开关。 |
| `thresholds` | `object` | *see §5* | 9 percentage, byte, and USD semantic alert thresholds.<br>9 项上下文、配额、媒体体积与费用告警阈值。 |
| `checkpoints` | `object` | *see §6* | 3 Git Shadow Checkpoint (`/undo`) retention and backup limits.<br>3 项 Git 影子检查点（`/undo`）配置。 |
| `colors` | `object` | `{}` *(see §7)* | 24 per-token color overrides layered on top of `theme`.<br>24 项可覆盖当前主题的自定义色彩令牌。 |

### Density Presets (`preset`) / 密度预设

| Preset / 预设 | Aliases / 别名 | Layout / 行数 | Key Highlights / 特性摘要 | Click Cycle / 单击循环 |
| :--- | :--- | :--- | :--- | :---: |
| `compact` | — | 1 row (`compact`) | Model (`compact`), project (`pathLevels=1`), git diff + ahead/behind, 6-cell context %, quota, cost. | `compact` → `standard` |
| `standard` *(default)* | `essential` | 2 rows (`expanded`) + optional media row | Balanced daily driver: smooth 8-cell bar (`both` % + tokens), compaction forecast, multi-window quota (`5h` + `week`) + timers + pace, speed/sparkline, tools, current-conversation agents/swarm, todos, pre-send pasted/staged media `[#1 name W×H 🔍 ×]`, checkpoints, stash, ports, `[◈ Std ▾]` & `[≡]`. | `standard` → `full` |
| `full` | — | 3 rows (`expanded`) | Everything enabled: full model + provider, session name, `pathLevels=3`, 10-cell bar, token breakdown (`In/Cache/Out`), quota progress bar + plan badge (`[Ultra]`/`[Pro]`), duration, config counts, sandbox, git stash count, `[🎨]` theme pill. | `full` → `compact` |
| `zen` | `minimal` | 1 row (`compact`) | Ultra-minimal focus mode: short model, dirty git branch, 6-cell context %, `[◈ Zen ▾]`. Explicitly selected via DrawerTheme, Dashboard Tab 4, or CLI. | Clicking `[◈ Zen ▾]` restores `standard` |

### Secondary-Menu Localization (`language`) / 二级菜单多语言

> [!IMPORTANT]
> **Scope Boundary / 生效范围说明:**  
> **`language` applies ONLY to secondary menus** — the 8 expandable inline inspector drawers (`Quota`, `Context`, `Git`, `Media`, `Agents`, `Tools`, `Checkpoints`, `Theme`), the fullscreen 4-Tab **Dashboard (`1: Current Agents` … `4: Global Settings`)**, and the **Dedicated HD TUI Image Preview Sub-Window**.  
> **The primary inline TUI HUD bar always remains in its compact English & symbol layout** so status-line width budgets, visual scannability, and cross-terminal alignment stay deterministic.
>
> **`language` 仅作用于二级菜单**——包括 8 个内联检查抽屉、全屏 4 标签 **控制中心（`1: 当前会话代理` … `4: 全局设置`）** 与 **独立高清 TUI 图片预览子窗**。**主 TUI HUD 状态栏始终保持紧凑英文与符号布局**，确保列宽紧凑、跨终端对齐稳定。

| Code / 代码 | Native Name / 语言名称 | Short Label / 短标签 | Accepted Aliases (case-insensitive, `_` → `-`, `.utf-8`/`.utf8` stripped) / 支持的别名 |
| :--- | :--- | :--- | :--- |
| `en` *(default)* | English | `EN` | `en`, `en-us`, `en-gb`, `english` *(CLI also accepts `default`)* |
| `zh-CN` | 简体中文 | `简中` | `zh`, `zh-cn`, `zh-hans`, `zh-hans-cn`, `cn`, `zh-sg`, `zh-hans-sg`, `chs` |
| `zh-TW` | 繁體中文 | `繁中` | `zh-tw`, `zh-hant`, `zh-hant-tw`, `tw`, `hk`, `zh-hk`, `zh-hant-hk`, `zh-mo`, `cht` |
| `ja` | 日本語 | `日本語` | `ja`, `jp`, `ja-jp`, `japanese` |
| `ko` | 한국어 | `한국어` | `ko`, `kr`, `ko-kr`, `korean` |
| `ru` | Русский | `Рус` | `ru`, `ru-ru`, `russian` |
| `fr` | Français | `FR` | `fr`, `fr-fr`, `fr-ca`, `french` |
| `de` | Deutsch | `DE` | `de`, `de-de`, `de-at`, `de-ch`, `german` |

**Quick Ways to Switch Language / 快速切换语言：**
- CLI: `antigravity-hud config set language zh-CN` *(or `antigravity-hud config set lang ja`)*
- Interactive Dashboard (`Alt+h` or `[≡]`): press **`g`** anywhere to cycle all 8 languages live, or click language pills in **Tab 4: Global Settings** (`4: 全局设置`) or the **Theme Drawer**.
- Environment variable: `AGY_HUD_LANG=zh-CN` or `AGY_HUD_LANGUAGE=zh-CN`.

### Built-In Themes (`theme`) / 内置纯前景色主题

All 8 built-in themes in `core.BuiltInThemes` use **pure foreground styling with zero UI background fills** (`pillBg: ""`, `hoverBg: ""`) so your terminal's native background and transparency stay spotless. Hovering any clickable pill, drawer button, or Dashboard control applies **bold + underline (`\x1b[1;4m`)** in `hoverFg` for instant visual clarity between clickable and non-clickable areas.

| Theme / 主题名 | Aesthetic / 视觉风格 | Best For / 适用场景 |
| :--- | :--- | :--- |
| `antigravity` *(default, alias `default`)* | Deep space sky-cyan, violet & emerald foregrounds | Default dark terminals (Ghostty, iTerm2, WezTerm, Kitty) |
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
- Duplicate or unknown identifiers are stripped automatically; if empty after filtering, defaults are restored.
- `controls` (`[◈ Std ▾]`, `[🎨]`, `[≡]`) is always appended if enabled even when omitted from a custom `elementOrder`.

---

## 3. Git Settings (`git` / `gitStatus`) / Git 遥测配置

All 10 fields under `"git"` (legacy alias `"gitStatus"` also accepted for `claude-hud` config compatibility):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `git.enabled` | `bool` | `true` | Enable passive `git --no-optional-locks` repository enrichment.<br>开启被动 Git 仓库状态采集（使用 `--no-optional-locks` 零锁冲突）。 |
| `git.showDirty` | `bool` | `true` | Show dirty marker (`*`) when uncommitted changes exist.<br>存在未提交改动时在分支后显示 `*` 脏状态标记。 |
| `git.showAheadBehind` | `bool` | `true` | Show upstream commit divergence (`↑N↓M`).<br>显示领先/落后上游分支的提交数（`↑N↓M`）。 |
| `git.showFileStats` | `bool` | `true` | Show working-tree line diff summary (`+added/-deleted`) and changed file count.<br>显示工作区行级增删统计（`+added/-deleted`）与变更文件数。 |
| `git.showStash` | `bool` | `false` | Show native `git stash` count badge (`{stash:N}`) on Stage 1 wide terminals (enabled in `full` preset).<br>在宽终端显示原生 `git stash` 数量（`full` 预设默认开启）。 |
| `git.showWorktree` | `bool` | `true` | Indicate linked Git worktrees when active.<br>在 Git Worktree 工作树中显示工作树标识。 |
| `git.showCheckpoints` | `bool` | `true` | Enable Git Shadow Checkpoint count & `[🛡 Undo]` integration inside the Git segment.<br>在 Git 区域联动显示影子检查点与 `[🛡 Undo]` 按钮。 |
| `git.useIcon` | `bool` | `true` | Prefix branch name with the active `iconMode` Git branch glyph (`🌿` / Powerline / `git:`).<br>在分支名前显示当前 `iconMode` 对应的 Git 图标。 |
| `git.timeoutMs` | `int` | `150` | `20..5000` (ms). Subprocess timeout for passive git status/diff commands.<br>Git 子进程查询超时毫秒数（范围 `20..5000`）。 |
| `git.cacheTtlSeconds` | `int` | `2` | `0..300` (seconds). Mtime-gated cache TTL for git telemetry (`0` = always refresh).<br>基于 mtime 的 Git 状态缓存 TTL 秒数（范围 `0..300`）。 |

---

## 4. Display Settings (`display`) / 显示与组件开关 (38 Fields)

All 38 fields under `"display"` (note: `antigravity-hud config set` accepts both `display.<key>` and shorthand `<key>`, e.g. `display.showCost` or `showCost`):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `display.showModel` | `bool` | `true` | Show active model badge (e.g. `✦ Gemini 4 Carbon`).<br>显示当前模型徽章。 |
| `display.modelFormat` | `string` | `"compact"` | `"full"` \| `"compact"` \| `"short"` — Verbosity of the model display name.<br>模型名称格式：完整（`full`）、紧凑（`compact`）或简写（`short`）。 |
| `display.showProvider` | `bool` | `false` | Prefix model badge with provider name (enabled in `full` preset).<br>在模型名称前显示供应商名称（`full` 预设默认开启）。 |
| `display.showEffort` | `bool` | `true` | Show reasoning effort level (e.g. `Med`, `High`).<br>显示当前模型推理强度级别。 |
| `display.showProject` | `bool` | `true` | Show active workspace/project directory path formatted by `pathLevels`.<br>显示当前工作区项目路径（受 `pathLevels` 控制）。 |
| `display.showSessionName` | `bool` | `false` | Show conversation title alongside project path (enabled in `full` preset).<br>在项目路径旁显示当前会话标题（`full` 预设默认开启）。 |
| `display.showLaunchDir` | `bool` | `true` | Fall back to launch/current working directory when workspace root is absent.<br>当缺少工作区根目录时显示启动目录路径。 |
| `display.showContextBar` | `bool` | `true` | Show visual context window progress meter bar.<br>显示上下文窗口可视化进度条。 |
| `display.barWidth` | `int` | `8` | `0..30` cells. `0` = responsive auto (`4..10` cells by terminal width); `>0` = fixed width (scaled down on narrow stages).<br>进度条宽度列数（`0..30`；`0` 表示按终端宽度自适应）。 |
| `display.barStyle` | `string` | `"smooth"` | `"smooth"` (`▏▎▍▌▋▊▉█`) \| `"block"` (`█░`) \| `"dot"` (`●·`) \| `"braille"` (`⣀⣄⣤⣦⣶⣷⣿`) \| `"ascii"` (`#-`)<br>Progress meter glyph style.<br>进度条字符样式。 |
| `display.contextValue` | `string` | `"both"` | `"percent"` \| `"tokens"` \| `"remaining"` \| `"both"` (`32% (335k/1.0M)`). Auto-simplifies `both` → `percent` on narrower terminals.<br>上下文数值显示格式：百分比、Token 数、剩余百分比或同时显示。 |
| `display.showTokenBreakdown` | `bool` | `false` | Show inline `In:…·Cache:…(%)·Out:…` breakdown on wide terminals (enabled in `full` preset).<br>在宽终端显示输入/缓存命中率/输出细分（`full` 预设默认开启）。 |
| `display.showCompactionForecast` | `bool` | `true` | Show estimated remaining turns before auto-compaction (`~14t` / `~14 turns`).<br>显示距离自动压缩（`/compact`）的预计剩余轮数。 |
| `display.showQuota` *(alias `showUsage`)* | `bool` | `true` | Show plan & model-group-aware multi-window quota (`5h` + `week`, e.g. `Gem 5h:92% week:84% · C/G ...`). Legacy JSON key `showUsage` is also accepted.<br>显示按套餐与模型组区分的多窗口配额（`5h` + `week`；兼容旧键 `showUsage`）。 |
| `display.quotaBarEnabled` *(alias `usageBarEnabled`)* | `bool` | `false` | Render a 5-cell progress bar beside the quota readout on wide terminals (enabled in `full` preset; legacy JSON key `usageBarEnabled` accepted).<br>在宽终端配额旁附加 5 列进度条（`full` 预设开启；兼容旧键 `usageBarEnabled`）。 |
| `display.showResetTimer` | `bool` | `true` | Show countdown timer until quota window reset (e.g. `(3h40m)`).<br>显示配额窗口重置倒计时。 |
| `display.showQuotaPace` | `bool` | `true` | Show quota burn pace indicator (`▲safe` / `▼fast`) computed from the active group's binding window.<br>显示配额消耗速率评估指示（`▲safe` / `▼fast`）。 |
| `display.showBankedResets` | `bool` | `true` | Show banked quota reset count (`+N↻`) when available.<br>显示可用储备重置次数（`+N↻`）。 |
| `display.showCost` | `bool` | `true` | Show session USD cost (hidden below `thresholds.costMinUsd`).<br>显示当前会话美元费用（低于 `thresholds.costMinUsd` 时隐藏）。 |
| `display.showSpeed` | `bool` | `true` | Show real-time output generation velocity (`tok/s`).<br>显示模型实时输出速率（`tok/s`）。 |
| `display.showSparkline` | `bool` | `true` | Show Braille turn-velocity sparkline (`⣀⣄⣤⣦⣶`) beside speed.<br>在速率旁显示盲文趋势微图（Sparkline）。 |
| `display.showDuration` | `bool` | `true` | Show elapsed session duration (`⏱ 12m40s`).<br>显示会话累计耗时。 |
| `display.showConfigCounts` | `bool` | `false` | Show loaded Antigravity customization counts (skills, hooks, MCP servers; enabled in `full` preset).<br>显示已加载的 Skills / Hooks / MCP 数量（`full` 预设开启）。 |
| `display.showSandbox` | `bool` | `false` | Show sandbox status badge (`🔒 Sandbox`) when active (enabled in `full` preset).<br>显示沙箱状态标识（`full` 预设开启）。 |
| `display.showCycleMode` | `bool` | `true` | Show `agy` cycle/approval mode badge (e.g. `auto`).<br>显示 `agy` 运行/审批模式标识。 |
| `display.showVimMode` | `bool` | `true` | Show Vim editing mode indicator (`NORMAL` / `INSERT`) when Vim mode is active.<br>开启 Vim 模式时显示当前编辑模式状态。 |
| `display.showTools` | `bool` | `true` | Show active & completed tool execution pill.<br>显示正在执行及已完成工具调用胶囊。 |
| `display.showAgents` | `bool` | `true` | Show active subagent count/status pill **strictly scoped to the current conversation** (global multi-session & running agent info lives in Dashboard Tab 4 `4: Global Settings`).<br>显示**仅限当前会话**的活跃子代理状态胶囊（跨工作区全局会话与代理运行信息位于控制中心 Tab 4 `4: 全局设置`）。 |
| `display.showSwarm` | `bool` | `true` | Show native `/swarm` worker roster & latest board sequence pill (`🐝 Swarm 4/5`) **strictly scoped to the current conversation** (brand-new windows never inherit foreign swarms; global sessions live in Tab 4 `4: Global Settings`).<br>显示**仅限当前会话**的原生 `/swarm` 集群状态与留言板序号胶囊（新建空窗口绝不串扰其他会话；全局多会话与代理位于 Tab 4 `4: 全局设置`）。 |
| `display.showTodos` | `bool` | `true` | Show active `update_steps` checklist progress pill (`▸ Step (2/5)`).<br>显示 `update_steps` 任务清单进度胶囊。 |
| `display.showMedia` | `bool` | `true` | Show **pre-submission** pasted (`Cmd+V`/`Ctrl+V`/`Alt+V`/drag) and staged image tray pills (`[#1 name W×H 🔍 ×]`, `[×All]`) before pressing `Enter` (clicking `[🔍]` or pressing `Alt+i` opens the Dedicated HD TUI Image Preview Sub-Window; remaining items auto-submit natively with your prompt on `Enter` and unpinned items clear once sent; already-submitted conversation history images are not offered for deletion).<br>显示按 `Enter` 提交前粘贴（`Cmd+V`/`Ctrl+V`/`Alt+V`/拖拽）与暂存的**待发送图片**托盘胶囊（含单一 `[🔍]` 高清图片预览子窗按钮与 `[×]` 删除；按 `Enter` 自动原生提交并清空，已提交的历史对话图片不提供删除）。 |
| `display.showClipboard` | `bool` | `false` | Opt-in pre-paste OS clipboard image guard pill (`📋 Clip 3024×1964 [🔍][⚡][×]`). Off by default to avoid unsolicited clipboard polling.<br>是否开启粘贴前系统剪贴板图片检测栏（默认 `false`，按需开启）。 |
| `display.showRecentScreenshots` | `bool` | `false` | Opt-in auto-detector pill for screenshots captured within the last 90 seconds (`📸 Shot [+Stage]`). Off by default.<br>是否开启 90 秒内新截图自动发现胶囊（默认 `false`，按需开启）。 |
| `display.showCheckpoints` | `bool` | `true` | Show Git Shadow Checkpoint `[🛡 Undo]` quick-rollback pill when checkpoints exist.<br>存在影子检查点时显示 `[🛡 Undo]` 快速回滚按钮。 |
| `display.showStash` | `bool` | `true` | Show parked prompt + media stash pill (`[📌 Pop]`) when stashes exist.<br>存在已暂存 Prompt 草稿时显示 `[📌 Pop]` 快捷按钮。 |
| `display.showPorts` | `bool` | `true` | Show listening localhost dev-server ports discovered in session output (`🌐 :5173`).<br>显示会话中发现的本地监听开发端口。 |
| `display.showPresetPill` | `bool` | `true` | Show clickable `[◈ Std ▾]` preset cycler pill (left-click cycles `compact` → `standard` → `full`; right-click opens Theme/Language drawer).<br>显示可点击预设切换按钮 `[◈ Std ▾]`（左键循环预设，右键打开主题/语言抽屉）。 |
| `display.showThemePill` | `bool` | `false` | Show dedicated clickable `[🎨]` theme cycler pill (auto-shown in `full` preset and `dock` mode).<br>显示独立 `[🎨]` 主题切换按钮（`full` 预设与 `dock` 模式下自动显示）。 |

---

## 5. Thresholds (`thresholds`) / 语义告警阈值 (9 Fields)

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

## 6. Checkpoints (`checkpoints`) / Git 影子检查点配置 (3 Fields)

All 3 fields under `"checkpoints"` controlling turn-by-turn off-branch Git Shadow Checkpoints (`/undo`):

| JSON Key / 配置键 | Type / 类型 | Default / 默认值 | Valid Values & Description (English / 简体中文) |
| :--- | :--- | :--- | :--- |
| `checkpoints.autoCheckpoint` | `bool` | `true` | Automatically capture a `<10ms` `git stash create` shadow snapshot (zero mutation to `HEAD`, `.git/index`, or `refs/stash`) on each `PreInvocation` turn.<br>是否在每轮 `PreInvocation` 自动创建无感 Git 影子检查点（不触碰 `HEAD`、暂存区与 `refs/stash`）。 |
| `checkpoints.maxCheckpoints` | `int` | `25` | `1..500`. Maximum rolling checkpoints retained per conversation.<br>每个会话保留的最大检查点滚动数量（范围 `1..500`）。 |
| `checkpoints.maxUntrackedFileBytes` | `int64` | `1048576` *(1 MiB)* | `> 0` bytes. Maximum size per untracked file backed up alongside a checkpoint.<br>随检查点备份的单个未跟踪文件最大字节数（默认 1 MiB）。 |

---

## 7. Colors (`colors`) / 自定义色彩令牌 (24 Fields)

Every field under `"colors"` defaults to `""` (inherit from the active `theme`).  
**Pure Foreground Design / 纯前景色设计:** All 8 built-in themes leave `pillBg` and `hoverBg` empty (`""`) for zero background fill rectangles—clickable elements show **bold + underline** in `hoverFg` on mouse hover. Setting `colors.pillBg` or `colors.hoverBg` explicitly opts into capsule background tinting on TrueColor terminals.

### Accepted Color Token Formats / 支持的色彩格式

- **Hex TrueColor / 十六进制真彩:** `"#RRGGBB"` or `"#RGB"` (e.g. `"#38BDF8"`, `"#0ff"`). Automatically downsampled on 256-color and ANSI-16 terminals.
- **256-Color Index / 256 色编号:** String `"0"`..`"255"` or raw JSON integer `0`..`255` (e.g. `214` or `"214"`).
- **ANSI-16 Named Tokens / ANSI-16 颜色名:** `"black"`, `"red"`, `"green"`, `"yellow"` (`"amber"`, `"orange"`), `"blue"`, `"magenta"` (`"purple"`), `"cyan"`, `"white"`, `"brightBlack"` (`"gray"`, `"grey"`), `"brightRed"`, `"brightGreen"`, `"brightYellow"`, `"brightBlue"`, `"brightMagenta"`, `"brightCyan"`, `"brightWhite"`, plus `"dim"`, or `""` / `"none"` / `"default"` to inherit from the active theme.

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
| `colors.pillBg` | `""` *(pure foreground — none)* | Optional pill background fill (leave `""` for pure-foreground zero-box aesthetic) / 可选胶囊背景填充色（默认空，纯前景色无背景框） |
| `colors.pillFg` | `""` *(inherits `#E2E8F0`)* | Default pill label foreground / 胶囊默认前景文字色 |
| `colors.hoverBg` | `""` *(pure foreground — none)* | Optional hover background fill (when empty, hover uses bold + underline + `hoverFg`) / 可选鼠标悬停背景色（为空时采用加粗+下划线+`hoverFg`） |
| `colors.hoverFg` | `""` *(inherits `#38BDF8`)* | Mouse-hover foreground highlight on clickable pills & buttons / 鼠标悬停在可点击按钮上的高亮前景色 |
| `colors.toolRunning` | `""` *(inherits `#38BDF8`)* | Currently running tool spinner & name / 运行中工具状态色 |
| `colors.toolDone` | `""` *(inherits `#34D399`)* | Completed tool counter (`✓N`) / 已完成工具计数色 |
| `colors.toolError` | `""` *(inherits `#F43F5E`)* | Failed tool indicator (`✗`) / 失败工具错误色 |
| `colors.agent` | `""` *(inherits `#A78BFA`)* | Current-conversation subagent & `/swarm` roster pill / 当前会话子代理与集群成员胶囊色 |
| `colors.media` | `""` *(inherits `#2DD4BF`)* | Pre-send pasted/staged image pills, clipboard guard & screenshots / 待发送粘贴与暂存图片、剪贴板与截图胶囊色 |
| `colors.stash` | `""` *(inherits `#F59E0B`)* | Prompt draft stash pill (`[📌 Pop]`) / 草稿暂存保险箱胶囊色 |

---

## 8. CLI Configuration Commands & JSON Examples / CLI 配置命令与 JSON 示例

### CLI Commands / 命令行管理

`antigravity-hud config` reads all merged layers, atomically saves mutations (`0600`) to your primary user config file (ignoring transient `AGY_HUD_PRESET`/`AGY_HUD_THEME`/`NO_COLOR` env vars so they never leak into saved JSON), and broadcasts `SIGWINCH` (`NotifyActiveSessions`) so running `agy` and `dock` sessions hot-apply `config set`, `config reset`, `preset`, and `theme` changes immediately without restarting `agy` or running `source ~/.zshrc`:  
`antigravity-hud config` 会读取所有合并层并以 `0600` 权限原子写入主用户配置文件（忽略临时环境变量避免污染保存文件），同时广播 `SIGWINCH`（`NotifyActiveSessions`），使运行中的 `agy` 与 `dock` 会话无需重启或 `source ~/.zshrc` 即可立即热生效：

```sh
# List all flattened dot-notation keys and active values (supports --json and --dir <path>)
antigravity-hud config list

# Print complete resolved JSON configuration
antigravity-hud config show

# Read a single key (case-, hyphen-, and underscore-insensitive; `lang` aliases `language`)
antigravity-hud config get language
antigravity-hud config get display.barStyle

# Update any key atomically (booleans accept true|1|yes|on|enable / false|0|no|off|disable)
antigravity-hud config set language zh-CN
antigravity-hud config set preset full
antigravity-hud config set theme tokyo-night
antigravity-hud config set iconMode nerdfont
antigravity-hud config set display.barStyle braille
antigravity-hud config set display.showClipboard true
antigravity-hud config set thresholds.contextCompactSoon 75
antigravity-hud config set colors.hoverFg "#00F5D4"

# Reset user configuration back to core.DefaultConfig()
antigravity-hud config reset

# Show primary save path (or --all for every merged layer in precedence order)
antigravity-hud config path
antigravity-hud config path --all

# Convenient top-level preset & theme shorthands
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [antigravity|grok-neon|catppuccin|tokyo-night|nord|gruvbox|zen-mono|light|next|list]
```

### Minimal `config.json` Example / 极简配置示例

Because partial JSON deep-merges cleanly over `DefaultConfig()`, you only need the fields you want to customize:

```json
{
  "preset": "standard",
  "theme": "tokyo-night",
  "language": "zh-CN",
  "iconMode": "unicode",
  "display": {
    "barStyle": "smooth",
    "showTokenBreakdown": true
  }
}
```

### Complete Copy-Pasteable `config.json` (All 96 Default Fields) / 完整全字段默认配置示例

Every single field in `internal/core/config.go` shown with its exact built-in default value (100% valid JSON ready to copy-paste):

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
    "showEffort": true,
    "showProject": true,
    "showSessionName": false,
    "showLaunchDir": true,
    "showContextBar": true,
    "barWidth": 8,
    "barStyle": "smooth",
    "contextValue": "both",
    "showTokenBreakdown": false,
    "showCompactionForecast": true,
    "showQuota": true,
    "quotaBarEnabled": false,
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
    "showThemePill": false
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
  }
}
```
