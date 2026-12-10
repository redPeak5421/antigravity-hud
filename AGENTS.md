# Project Conventions / 项目规范

[English](#english) · [简体中文](#简体中文)

---

## English

### Versioning Convention

This repository uses a three-part non-negative integer version format `x.y.z` (with matching Git release tags `vx.y.z`), without leading zeros:

- **`x` (Major)**: Incremented (`x + 1`) for major architectural upgrades, breaking changes, or milestone major releases.
- **`y` (Feature)**: Incremented (`y + 1`) when adding new features or capabilities.
- **`z` (Fix & Optimization)**: Incremented (`z + 1`) for bug fixes, performance optimizations, refactors, documentation/DX improvements, or polish.

#### Core Rules (Independent Counters)

> **Important**: Unlike traditional SemVer, **`y` incrementing MUST NOT reset `z` to `0`**. The three counters operate independently:

1. **Changes to `y` do not affect `z`**: When adding features increments `y`, keep `z` unchanged (never reset `z` to `0`).
2. **Changes to `z` do not affect `y`**: When fixes or optimizations increment `z`, keep `y` unchanged.
3. **Mixed releases increment independently**: If a single release includes both new features and bug fixes/optimizations, increment both `y` and `z` independently (feature-only increments `y`; fix/optimization-only increments `z`).
4. **Reset `y` and `z` to `0` ONLY when `x` changes**: When major version `x` increments, both `y` and `z` reset to `0`.

#### Version Progression Examples

| Current | Change Type | Target | Invalid (Forbidden) |
| :--- | :--- | :--- | :--- |
| `0.1.0` | Bug fix / optimization | `0.1.1` | — |
| `0.1.1` | Bug fix / optimization | `0.1.2` | — |
| `0.1.2` | New feature | `0.2.2` | `0.2.0` (must not reset `z` when `y` changes) |
| `0.2.2` | Bug fix / optimization | `0.2.3` | — |
| `0.2.3` | New feature + fix / optimization | `0.3.4` | `0.3.0` (must not reset `z`) |
| `0.3.4` | Major upgrade | `1.0.0` | `1.3.4` (`y` and `z` must reset to `0` when `x` changes) |

#### Version Sync Checklist

Whenever updating the version or cutting a release, keep all of the following synchronized:

1. `plugin.json`: `"version": "x.y.z"` (single source of truth; strictly validated by CI and `.github/workflows/release.yml`)
2. `internal/core/core.go`: `Version = "x.y.z"` (default compiled version when built without `-ldflags`)
3. `bin/antigravity-hud` and `bin/antigravity-hud.cmd`: fallback version `V="x.y.z"` / `set "V=x.y.z"` (used only when `plugin.json` is unavailable)
4. `internal/updater/updater.go`: fallback version literal `"x.y.z"` (ultimate fallback when manifest and binary version are empty)
5. Git Release Tag: `vx.y.z` (must exactly match `"version"` in `plugin.json`)

> Compatibility note: Every valid progression is strictly monotonically increasing under `(x, y, z)` numeric lexicographic order (e.g. `0.1.2 < 0.2.2 < 0.2.3 < 0.3.4 < 1.0.0`), remaining 100% compatible with `internal/updater` comparisons and GitHub Release checks.

### Documentation Language

README documentation is maintained as separate synced files matching all 8 supported plugin languages (`core.BuiltInLanguages`: `README.md`, `README.zh-CN.md`, `README.zh-TW.md`, `README.ja.md`, `README.ko.md`, `README.ru.md`, `README.fr.md`, `README.de.md`); project-level technical docs (`ARCHITECTURE.md`, `docs/CONFIGURATION.md`, `AGENTS.md`) remain bilingual in **English** and **简体中文**.

---

## 简体中文

### 版本号规范

本项目版本号统一遵循三段式非负整数格式 `x.y.z`（对应的 Git Release Tag 为 `vx.y.z`），不使用前导零：

- **`x`（大版本号 / Major）**：重大架构升级、不兼容变更或里程碑大版本发布时递增（`x + 1`）。
- **`y`（功能新增 / Feature）**：新增功能、特性或能力时递增（`y + 1`）。
- **`z`（Bug 修复与优化 / Fix & Optimization）**：修复 Bug、性能优化、重构、文档或体验改进时递增（`z + 1`）。

#### 核心规则（互不干扰原则）

> **重要**：本项目**不采用**传统 SemVer 中「`y` 递增时将 `z` 归零」的做法，三个数字互不干扰：

1. **`y` 的变化不影响 `z`**：新增功能导致 `y` 递增时，**禁止将 `z` 归零**，`z` 保持原值不变。
2. **`z` 的变化不影响 `y`**：Bug 修复或优化导致 `z` 递增时，`y` 保持不变。
3. **混合变更各自独立递增**：若单次发布同时包含功能新增与 Bug 修复/优化，`y` 与 `z` 各自独立加 1（纯功能新增只增 `y`，纯 Bug 修复/优化只增 `z`）。
4. **只有 `x` 变化时，`y` 和 `z` 才归 `0`**：大版本号 `x` 递增时，`y` 和 `z` 同时重置为 `0`。

#### 版本演进示例

| 当前版本 | 变更类型 | 目标版本 | 错误示例（禁止） |
| :--- | :--- | :--- | :--- |
| `0.1.0` | Bug 修复 / 优化 | `0.1.1` | — |
| `0.1.1` | 再次 Bug 修复 / 优化 | `0.1.2` | — |
| `0.1.2` | 功能新增 | `0.2.2` | `0.2.0`（禁止在 `y` 变化时将 `z` 归零） |
| `0.2.2` | Bug 修复 / 优化 | `0.2.3` | — |
| `0.2.3` | 功能新增 + Bug 修复 / 优化 | `0.3.4` | `0.3.0`（禁止将 `z` 归零） |
| `0.3.4` | 大版本升级 | `1.0.0` | `1.3.4`（`x` 变化时 `y`、`z` 必须归零） |

#### 版本同步清单

每次变更版本号或发布新版本时，须确保以下位置保持一致：

1. `plugin.json`：`"version": "x.y.z"`（版本唯一真源；CI 与 `.github/workflows/release.yml` 强制校验）
2. `internal/core/core.go`：`Version = "x.y.z"`（无 `-ldflags` 构建时的默认版本号）
3. `bin/antigravity-hud` 与 `bin/antigravity-hud.cmd`：缺少 `plugin.json` 时的回退版本号 `V="x.y.z"` / `set "V=x.y.z"`
4. `internal/updater/updater.go`：兜底回退版本号 `"x.y.z"`（仅在 manifest 与二进制版本均为空时生效）
5. Git Release Tag：`vx.y.z`（必须与 `plugin.json` 中的 `"version"` 完全匹配）

> 兼容说明：合法版本序列在 `(x, y, z)` 数值字典序下严格单调递增（如 `0.1.2 < 0.2.2 < 0.2.3 < 0.3.4 < 1.0.0`），与 `internal/updater` 的版本比较及 GitHub Release 校验完全兼容。

### 文档语言规范

README 文档按插件内置支持的全部 8 种语言（`core.BuiltInLanguages`）独立拆分为多语言同步文件（`README.md`、`README.zh-CN.md`、`README.zh-TW.md`、`README.ja.md`、`README.ko.md`、`README.ru.md`、`README.fr.md`、`README.de.md`）；其余项目级技术文档（`ARCHITECTURE.md`、`docs/CONFIGURATION.md`、`AGENTS.md`）保持**英文**与**简体中文**双语同步。
