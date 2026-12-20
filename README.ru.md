<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Панель состояния (HUD), PTY-обёртка с поддержкой мыши, встроенный просмотрщик изображений и инструмент теневых контрольных точек Git для Google Antigravity CLI (`agy`).

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-0_внешних_зависимостей-00ADD8?style=flat-square&logo=go)](#установка)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#платформы-и-терминалы)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#архитектура)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · **Русский** · [Français](README.fr.md) · [Deutsch](README.de.md)

[Платформы и терминалы](#платформы-и-терминалы) · [Установка](#установка) · [Обновление](#обновление) · [Полное удаление](#полное-удаление) · [Использование](#использование) · [Конфигурация](#конфигурация) · [Справочник CLI](#справочник-cli)

</div>

---

`antigravity-hud` считывает JSON строки состояния (`statusLine`) из `agy`, локальный `transcript.jsonl`, данные `/swarm` и состояние Git, чтобы отрисовывать терминальный HUD менее чем за 3 мс в **Windows (нативный ConPTY + Win32 Console), macOS, Linux и WSL2**. Проект написан исключительно на стандартной библиотеке Go 1.25+ (ноль сторонних зависимостей, без CGO, без `net/http` и `crypto/tls`), **не требует никаких предварительных зависимостей**, не обращается к сети при штатной работе и всегда возвращает код `0` в режимах `render` и `hook`, чтобы автоматический предохранитель `agy` оставался неактивным.

При запуске через чистую Go PTY/ConPTY-обёртку (`antigravity-hud wrap`, автоматически добавляемую как функция `agy` в `zsh`, `bash`, `fish` и Windows `PowerShell`) вы получаете полноценное управление мышью без `tmux` и всплывающих предупреждений для OSC 8-ссылок:

- Кликабельные элементы HUD подчёркиваются при наведении курсора и открывают встроенные панели квот, контекста, Git, медиафайлов, субагентов, инструментов, контрольных точек и тем. **Клик по локальному пути проекта (`📁 ...`) сразу открывает папку в Finder (macOS), Проводнике (Windows и WSL2) или `xdg-open` (Linux) — правый клик копирует полный путь**.
- Внутри обёртки работает **плавное выделение текста перетаскиванием мыши с автокопированием в системный буфер обмена при отпускании** (нативный Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell в Windows и WSL2, `pbcopy` в macOS, `wl-copy`/`xclip`/`xsel` в Linux, а также OSC 52 с пробросом через `tmux` и GNU `screen`). Двойной клик копирует слово/путь/URL, а прокрутка колесом и трекпадом передаётся нативной истории терминала.
- Синхронизация вывода DEC 2026 (`?2026h`/`?2026l`) устраняет мерцание многострочной панели, а скомпилированный и кэшированный AST-шаблонизатор для `{переменных}` (`lines`) работает почти без аллокаций памяти.
- Основная строка, панель `Agents` и вкладка 1 панели управления (`1: Current Agents`) отображают только субагентов и участников `/swarm` текущего диалога; остальные сессии и глобальные агенты вынесены на вкладку 4 (`4: Global Settings`).
- Пресеты `standard` и `full` по умолчанию показывают тарифный бейдж (`[Ultra]`/`[Pro]`) и зелёный индикатор квот (`██▎░░`), разделяют активные группы моделей (`Gem` для Gemini, `C/G` для Claude и GPT) с окнами `5h` и `week`, таймерами сброса, темпом расхода (`▲safe`/`▼fast`) и запасом сбросов — при желании числовые значения можно заменить на чистые прогресс-бары (`display.quotaDisplay`).
- Гибкая настройка внешнего вида и компоновки: **13 стилей прогресс-баров** (`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`) с настройкой ширины (`0..40`) и высоты (`1..3` строки), **33 настраиваемых эмодзи/иконки (`icons.*`)** и свободные многострочные шаблоны с `{переменными}` (`lines`).
- Вставленные (`Cmd+V`/`Ctrl+V`/`Alt+V`), перетащенные или подготовленные изображения отображаются в лотке перед отправкой (`[#1 ui.png 1440×900 🔍 ×]`). Нажатие `Alt+i` или `[🔍]` открывает плавающее окно предпросмотра (Kitty Graphics, iTerm2 OSC 1337 или 24-битные полублоки `▀`) с масштабированием 100%–400%, панорамированием, лентой миниатюр, закреплением (`p`) и удалением перед отправкой (`[×]`). Нажатие `Enter` отправляет оставшиеся изображения с запросом и очищает незакреплённые вложения.
- Каждый ход создаёт вневеточную теневую контрольную точку Git (`git stash create`, не затрагивая `HEAD`, индекс или `refs/stash`) для `/undo`, а `/stash` позволяет откладывать черновик промпта вместе с изображениями.
- Вспомогательные меню (панели, центр управления, просмотрщик изображений) поддерживают 8 языков, включая русский, при этом основная строка состояния остаётся компактной (на английском и с символами).

## Предпросмотр

Стандартный пресет `standard` (две строки плюс опциональная строка вложений перед отправкой):

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

Доступны четыре пресета: `compact` (1 строка), `standard` (по умолчанию, 2 строки), `full` (3 строки с разбивкой токенов, бейджем тарифа, длительностью и статистикой) и `zen` (минималистичная 1 строка). Клик по `[◈ Std ▾]` переключает `compact -> standard -> full`, не сваливаясь случайно в `zen`.

Окно предпросмотра изображений (`Alt+i`, `[🔍]` или `antigravity-hud media view`):

```text
╭─ 🖼 Просмотр [1/2] · ui-mockup.png ──────────────────────────────────────── [✕ Закрыть Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ Пред] [След ▶] [+] [-] [Экран] [📌 Закр.] [🗑 Удал. ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty Graphics / iTerm2 OSC 1337 / 24-bit ▀ Холст ]                      │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- Зум · 0/f Экран · Стрелки/WASD Сдвиг · m HD/24b · p Закр. · x Удал. · 1-9 Выбор · Esc ─╯
```

## Платформы и терминалы

Одинаковые возможности на всех настольных ОС, оболочках и современных терминалах без установки Go, Node, Python, `tmux`, WSL/Git Bash или прав администратора:

| Платформа | Нативный движок PTY и консоли | Автохуки оболочек и PATH | Буфер обмена, скриншоты и файловый менеджер |
| :--- | :--- | :--- | :--- |
| **Windows 10/11** (`amd64`, `arm64`) | Чистый Go **ConPTY** (`CreatePseudoConsole`) + **Win32 Console** raw/VT и отслеживание изменения размера каждые 120 мс (`kernel32.dll` / `user32.dll`, без CGO) | Автоматический хук `agy` для **PowerShell 7 и Windows PowerShell 5.1** + загрузчик `bin/antigravity-hud.cmd` (через `PATHEXT` запускает `antigravity-hud.exe`) + **PATH-прокладка `antigravity-hud.cmd` без прав администратора** | Нативный Win32 UTF-16 `CF_UNICODETEXT` + PowerShell буфер изображений, поиск в `%USERPROFILE%\Pictures\Screenshots` / OneDrive, Explorer |
| **macOS** (`arm64`, `amd64`) | Чистый Go `/dev/ptmx` PTY, raw `termios`, `TIOCGWINSZ`, живой `SIGWINCH` | Автохуки **`zsh`**, **`bash`**, **`fish`** + симлинк `~/.local/bin/antigravity-hud` | `pbcopy`/`pbpaste` + OSC 52, скриншоты macOS, Finder |
| **Linux** (`amd64`, `arm64`) и **WSL2** | Чистый Go `/dev/ptmx` PTY, raw `termios`, `TIOCGWINSZ`, живой `SIGWINCH` | Автохуки **`zsh`**, **`bash`**, **`fish`** + симлинк `~/.local/bin/antigravity-hud` | `wl-copy`/`wl-paste`, `xclip`, `xsel` + автофоллбэк WSL2 (`clip.exe`/`powershell.exe`), XDG скриншоты, `xdg-open` / WSL2 Explorer |

Поддерживаются все современные терминалы (автоопределение TrueColor, SGR-мышь, DEC 2026 и выбор лучшего графического протокола):

- **Kitty Graphics Protocol (Retina HD):** Kitty, Ghostty, WezTerm, Konsole
- **iTerm2 Inline Images (OSC 1337):** iTerm2, WezTerm, Rio, Tabby
- **24-bit TrueColor полублоки (`▀`) и универсальный режим:** Windows Terminal, Alacritty, Warp, Foot, Hyper, macOS Terminal.app, VS Code, Cursor, Zed, JetBrains (`JediTerm`), VTE/GNOME Terminal, Contour, ConEmu/Cmder, `tmux`, GNU `screen` и Zellij

**Windows** — В CMD и оболочках без хука `agy` запустите `antigravity-hud wrap` для работы мышью. `AGY_HUD_ALTSCREEN=0` отключает автопереход на альтернативный экран. Для Mintty нужен `stty.exe` в PATH.

## Установка

Установка одной командой напрямую с GitHub в **Windows (PowerShell / CMD / Git Bash), macOS, Linux и WSL2** — без предварительных зависимостей и ручного запуска установщика:

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

Для фиксации тега или ветки добавьте `/tree/<ref>` (например `.../antigravity-hud/tree/v0.1.0`). Повторный запуск `agy plugin install` обновляет плагин на месте.

После `agy plugin install` просто запустите `agy` — установка и синхронизация выполнятся автоматически:
- **Кроссплатформенный автозапуск (`mcp_config.json`):** При старте `agy` запускает stdio-загрузчик без `/bin/sh`, инструментов и расхода токенов (`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`) с неблокирующей фоновой гидратацией, не замедляя старт `agy`:
  - **macOS, Linux, WSL2 и Git Bash:** `bin/antigravity-hud` скачивает проверенный по `checksums.txt` (SHA-256) бинарный релиз (при наличии Go 1.25+ возможна локальная сборка), атомарно заменяет себя и удаляет лишние файлы репозитория.
  - **Windows (PowerShell и CMD):** При первом холодном старте `PATHEXT` автоматически направляет `./bin/antigravity-hud` на `bin/antigravity-hud.cmd`, который скачивает через штатные `curl.exe` и `tar.exe` (с фоллбэком на PowerShell), проверяет SHA-256 и записывает бинарник в `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe` (вне папки `plugins\antigravity-hud`, чтобы избежать блокировок файлов при `install`/`uninstall`).
- **Автонастройка оболочек и PATH (`installer.EnsureInstalled()`):**
  - Атомарно прописывает `statusLine` в `~/.gemini/antigravity-cli/settings.json` (сохраняя остальные настройки и делая резервную копию прежней команды для `uninstall --restore`) и создаёт `config.json` (`osc8Links`/`osc8Actions` по умолчанию отключены).
  - Создаёт симлинк `~/.local/bin/antigravity-hud` в Unix или лёгкий `antigravity-hud.cmd` в Windows без прав администратора.
  - Идемпотентно добавляет функцию-обёртку `agy` в **`zsh`**, **`bash`**, **`fish`** и **Windows `PowerShell`** (`AGY_HUD_SKIP_SHELL_RC=1` или `--shell-hook=false` для отключения).
  - Если при самом первом запуске `settings.json` ещё не содержал `statusLine`, выполните `/statusline on` или перезапустите `agy`; откройте новую вкладку терминала для активации мыши в `wrap`.
- Для нестандартных флагов используйте `antigravity-hud install [--stack] [--shell-hook=false]`, а для офлайн-диагностики — `antigravity-hud doctor`.

Альтернативная установка из исходников:

```sh
# Из локального Git-клона (./bin/antigravity-hud кэширует сборку в bin/.antigravity-hud-<os>-<arch>, сохраняя git status чистым)
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# Автономный бинарник Go (Go 1.25+, устанавливается в $GOPATH/bin)
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## Обновление

Команда `antigravity-hud update` (алиасы: `upgrade`, `self-update`) проверяет и устанавливает проверенные обновления с GitHub:

```sh
antigravity-hud update --check              # проверить наличие обновлений без изменений на диске
antigravity-hud update                      # обновиться до последнего GitHub Release (SHA-256 + автооткат)
antigravity-hud update --version v0.2.0     # установить конкретную версию
antigravity-hud update --main               # обновиться напрямую из ветки main
```

Все обновления и изменения конфигурации (`update`, `agy plugin install`, `config set`, `preset`, `theme`) применяются горячим способом без перезапуска `agy` и перезагрузки оболочки: фоновая гидратация (`AGY_HUD_BG_HYDRATE=1`), оповещение открытых сессий (`SIGWINCH`), горячее делегирование модальных окон (`AGY_HUD_MODAL_CHILD=1`) из `wrap` и перезапуск `dock` на месте через `syscall.Exec`. Загрузчик работает без `net/http` через цепочку `curl` → `wget` → `powershell.exe`/`pwsh` с проверкой SHA-256 по `checksums.txt`.

## Полное удаление

`antigravity-hud uninstall` (алиасы: `clean-uninstall`, `purge`, `remove`) по умолчанию выполняет **чистое (полное) удаление** — автоматически удаляет сам плагин, все хуки, ссылки/прокладки в PATH, системные обработчики протокола и все файлы, созданные плагином на диске, но **спрашивает подтверждение перед удалением логов плагина**.

```sh
antigravity-hud uninstall                   # интерактивное полное удаление (запрос [y/N] для логов)
antigravity-hud uninstall --keep-logs       # полное удаление с сохранением логов (plugin_data/antigravity-hud/logs/)
antigravity-hud uninstall --delete-logs     # полное удаление вместе с логами плагина без запроса
antigravity-hud uninstall --soft            # мягкое отключение: убрать только хуки и statusLine, оставив файлы и данные
```

| Флаг | По умолчанию | Назначение |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | запрос `[y/N]` | Удалить логи плагина (`plugin_data/antigravity-hud/logs/` и корневые `*.log`/`*.jsonl`) без запроса |
| `--keep-logs` | — | Сохранить логи плагина без запроса |
| `-y`, `--yes` | `false` | Неинтерактивное подтверждение (включая удаление логов) |
| `--restore` | `true` / `false` (`--soft`) | Восстановить сохранённую ранее команду `statusLine` в `settings.json` |
| `--soft`, `--keep-data` | `false` | Отключить только `statusLine` и хуки оболочки, сохранив `plugins/` и `plugin_data/` |
| `--json` | `false` | Вывести структурированный отчёт об очистке (`CleanUninstallReport`) |

- **Удаление через `/hud` и `/plugins` внутри `agy`:**
  - При обращении к `/hud` агент сначала спросит, удалять ли логи, и затем запустит `--keep-logs` или `--delete-logs`.
  - При удалении через штатный интерфейс `/plugins` или `agy plugin uninstall antigravity-hud` остаточные файлы автоматически очищаются при следующей проверке (логи сохраняются до явного удаления).
- **Что удаляется автоматически:**
  1. Вызов `agy plugin uninstall antigravity-hud` и удаление `~/.gemini/config/plugins/antigravity-hud`, а также остаточных `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*`.
  2. Остановка фоновых процессов `dock-*.pid` и удаление/восстановление `statusLine` в `settings.json` (с точным сохранением остальных ключей и целых чисел).
  3. Удаление управляемых хуков `agy` из `zsh`, `bash`, `fish` и Windows PowerShell 7 / 5.1 (включая OneDrive `Documents`), а также удаление пустых профилей PowerShell/`fish`, созданных только для HUD.
  4. Удаление симлинков (`~/.local/bin/antigravity-hud`, каталоги в `PATH`) и `.cmd`-прокладок Windows.
  5. Снятие регистрации (`lsregister -u` на macOS) и удаление системных обработчиков `agy-hud://` (`.app`, ключи реестра `HKCU` в Windows, `.desktop` в Linux).
  6. Очистка `plugin_data/antigravity-hud/` (`config.json`, `bin/`, `cache/`, `state/`, `staged/`, `stashes/`, `checkpoints/`, `integrations/`, маркеры), старого `~/.gemini/antigravity-cli/hud/config.json`, пользовательского `$AGY_HUD_CONFIG`, `brain/*/scratch/hud-staged` и временных файлов в `/tmp` / `%TEMP%`.
  7. В Windows запущенный `antigravity-hud.exe` переименовывается внутри тома NTFS в `%TEMP%` для немедленного удаления `plugin_data\antigravity-hud`, а временный `.exe` удаляется фоновым `cmd.exe` через 1 с после выхода (однострочный `"..." %* & exit /b` исключает ошибки отсутствия `.cmd`).
- **Граница безопасности:** Логи самого Antigravity CLI (`~/.gemini/antigravity-cli/log/`) и истории/транскрипты диалогов (`transcript*.jsonl`) никогда не изменяются и не удаляются.

## Использование

| Режим | Запуск | Назначение |
| :--- | :--- | :--- |
| `wrap` (по умолч.) | `agy` (через хук) или `antigravity-hud wrap` | Pure-Go PTY-обёртка: подчёркивание при наведении, панели по клику, нативный скролл и DEC 2026. |
| `media view` | `Alt+i`, `[🔍]` или `antigravity-hud media view` | Плавающий просмотрщик (Kitty / iTerm2 / 24-bit `▀`): зум 100%–400%, сдвиг, лента, закрепление, удаление. |
| `dashboard` | `Alt+h`, `[≡]` или `antigravity-hud dashboard` | 4-вкладочный центр управления: `1: Агенты`, `2: Контекст и квота`, `3: Git, медиа и стеш`, `4: Общие настройки`. |
| `dock` | `antigravity-hud dock` | Опциональная 2-строчная нижняя панель для `tmux`, WezTerm, Kitty или Zellij. |
| `render` | Автоматически через `statusLine` | Быстрый рендерер stdin→stdout с гарантированным кодом выхода `0`. |

Горячие клавиши:

| Контекст | Клавиши | Действие |
| :--- | :--- | :--- |
| Внутри `wrap` | `Alt+i` / `Alt+h` | Открыть предпросмотр изображений / панель управления |
| Предпросмотр | `+` `-` `0` `f` | Масштаб 100%–400% / подогнать по окну |
| Предпросмотр | Стрелки, `hjkl`, `wasd`, колесо | Панорамирование при увеличении; пред./след. при 100% |
| Предпросмотр | `1`-`9`, `[` `]`, `Tab` | Выбор изображения в ленте |
| Предпросмотр | `m` / `p` / `x` / `Esc` | HD vs 24-bit / закрепить / удалить перед отправкой / закрыть |
| Панель управления | `1`-`4`, `Tab` / `j` `k` | Переключение вкладок / выбор элемента |
| Панель управления | `p` / `t` / `g` / `u` / `q` | Пресет / тема / язык меню / откат точки / закрыть |

Встроенные команды-навыки внутри `agy`:
- `/hud` — пресеты, темы, язык меню, переключатели виджетов, обновление, полное удаление и `doctor`.
- `/img` — инспекция, оптимизация (`media optimize`, сжатие Retina-снимков до `<= 1280px`), очистка изображений в буфере с сохранением текста и предпросмотр.
- `/undo` — просмотр, сравнение и откат теневых контрольных точек Git (`checkpoint list`, `checkpoint diff <n>`, `checkpoint restore <n> [file...]`).
- `/stash` — отложенное сохранение и извлечение черновика промпта вместе с изображениями (`stash push "<msg>"`, `stash list`, `stash pop <id>`).

## Конфигурация

Все **137 параметров**, **45+ `{переменных}` раскладки**, **33 настраиваемых эмодзи (`icons.*`)**, **13 стилей прогресс-баров**, переменные окружения и полный шаблон `config.json` описаны в **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**.

Настройки объединяются по четырём уровням (от низшего приоритета к высшему):
1. Встроенные значения по умолчанию (`core.DefaultConfig()`)
2. Пользовательская конфигурация: `~/.gemini/config/plugin_data/antigravity-hud/config.json` (запасной: `~/.gemini/antigravity-cli/hud/config.json`)
3. Конфигурация проекта: `<workspace>/.agents/antigravity-hud.json` → `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` и переменные окружения (`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH` и др.)

### Обзор разделов конфигурации

| Раздел | Поля | Основные возможности | Подробнее |
| :--- | :---: | :--- | :--- |
| **Верхний уровень (`Config`)** | 13 | `preset` (4 пресета), `theme` (8 тем), `language` (8 языков), `lineLayout`, `lineWrap`, `elementOrder`, `lines` (шаблоны `{переменных}`), `separator`, `pathLevels` (`0..6`), `iconMode`, `osc8Links`/`osc8Actions`, `preferredEditor` | [§2 Config](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **Свободная раскладка (`lines`)** | 45+ перем. | Комбинирование 14 составных (`{model}`, `{project}`, `{git}`, `{context}`, `{quota}`, ...) и 31 атомарной переменной (`{model_name}`, `{effort}`, `{git_branch}`, `{context_bar}`, `{plan}`, `{quota_bar}`, `{quota_gem}`, `{cost}`, `{duration}`, ...); пустые блоки сворачиваются | [§3 Переменные](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **Отображение (`display`)** | 45 | Переключатели всех виджетов (`showPlanTier`, `quotaBarEnabled`, `showToast`, `toastStyle`: `bubble`/`line`/`inline`/`off`, `showClipboard`, ...), **13 стилей индикаторов** (`barStyle`), размер (`barWidth` `0..40`, `barHeight` `1..3`) и **индикаторы квот** (`quotaDisplay`) | [§5 Display](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **Эмодзи и иконки (`icons`)** | 33 | Переопределение или скрытие (`"none"`) любых иконок (`icons.context`/`brain`, `icons.quota`/`battery`, `icons.project`/`folder`, `icons.model`, `icons.git`, `icons.speed` и др.) | [§9 Icons](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`, `showDirty`, `showAheadBehind`, `showFileStats`, `showStash`, `showWorktree`, `showCheckpoints`, `useIcon`, `timeoutMs`, `cacheTtlSeconds` | [§4 Git](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **Пороги и чекпоинты** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`, `quotaLowWarning`/`quotaLowCritical`, `mediaLargeBytes`, `costMinUsd`; `autoCheckpoint`, `maxCheckpoints`, `maxUntrackedFileBytes` | [§6 & §7](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **Цвета (`colors`)** | 24 | Переопределение любого семантического цвета (`#RRGGBB`, 256-цветный индекс или имя ANSI-16) | [§8 Colors](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

```sh
antigravity-hud config list
antigravity-hud config set language ru                          # переключить меню на русский язык
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram       # 13 стилей прогресс-бара
antigravity-hud config set display.barWidth 12                  # ширина 0..40
antigravity-hud config set display.barHeight 2                  # высота 1..3 строки
antigravity-hud config set display.quotaDisplay bar             # заменить % квоты на прогресс-бар
antigravity-hud config set icons.context "🧬"                   # заменить эмодзи 🧠 (или "none")
antigravity-hud config set icons.quota "⚡"                     # заменить эмодзи 🔋
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## Справочник CLI

```text
antigravity-hud [render]                              Отрисовка HUD из stdin JSON (<3ms)
antigravity-hud wrap [agy args...]                    Запуск agy внутри Pure-Go PTY-обёртки (алиасы: start, agy)
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                Открыть 4-вкладочную панель управления
antigravity-hud dock [spawn|toggle|--once]            Опциональная 2-строчная панель в мультиплексоре
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              Управление отложенными черновиками и медиа
antigravity-hud config [list|show|get|set|reset|path] Просмотр и изменение конфигурации
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                Выполнить действие по URI
antigravity-hud install [--stack] [--shell-hook=false]  Ручная установка с доп. флагами или восстановление
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   Полное удаление (с запросом для логов)
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                Алиас полного удаления (purge)
antigravity-hud setup-links                           Настройка tmux, WezTerm и обработчиков agy-hud://
antigravity-hud doctor                                Диагностика CLI, настроек, бинарника и кэша обновлений
antigravity-hud hook <event>                          Обработчик хуков жизненного цикла из hooks.json
antigravity-hud mcp                                   Автозагрузочный MCP-сервер stdio без инструментов (mcp_config.json)
antigravity-hud bench [--runs 50]                     Замер задержки рендера
antigravity-hud version                               Показать версию
```

## Архитектура

Холодный `render` укладывается примерно в `1.8-2.7 ms` p99 (`< 0.05 ms` при неизменном хвосте транскрипта) при **нуле внешних зависимостей Go**, `CGO_ENABLED=0`, **отсутствии `net/http`/`crypto/tls`**, чистом Go ConPTY и Win32 Console API в Windows наряду с `/dev/ptmx` в Unix, скомпилированном кэше AST шаблонов (`sync.Map`) и полном отсутствии сетевых запросов в рантайме. Описание всех 20 пакетов Go, деталей PTY/ConPTY, DEC 2026, автоустановки и механизма обновления с откатом приведено в [ARCHITECTURE.md](ARCHITECTURE.md).

## Лицензия

[MIT](LICENSE) (c) 2026 redpeak5421.
