<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Google Antigravity CLI (`agy`)를 위한 상태 표시줄 HUD, PTY 마우스 래퍼, 터미널 내 이미지 뷰어 및 턴별 Git 섀도우 체크포인트 도구.

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-외부_의존성_0-00ADD8?style=flat-square&logo=go)](#간편-설치)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#플랫폼-및-터미널-지원)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#아키텍처)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · **한국어** · [Русский](README.ru.md) · [Français](README.fr.md) · [Deutsch](README.de.md)

[플랫폼 및 터미널](#플랫폼-및-터미널-지원) · [간편 설치](#간편-설치) · [업데이트](#업데이트-및-재시작-없는-즉시-반영) · [클린 제거](#클린-제거) · [사용 방법](#사용-방법) · [설정](#설정-안내) · [CLI 레퍼런스](#cli-레퍼런스)

</div>

---

`antigravity-hud`는 `agy`의 `statusLine` JSON과 로컬 `transcript.jsonl`, `/swarm`, Git 상태를 읽어 **Windows(네이티브 ConPTY + Win32 콘솔), macOS, Linux, WSL2** 환경에서 3 ms 미만의 지연으로 터미널 HUD를 렌더링합니다. Go 1.25+ 표준 라이브러리만으로 구현되어(서드파티 의존성 제로, CGO 제로, `net/http` 및 `crypto/tls` 비대화 제로) **사전 설치 프로그램이 전혀 필요 없으며**, 일반 실행 중 네트워크 요청을 보내지 않고 `render`와 `hook` 경로에서 항상 종료 코드 `0`을 반환해 `agy` 상태 표시줄 서킷 브레이커가 작동하지 않습니다.

Pure-Go PTY/ConPTY 래퍼(`antigravity-hud wrap`, 설치 시 `zsh`, `bash`, `fish`, Windows `PowerShell`에 `agy` 함수로 자동 연결)를 통해 `agy`를 실행하면 `tmux`나 OSC 8 링크 보안 팝업 없이도 완벽한 마우스 상호작용을 사용할 수 있습니다:

- HUD 캡슐에 마우스를 올리면 밑줄이 표시되고, 클릭하면 할당량·컨텍스트·Git·미디어·서브에이전트·도구·체크포인트·테마 인라인 드로어가 열립니다. **로컬 디렉터리 캡슐(`📁 ...`)을 클릭하면 파일 관리자(macOS Finder / Windows 및 WSL2 Explorer / Linux `xdg-open`)가 바로 열리며, 오른쪽 클릭 시 전체 경로가 복사됩니다**.
- 래퍼 내부에서 **마우스 드래그 선택 영역이 실시간으로 강조 표시되며 손을 떼면 시스템 클립보드에 자동 복사됩니다**(Windows & WSL2는 네이티브 Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell, macOS는 `pbcopy`, Linux는 `wl-copy`/`xclip`/`xsel`, `tmux` 및 GNU `screen` OSC 52 DCS 패스스루 지원). 더블 클릭으로 단어/경로/URL을 복사할 수 있고, 트랙패드·휠 스크롤은 터미널 기본 스크롤백으로 자연스럽게 넘어갑니다.
- DEC 2026(`?2026h`/`?2026l`) 동기화 프레임 병합으로 여러 줄 깜빡임을 방지하며, 컴파일된 캐시 AST를 통해 사용자 지정 `{변수}` 다중 행 레이아웃(`lines`)을 거의 제로 할당으로 처리합니다.
- 메인 바, `Agents` 드로어, 대시보드 Tab 1(`1: Current Agents`)에는 현재 대화의 서브에이전트와 `/swarm` 멤버만 표시되며, 전체 작업공간 세션과 전역 실행 에이전트는 Tab 4(`4: Global Settings`)에 모여 있습니다.
- 기본 `standard` 및 `full` 프리셋은 플랜 배지(`[Ultra]`/`[Pro]`)와 초록색 할당량 진행 바(`██▎░░`)를 표시하며, 활성 모델 그룹(Gemini는 `Gem`, Claude/GPT는 `C/G`)별로 `5h`·`week` 한도, 초기화 남은 시간, 소모 속도(`▲safe`/`▼fast`), 보유 리셋 횟수를 보여줍니다(`display.quotaDisplay`로 백분율을 순수 진행 바로 대체 가능).
- 시각 효과와 레이아웃을 자유롭게 맞춤 설정할 수 있습니다: **13가지 진행 바 스타일**(`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`), 너비(`0..40`) 및 다중 행 높이(`1..3`), **33종의 사용자 지정 이모지/아이콘(`icons.*`)**, `{변수}` 기반 다중 행 템플릿(`lines`) 지원.
- 붙여넣기(`Cmd+V`/`Ctrl+V`/`Alt+V`), 드래그 또는 스테이징된 전송 전 이미지는 `[#1 ui.png 1440×900 🔍 ×]` 배지로 표시됩니다. `Alt+i` 또는 `[🔍]`를 누르면 플로팅 이미지 미리보기 창(Kitty Graphics / iTerm2 OSC 1337 또는 24비트 하프블록 `▀`)이 열리며, 100%~400% 확대/축소, 이동, 필름스트립 전환, 고정(`p`), 전송 전 개별 삭제(`[×]`)가 가능합니다. `Enter`를 누르면 남은 이미지가 프롬프트와 함께 전송되고 고정되지 않은 항목이 비워집니다.
- 매 턴마다 브랜치에 영향을 주지 않는 Git 섀도우 체크포인트(`git stash create`, `HEAD`·`.git/index`·`refs/stash` 불변)를 생성해 `/undo`로 복원할 수 있으며, `/stash`로 프롬프트 초안과 스테이징된 이미지를 함께 보관·복원할 수 있습니다.
- 보조 메뉴(드로어, 대시보드, 이미지 뷰어)는 한국어를 포함한 8개 언어를 지원하며, 메인 상태 표시줄은 영어와 기호로 간결하게 유지됩니다.

## 미리보기

기본 `standard` 프리셋(2줄 상태 표시줄 + 선택적 전송 전 미디어 트레이 행):

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

4가지 프리셋을 제공합니다: `compact`(1줄), `standard`(기본 2줄), `full`(토큰 내역·플랜 배지·소요 시간·사용자 지정 카운트를 포함한 3줄), `zen`(최소 1줄 집중 바). `[◈ Std ▾]`를 클릭하면 `compact -> standard -> full` 순으로 순환하여 의도치 않게 `zen`으로 전환되는 것을 방지합니다.

플로팅 이미지 미리보기 창(`Alt+i`, `[🔍]` 또는 `antigravity-hud media view`):

```text
╭─ 🖼 이미지 미리보기 [1/2] · ui-mockup.png ───────────────────────────────── [✕ 닫기 Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ 이전] [다음 ▶] [+] [-] [맞춤] [📌 고정] [🗑 삭제 ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty Graphics / iTerm2 OSC 1337 / 24비트 ▀ 캔버스 ]                     │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- 확대/축소 · 0/f 맞춤 · 방향키/WASD 이동 · m HD/24b · p 고정 · x 삭제 · 1-9 전환 · Esc ─╯
```

## 플랫폼 및 터미널 지원

Go, Node, Python, `tmux`, WSL/Git Bash, 관리자 권한 없이 모든 데스크톱 OS에서 동일하게 동작합니다:

| 플랫폼 | 네이티브 PTY & 콘솔 엔진 | 셸 자동 훅 & PATH | 클립보드·스크린샷·파일 관리자 |
| :--- | :--- | :--- | :--- |
| **Windows 10/11** (`amd64`, `arm64`) | Pure-Go **ConPTY**(`CreatePseudoConsole`) + **Win32 콘솔** raw/VT 모드 & 120 ms 실시간 리사이즈 감지(`kernel32.dll` / `user32.dll`, CGO 0) | 제로 터치 **PowerShell 7 & Windows PowerShell 5.1** `agy` 훅 + `bin/antigravity-hud.cmd`(`PATHEXT`로 `antigravity-hud.exe` 자동 연결) + **비관리자 `antigravity-hud.cmd` PATH 심** | 네이티브 Win32 UTF-16 `CF_UNICODETEXT` + PowerShell 이미지 클립보드, `%USERPROFILE%\Pictures\Screenshots` / OneDrive 탐지, Explorer |
| **macOS** (`arm64`, `amd64`) | Pure-Go `/dev/ptmx` PTY, raw `termios`, `TIOCGWINSZ`, 실시간 `SIGWINCH` | 제로 터치 **`zsh`**, **`bash`**, **`fish`** `agy` 훅 + `~/.local/bin/antigravity-hud` 심볼릭 링크 | `pbcopy`/`pbpaste` + OSC 52, macOS 스크린샷 탐지, Finder |
| **Linux** (`amd64`, `arm64`) & **WSL2** | Pure-Go `/dev/ptmx` PTY, raw `termios`, `TIOCGWINSZ`, 실시간 `SIGWINCH` | 제로 터치 **`zsh`**, **`bash`**, **`fish`** `agy` 훅 + `~/.local/bin/antigravity-hud` 심볼릭 링크 | `wl-copy`/`wl-paste`, `xclip`, `xsel` + WSL2 자동 폴백(`clip.exe`/`powershell.exe`), XDG 스크린샷 탐지, `xdg-open` / WSL2 Explorer |

최신 터미널에서 TrueColor, SGR 마우스, DEC 2026 동기화 출력, 최적 이미지 프로토콜을 자동 선택합니다:

- **Kitty 그래픽 프로토콜(Retina HD):** Kitty, Ghostty, WezTerm, Konsole
- **iTerm2 인라인 이미지(OSC 1337):** iTerm2, WezTerm, Rio, Tabby
- **24비트 TrueColor 하프블록(`▀`) 및 범용 모드:** Windows Terminal, Alacritty, Warp, Foot, Hyper, macOS Terminal.app, VS Code, Cursor, Zed, JetBrains(`JediTerm`), VTE/GNOME Terminal, Contour, ConEmu/Cmder, `tmux`, GNU `screen`(OSC 52 DCS 패스스루 지원), Zellij

**Windows** — CMD나 `agy` 훅이 없는 셸에서는 `antigravity-hud wrap`으로 클릭을 활성화하세요. `AGY_HUD_ALTSCREEN=0`을 설정하면 대체 화면으로 자동 전환하지 않습니다. Mintty는 PATH에 `stty.exe`가 필요합니다.

## 간편 설치

**Windows(PowerShell / CMD / Git Bash), macOS, Linux, WSL2** 모두 사전 의존성이나 별도 설치 스크립트 없이 한 줄로 설치됩니다:

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

특정 태그나 브랜치를 고정하려면 뒤에 `/tree/<ref>`(예: `.../antigravity-hud/tree/v0.1.0`)를 붙이세요. `agy plugin install`을 다시 실행하면 제자리에서 업그레이드됩니다.

`agy plugin install` 후 `agy`를 실행하면 모든 설치와 업그레이드 동기화가 자동으로 완료됩니다:
- **크로스 플랫폼 부트스트랩 (`mcp_config.json`):** `agy` 시작 시 `/bin/sh` 의존성·도구·컨텍스트 토큰 오버헤드가 없는 stdio 부트스트래퍼(`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`)가 비차단 백그라운드 하이드레이션을 수행하므로 느리거나 오프라인 네트워크에서도 `agy` 시작이 지연되지 않습니다:
  - **macOS / Linux / WSL2 / Git Bash:** `bin/antigravity-hud`가 `checksums.txt`로 SHA-256 검증된 릴리스 바이너리를 내려받아(Go 1.25+가 있으면 로컬 `go build`, 없으면 최신 검증 릴리스로 폴백) 원자적으로 자체 교체하고 런타임에 불필요한 저장소 파일을 정리합니다.
  - **Windows (PowerShell & CMD):** 첫 실행 시 Windows `PATHEXT`가 `./bin/antigravity-hud`를 `bin/antigravity-hud.cmd`로 자동 연결하고 기본 `curl.exe`·`tar.exe`(PowerShell 폴백)로 SHA-256 검증 바이너리를 받아 `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe`에 저장합니다(`plugins\antigravity-hud` 밖에 두어 Windows 파일 잠금 충돌을 원천 차단합니다).
- **제로 터치 다중 셸 및 PATH 자동 연결 (`installer.EnsureInstalled()`):**
  - `~/.gemini/antigravity-cli/settings.json`(Windows는 `%USERPROFILE%\.gemini\antigravity-cli\settings.json`)에 `statusLine`을 원자적으로 기록(기존 설정 유지 및 `uninstall --restore`용 이전 명령 백업)하고 기본 `config.json`을 생성합니다(링크 팝업 방지를 위해 `osc8Links`·`osc8Actions`는 기본 비활성화).
  - Unix는 `~/.local/bin/antigravity-hud` 심볼릭 링크, Windows는 관리자 권한/개발자 모드 없이 동작하는 `antigravity-hud.cmd` PATH 심을 구성합니다.
  - **`zsh`**, **`bash`**, **`fish`**, **Windows `PowerShell`**(PS 7 & PS 5.1)에 동적 `agy` 래퍼 훅을 멱등적으로 추가합니다(`AGY_HUD_SKIP_SHELL_RC=1` 또는 `--shell-hook=false`로 비활성화 가능).
  - 완전히 처음 설치된 환경에서 첫 실행 시 아직 `statusLine`이 보이지 않으면 `/statusline on`을 입력하거나 `agy`를 한 번 다시 실행하세요. 새 터미널 탭을 열면 마우스 클릭 래퍼가 활성화됩니다.
- 사용자 지정 플래그(`--stack` 등)나 수동 복구가 필요하면 `antigravity-hud install [--stack] [--shell-hook=false]`를, 무네트워크 진단은 `antigravity-hud doctor`를 사용하세요.

소스에서 직접 설치:

```sh
# 로컬 Git 체크아웃 (./bin/antigravity-hud는 빌드를 bin/.antigravity-hud-<os>-<arch>에 캐시해 git status를 깨끗하게 유지)
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# 독립 실행형 Go 바이너리 (Go 1.25+, $GOPATH/bin에 설치)
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## 업데이트 및 재시작 없는 즉시 반영

`antigravity-hud update`(별칭: `upgrade`, `self-update`)로 GitHub에서 검증된 업데이트를 확인·설치할 수 있습니다:

```sh
antigravity-hud update --check              # 로컬 파일 변경 없이 최신 릴리스 확인
antigravity-hud update                      # 최신 검증된 GitHub Release로 업그레이드
antigravity-hud update --version v0.2.0     # 특정 릴리스 버전 지정 설치
antigravity-hud update --main               # main 브랜치 최신 코드로 직접 업데이트
```

모든 업데이트 및 설정 변경(`update`, `agy plugin install`, `config set`, `preset`, `theme`)은 `agy` 재시작이나 셸 프로필 재로드 없이 즉시 반영됩니다:
- 기존 바이너리 덮어쓰기 업그레이드 시 `AGY_HUD_BG_HYDRATE=1` 백그라운드 하이드레이션으로 동작해 실행 중인 `render`/`hook` 호출이 대기하거나 프레임을 놓치지 않습니다.
- 업데이트 및 설정 변경 시 활성 세션에 즉시 재그리기 신호(Unix `SIGWINCH`)를 보내며, 장기 실행 중인 `wrap`은 새 바이너리를 감지해 `agy-hud://` 클릭, `Alt+h` 대시보드, `Alt+i` 이미지 뷰어(`AGY_HUD_MODAL_CHILD=1`)를 중단 없이 새 바이너리로 위임합니다. `dock` 역시 `syscall.Exec`로 제자리 재실행됩니다.
- `net/http` 없이 `curl` → `wget` → `powershell.exe`/`pwsh` 폴백 체인으로 `checksums.txt` SHA-256을 검증하며 실패 시 자동 롤백합니다.

## 클린 제거

`antigravity-hud uninstall`(별칭: `clean-uninstall`, `purge`, `remove`)은 기본적으로 **클린 제거(완전 삭제)**를 수행해 모든 플러그인 파일, 훅, PATH 링크/심, OS 프로토콜 핸들러, 디스크에 기록된 플러그인 데이터를 자동 삭제하며, **플로그(플러그인 로그) 삭제 여부는 사용자에게 확인을 요청합니다**.

```sh
antigravity-hud uninstall                   # 대화형 클린 제거 (로그가 있으면 [y/N] 확인 프롬프트 표시)
antigravity-hud uninstall --keep-logs       # 클린 제거 수행 후 플러그인 로그(plugin_data/antigravity-hud/logs/)는 유지
antigravity-hud uninstall --delete-logs     # 확인 없이 플러그인 로그까지 포함해 완전 삭제
antigravity-hud uninstall --soft            # 기존 소프트 해제: 훅과 statusLine만 제거하고 플러그인과 데이터 유지
```

| 플래그 | 기본값 (클린 제거) | 설명 |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | 대화형 확인 `[y/N]` | 확인 없이 플러그인 로그(`plugin_data/antigravity-hud/logs/` 및 루트 `*.log`/`*.jsonl`) 삭제 |
| `--keep-logs` | — | 확인 없이 플러그인 로그 보존 |
| `-y`, `--yes` | `false` | 비대화형 확인(로그 포함 삭제 동의) |
| `--restore` | `true` (클린) / `false` (`--soft`) | 백업된 이전 `statusLine`이 있으면 `settings.json`에 자동 복원 |
| `--soft`, `--keep-data` | `false` | `statusLine`과 셸 훅만 해제하고 `plugins/antigravity-hud` 및 `plugin_data/antigravity-hud` 유지 |
| `--json` | `false` | 구조화된 JSON 정리 보고서(`CleanUninstallReport`) 출력 |

- **`agy` 내부 `/hud` 또는 `/plugins`로 제거:**
  - `/hud`에 제거를 요청하면 에이전트가 먼저 로그 삭제 여부를 확인한 뒤 `--keep-logs` 또는 `--delete-logs`로 실행합니다.
  - 기본 `/plugins` UI나 `agy plugin uninstall antigravity-hud`로 제거한 경우에도 다음 훅/상태바 확인 시 잔여 파일을 자동 클린업합니다(로그는 명시 삭제 전까지 유지).
- **자동 삭제 범위:**
  1. `agy plugin uninstall antigravity-hud` 호출 및 `~/.gemini/config/plugins/antigravity-hud`, 잔여 `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*` 폴더 삭제.
  2. 실행 중인 `dock-*.pid` 백그라운드 프로세스 중지 및 `settings.json` `statusLine` 제거/복원(다른 사용자 설정과 큰 정수 정밀도 보존).
  3. `zsh`, `bash`, `fish`, Windows PowerShell 7 / 5.1(OneDrive `Documents` 포함)의 관리 훅 제거 및 HUD 전용 빈 PowerShell/`fish` 프로필 파일·빈 디렉터리 삭제.
  4. `~/.local/bin/antigravity-hud`, 사용자 `PATH` 심볼릭 링크 및 Windows `.cmd` 심 삭제.
  5. OS `agy-hud://` 핸들러 등록 해제(macOS `lsregister -u`) 및 삭제(`.app`, Windows `HKCU` 레지스트리, Linux `.desktop`).
  6. `plugin_data/antigravity-hud/` 내 `config.json`, `bin/`, `cache/`, `state/`, `staged/`, `stashes/`, `checkpoints/`, `integrations/`, 각종 마커, 기존 `~/.gemini/antigravity-cli/hud/config.json`, 사용자 지정 `$AGY_HUD_CONFIG`, `brain/*/scratch/hud-staged`, `/tmp`·`%TEMP%` 임시 파일 삭제.
  7. Windows에서 실행 중인 `.exe`는 NTFS 동일 볼륨 이동(`%TEMP%`) 후 `plugin_data\antigravity-hud`를 동기 삭제하고, 종료 1초 뒤 분리된 백그라운드 `cmd.exe`로 임시 파일을 제거합니다(`.cmd` 심은 한 줄 `"..." %* & exit /b` 형식으로 배치 파일 누락 오류를 방지합니다).
- **안전 경계:** Antigravity CLI 자체 로그(`~/.gemini/antigravity-cli/log/`)와 대화 트랜스크립트/아티팩트(`transcript*.jsonl` 등)는 절대 수정하거나 삭제하지 않습니다.

## 사용 방법

| 실행 모드 | 실행 방법 | 용도 |
| :--- | :--- | :--- |
| `wrap` (기본) | `agy` (셸 훅 경유) 또는 `antigravity-hud wrap` | 호버 밑줄, 단일 클릭 드로어, 네이티브 스크롤백 양보, DEC 2026 프레임 병합을 지원하는 Pure-Go PTY 래퍼. |
| `media view` | `Alt+i`, `[🔍]` 또는 `antigravity-hud media view` | 플로팅 이미지 뷰어(Kitty / iTerm2 / 24비트 `▀`), 100%~400% 줌, 이동, 필름스트립, 고정 및 전송 전 삭제. |
| `dashboard` | `Alt+h`, `[≡]` 또는 `antigravity-hud dashboard` | 4탭 전체 화면 제어 센터: `1: 현재 에이전트`, `2: 컨텍스트 & 할당량`, `3: Git/미디어/스태시`, `4: 전역 설정`. |
| `dock` | `antigravity-hud dock` | `tmux`, WezTerm, Kitty, Zellij용 선택적 2줄 하단 도크 창. |
| `render` | `settings.json` `statusLine` 자동 실행 | 종료 코드 `0` 보장의 무상태 stdin→stdout ANSI 렌더러. |

키보드 단축키:

| 컨텍스트 | 키 | 동작 |
| :--- | :--- | :--- |
| `wrap` 내부 | `Alt+i` / `Alt+h` | 이미지 미리보기 창 열기 / 4탭 대시보드 전환 |
| 이미지 미리보기 | `+` `-` `0` `f` | 100%~400% 확대·축소 / 화면 맞춤 |
| 이미지 미리보기 | 방향키, `hjkl`, `wasd`, 휠 | 확대 시 팬 이동, 100% 시 이전/다음 이미지 |
| 이미지 미리보기 | `1`-`9`, `[` `]`, `Tab` | 필름스트립 이미지 전환 |
| 이미지 미리보기 | `m` / `p` / `x` / `Esc` | HD vs 24비트 전환 / 고정 / 전송 전 삭제 / 닫기 |
| 대시보드 | `1`-`4`, `Tab` / `j` `k` | 탭 전환 / 항목 이동 |
| 대시보드 | `p` / `t` / `g` / `u` / `q` | 프리셋 / 테마 / 언어 / 최신 체크포인트 복원 / 닫기 |

`agy` 내장 슬래시 스킬:
- `/hud`: 프리셋, 테마, 보조 메뉴 언어, 위젯 토글, 업데이트, 클린 제거, `doctor` 진단을 실행합니다.
- `/img`: 이미지 검사·최적화(`media optimize`, Retina 클립보드 스크린샷 `<= 1280px` 리사이즈), 텍스트를 유지한 채 클립보드 이미지 비우기, 첨부 미리보기를 제공합니다.
- `/undo`: 턴별 Git 섀도우 체크포인트 조회·비교·복원을 수행합니다(`checkpoint list`, `checkpoint diff <n>`, `checkpoint restore <n> [file...]`).
- `/stash`: 프롬프트 초안과 스테이징된 이미지를 함께 보관하고 복원합니다(`stash push "<msg>"`, `stash list`, `stash pop <id>``).

## 설정 안내

전체 **137개 설정 필드**, **45+ 레이아웃 `{변수}`**, **33개 사용자 지정 이모지(`icons.*`)**, **13종 진행 바 스타일**, 환경 변수 및 복사해 바로 쓸 수 있는 `config.json` 템플릿은 **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**에 문서화되어 있습니다.

설정은 4계층으로 병합됩니다(아래일수록 우선순위가 높음):
1. 내장 기본값 (`core.DefaultConfig()`)
2. 사용자 설정: `~/.gemini/config/plugin_data/antigravity-hud/config.json` (폴백: `~/.gemini/antigravity-cli/hud/config.json`)
3. 프로젝트 설정: `<workspace>/.agents/antigravity-hud.json` → `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` 및 환경 변수 (`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH` 등)

### 설정 섹션 개요

| 섹션 | 필드 수 | 주요 옵션 및 특징 | 상세 문서 |
| :--- | :---: | :--- | :--- |
| **최상위 (`Config`)** | 13 | `preset`(4종), `theme`(8종 순수 전경색 테마), `language`(8개 언어), `lineLayout`, `lineWrap`, `elementOrder`, `lines`(`{변수}` 템플릿), `separator`, `pathLevels`(`0..6`), `iconMode`, `osc8Links`/`osc8Actions`, `preferredEditor` | [§2 최상위 설정](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **자유 레이아웃 (`lines`)** | 45+ 변수 | 복합 변수(`{model}`, `{project}`, `{git}`, `{context}`, `{quota}` 등 14종) 및 개별 변수(`{model_name}`, `{effort}`, `{git_branch}`, `{context_bar}`, `{plan}`, `{quota_bar}`, `{quota_gem}`, `{cost}`, `{duration}` 등 31종) 자유 조합, 빈 절 자동 축소 | [§3 레이아웃 변수](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **표시 및 바 (`display`)** | 45 | 모든 위젯 토글(`showPlanTier`, `quotaBarEnabled`, `showToast`, `toastStyle`: `bubble`/`line`/`inline`/`off`, `showClipboard` 등), **13종 바 스타일**(`barStyle`), 크기(`barWidth` `0..40`, `barHeight` `1..3`), **할당량 바 모드**(`quotaDisplay`: `summary`/`bar`/`bar-only`/`bar-percent`/`percent`, `quotaBarWidth`, `quotaBarStyle`) | [§5 표시 설정](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **사용자 지정 이모지 (`icons`)** | 33 | 모든 이모지/아이콘 변경 또는 `"none"`으로 숨김 (`icons.context`/`brain`, `icons.quota`/`battery`, `icons.project`/`folder`, `icons.model`, `icons.git`, `icons.speed` 등) | [§9 아이콘](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`, `showDirty`, `showAheadBehind`, `showFileStats`, `showStash`, `showWorktree`, `showCheckpoints`, `useIcon`, `timeoutMs`, `cacheTtlSeconds` | [§4 Git 설정](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **임계값 및 체크포인트** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`, `quotaLowWarning`/`quotaLowCritical`, `mediaLargeBytes`, `costMinUsd`; `autoCheckpoint`, `maxCheckpoints`, `maxUntrackedFileBytes` | [§6 & §7 임계값](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **색상 (`colors`)** | 24 | 활성 테마 위에 임의의 시맨틱 색상 토큰 재정의 (`#RRGGBB`, 256색 인덱스 또는 ANSI-16 이름) | [§8 색상](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

```sh
antigravity-hud config list
antigravity-hud config set language ko                          # 보조 메뉴를 한국어로 변경
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram       # 13종 진행 바 스타일
antigravity-hud config set display.barWidth 12                  # 너비 0..40
antigravity-hud config set display.barHeight 2                  # 높이 1..3줄
antigravity-hud config set display.quotaDisplay bar             # 사용량 %를 진행 바로 대체
antigravity-hud config set icons.context "🧬"                   # 🧠 이모지 변경 ("none"으로 숨김)
antigravity-hud config set icons.quota "⚡"                     # 🔋 이모지 변경
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## CLI 레퍼런스

```text
antigravity-hud [render]                              stdin JSON으로 상태 표시줄 HUD 렌더링 (<3ms)
antigravity-hud wrap [agy args...]                    Pure-Go PTY 래퍼 안에서 agy 실행 (별칭: start, agy)
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                4탭 명령 센터 열기
antigravity-hud dock [spawn|toggle|--once]            선택적 2줄 멀티플렉서 도크 실행
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              프롬프트 초안 및 미디어 스태시 관리
antigravity-hud config [list|show|get|set|reset|path] 설정 조회 또는 수정
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                대화형 액션 URI 실행
antigravity-hud install [--stack] [--shell-hook=false]  사용자 지정 플래그 설치 또는 수동 복구 (첫 세션에서 자동 연결됨)
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   클린 제거 (모든 파일과 훅 자동 삭제, 로그 확인 프롬프트)
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                클린 제거 별칭 (purge)
antigravity-hud setup-links                           tmux, WezTerm 및 OS agy-hud:// 핸들러 생성
antigravity-hud doctor                                CLI, 설정, 바이너리 및 캐시 업데이트 상태 진단
antigravity-hud hook <event>                          hooks.json 라이프사이클 훅 핸들러
antigravity-hud mcp                                   mcp_config.json용 제로 도구 stdio 자동 부트스트랩 MCP 서버
antigravity-hud bench [--runs 50]                     렌더 지연 시간 측정
antigravity-hud version                               버전 출력
```

## 아키텍처

콜드 `render` 지연 시간은 p99 기준 약 `1.8-2.7 ms`(변경 없는 트랜스크립트 끝부분은 `< 0.05 ms`)이며, **외부 Go 의존성 0**, `CGO_ENABLED=0`, **`net/http`·`crypto/tls` 바이너리 비대화 0**, Windows용 Pure-Go ConPTY & Win32 Console API 및 Unix `/dev/ptmx`, 컴파일된 레이아웃 템플릿 AST 캐시(`sync.Map`), 런타임 네트워크 호출 0회를 달성했습니다. 전체 20개 Go 패키지 구조, PTY/ConPTY 및 DEC 2026 내부 동작, 제로 터치 자동 설치, 비차단 백그라운드 하이드레이션, 무재시작 핫 적용, `curl`/`wget`/`PowerShell`/`file://` 업데이터 롤백 메커니즘은 [ARCHITECTURE.md](ARCHITECTURE.md)에 상세히 설명되어 있습니다.

## 라이선스

[MIT](LICENSE) (c) 2026 redpeak5421.
