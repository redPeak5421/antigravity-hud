<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Statusleisten-HUD, PTY-Maus-Wrapper, terminalinterner Bildbetrachter und Runden-Git-Schattenprüfpunkte für Google Antigravity CLI (`agy`).

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-0_externe_Deps-00ADD8?style=flat-square&logo=go)](#installation)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#plattformen-und-terminals)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#architektur)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Русский](README.ru.md) · [Français](README.fr.md) · **Deutsch**

[Plattformen und Terminals](#plattformen-und-terminals) · [Installation](#installation) · [Aktualisierung](#aktualisierung) · [Saubere Deinstallation](#saubere-deinstallation) · [Nutzung](#nutzung) · [Konfiguration](#konfiguration) · [CLI-Referenz](#cli-referenz)

</div>

---

`antigravity-hud` liest das `statusLine`-JSON von `agy` sowie lokale `transcript.jsonl`-, `/swarm`- und Git-Daten, um auf **Windows (natives ConPTY + Win32-Konsole), macOS, Linux und WSL2** in unter 3 ms ein Terminal-HUD darzustellen. Es nutzt ausschließlich die Go-1.25+-Standardbibliothek (keine Drittanbieter-Pakete, kein CGO, kein `net/http` oder `crypto/tls`), benötigt **keinerlei Vorbedingungen**, führt im Normalbetrieb null Netzwerkaufrufe aus und beendet sich in `render`- und `hook`-Pfaden immer mit Exit-Code `0`, damit der `agy`-Statusleisten-Schutzschalter inaktiv bleibt.

Beim Start über den reinen Go-PTY-Wrapper (`antigravity-hud wrap`, automatisch als `agy`-Funktion in `zsh`, `bash`, `fish` und Windows `PowerShell` eingerichtet) steht erstklassige Mausbedienung ohne `tmux` oder OSC-8-Link-Warnfenster bereit:

- Anklickbare HUD-Elemente werden beim Überfahren unterstrichen und öffnen Inline-Panels für Kontingente, Kontext, Git, Medien, Subagenten, Werkzeuge, Prüfpunkte und Designs. **Ein Klick auf das lokale Projektverzeichnis (`📁 ...`) öffnet den Ordner direkt im Finder (macOS), Explorer (Windows & WSL2) oder über `xdg-open` (Linux) — ein Rechtsklick kopiert den vollständigen Pfad**.
- Im PTY-Wrapper funktioniert das **Ziehen mit der Maus zur Textauswahl mit Live-Hervorhebung und automatischem Kopieren beim Loslassen** reibungslos (natives Win32-UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell unter Windows/WSL2, `pbcopy` unter macOS, `wl-copy`/`xclip`/`xsel` unter Linux sowie OSC 52 mit `tmux`- und GNU-`screen`-Durchleitung). Doppelklick kopiert Wörter/Pfade/URLs, und Mausrad-/Trackpad-Scrollen wird an das native Terminal-Scrollback weitergegeben.
- DEC 2026 (`?2026h`/`?2026l`) verhindert mehrzeiliges Flackern, während kompilierte, zwischengespeicherte Template-ASTs benutzerdefinierte `{Variablen}`-Layouts (`lines`) nahezu ohne Speicherallokationen rendern.
- Die Hauptleiste, das `Agents`-Panel und Dashboard-Tab 1 (`1: Current Agents`) zeigen nur Subagenten und `/swarm`-Worker der aktuellen Unterhaltung; übergreifende Sitzungen liegen in Tab 4 (`4: Global Settings`).
- Kontingente zeigen in `standard` und `full` standardmäßig Tarifabzeichen (`[Ultra]`/`[Pro]`) und einen grünen Balken (`██▎░░`), getrennt nach Modellgruppen (`Gem` für Gemini, `C/G` für Claude & GPT) mit `5h`- und `week`-Fenstern, Reset-Timern, Verbrauchstempo (`▲safe`/`▼fast`) und angesparten Resets — Prozentwerte lassen sich über `display.quotaDisplay` durch reine Fortschrittsbalken ersetzen.
- Vollständig anpassbare Optik & Layouts: **13 Fortschrittsbalken-Stile** (`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`) mit einstellbarer Breite (`0..40`) und Höhe (`1..3` Zeilen), **33 anpassbare Emojis/Icons (`icons.*`)** und flexible `{Variablen}`-Layouts (`lines`).
- Eingefügte (`Cmd+V`/`Ctrl+V`/`Alt+V`), hineingezogene oder vorgemerkte Bilder erscheinen vor dem Senden (`[#1 ui.png 1440×900 🔍 ×]`). Mit `Alt+i` oder `[🔍]` öffnet sich die schwebende Bildvorschau (Kitty Graphics, iTerm2 OSC 1337 oder 24-Bit-Halbblock `▀`) mit 100 %–400 % Zoom, Verschieben, Filmstreifen, Anheften (`p`) und Löschen vor dem Versand (`[×]`). `Enter` sendet die übrigen Bilder mit dem Prompt und leert nicht angeheftete Einträge.
- Jeder Zug legt einen zweigfreien Git-Schattenprüfpunkt (`git stash create`, ohne `HEAD`, Index oder `refs/stash` anzufassen) für `/undo` an, und `/stash` parkt Prompt-Entwürfe samt Bildern.
- Sekundäre Menüs (Panels, Steuerzentrale, Bildbetrachter) unterstützen 8 Sprachen einschließlich Deutsch, während die primäre HUD-Leiste kompakt in Englisch und Symbolen bleibt.

## Vorschau

Standard-Preset `standard` (zwei Zeilen plus optionale Medienleiste vor dem Versand):

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

Vier Presets stehen bereit: `compact` (1 Zeile), `standard` (Standard, 2 Zeilen), `full` (3 Zeilen inkl. Token-Aufschlüsselung, Tarifabzeichen, Dauer und Zählern) sowie `zen` (minimale 1-Zeilen-Fokusleiste). Ein Klick auf `[◈ Std ▾]` wechselt zwischen `compact -> standard -> full`, ohne versehentlich in `zen` zu fallen.

Schwebende Bildvorschau (`Alt+i`, `[🔍]` oder `antigravity-hud media view`):

```text
╭─ 🖼 Bildvorschau [1/2] · ui-mockup.png ─────────────────────────────────── [✕ Schließen Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ Zurück] [Weiter ▶] [+] [-] [Einp.] [📌 Anheft.] [🗑 Löschen ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty Graphics / iTerm2 OSC 1337 / 24-Bit-▀-Leinwand ]                  │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- Zoom · 0/f Einpassen · Pfeile/WASD Schwenken · m HD/24b · p Anheften · x Löschen · 1-9 · Esc ─╯
```

## Plattformen und Terminals

Identische Funktionen auf jedem Desktop-Betriebssystem, jeder Shell und jedem modernen Terminal ohne externe Voraussetzungen (kein Go, kein `tmux`, kein WSL/Git Bash unter Windows und keine Admin-Rechte nötig):

| Plattform | Native PTY- & Konsolen-Engine | Auto-Shell-Hooks & PATH | Zwischenablage, Screenshots & Dateimanager |
| :--- | :--- | :--- | :--- |
| **Windows 10/11** (`amd64`, `arm64`) | Reines Go **ConPTY** (`CreatePseudoConsole`) + **Win32-Konsole** Raw/VT & 120-ms-Resize-Watcher (`kernel32.dll` / `user32.dll`, null CGO) | **PowerShell 7 & Windows PowerShell 5.1** `agy`-Hook + `bin/antigravity-hud.cmd` (löst über `PATHEXT` zu `antigravity-hud.exe` auf) + **Admin-freier `antigravity-hud.cmd`-PATH-Shim** | Natives Win32-UTF-16 `CF_UNICODETEXT` + PowerShell-Bildablage, `%USERPROFILE%\Pictures\Screenshots` / OneDrive, Explorer |
| **macOS** (`arm64`, `amd64`) | Reines Go `/dev/ptmx`-PTY, Raw-`termios`, `TIOCGWINSZ`, Live-`SIGWINCH` | **`zsh`**, **`bash`**, **`fish`** `agy`-Hooks + Symlink `~/.local/bin/antigravity-hud` | `pbcopy`/`pbpaste` + OSC 52, macOS-Screenshots, Finder |
| **Linux** (`amd64`, `arm64`) & **WSL2** | Reines Go `/dev/ptmx`-PTY, Raw-`termios`, `TIOCGWINSZ`, Live-`SIGWINCH` | **`zsh`**, **`bash`**, **`fish`** `agy`-Hooks + Symlink `~/.local/bin/antigravity-hud` | `wl-copy`/`wl-paste`, `xclip`, `xsel` + WSL2-Fallback (`clip.exe`/`powershell.exe`), XDG-Screenshots, `xdg-open` / WSL2-Explorer |

Unterstützte moderne Terminals (automatische TrueColor-Erkennung, SGR-Maus, DEC 2026 und optimales Bildprotokoll):

- **Kitty Graphics Protocol (Retina HD):** Kitty, Ghostty, WezTerm, Konsole
- **iTerm2 Inline Images (OSC 1337):** iTerm2, WezTerm, Rio, Tabby
- **24-Bit-TrueColor-Halbblock (`▀`) & Universalmodus:** Windows Terminal, Alacritty, Warp, Foot, Hyper, macOS Terminal.app, VS Code, Cursor, Zed, JetBrains (`JediTerm`), VTE/GNOME Terminal, Contour, ConEmu/Cmder, `tmux`, GNU `screen` und Zellij

**Windows** — In CMD oder ohne `agy`-Hook aktiviert `antigravity-hud wrap` die Maussteuerung. `AGY_HUD_ALTSCREEN=0` deaktiviert den automatischen Wechsel zum alternativen Bildschirm. Mintty benötigt `stty.exe` im PATH.

## Installation

Ein-Befehl-Installation direkt von GitHub unter **Windows (PowerShell / CMD / Git Bash), macOS, Linux und WSL2** — ohne Vorbedingungen und ohne manuelles Installationsskript:

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

Für ein bestimmtes Tag oder einen Branch hängen Sie `/tree/<ref>` an (z. B. `.../antigravity-hud/tree/v0.1.0`). Erneutes Ausführen von `agy plugin install` aktualisiert direkt an Ort und Stelle.

Nach `agy plugin install` genügt es, `agy` zu starten — alles Weitere läuft vollautomatisch ab:
- **Plattformübergreifender Start-Bootstrap (`mcp_config.json`):** Startet direkt beim Öffnen von `agy` einen werkzeug- und tokenfreien Stdio-Bootstrapper (`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`, ohne `/bin/sh`-Abhängigkeit) mit nicht-blockierender Hintergrund-Hydratisierung:
  - **macOS, Linux, WSL2 & Git Bash:** `bin/antigravity-hud` lädt das per SHA-256 (`checksums.txt`) verifizierte Release-Binary (Fallback auf lokalen `go build` bei Go 1.25+), ersetzt sich atomar und entfernt unnötige Repo-Dateien.
  - **Windows (PowerShell & CMD):** `PATHEXT` löst `./bin/antigravity-hud` beim ersten Kaltstart auf `bin/antigravity-hud.cmd` auf, lädt über Windows-Bordmittel (`curl.exe` & `tar.exe`, Fallback PowerShell) das geprüfte Archiv und legt das Binary unter `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe` ab (außerhalb von `plugins\antigravity-hud`, damit Windows-Dateisperren `install`/`uninstall` nie blockieren).
- **Automatische Shell- & PATH-Einrichtung (`installer.EnsureInstalled()`):**
  - Trägt `statusLine` atomar in `~/.gemini/antigravity-cli/settings.json` ein (erhält bestehende Schlüssel und sichert einen vorherigen Befehl für `uninstall --restore`) und erzeugt `config.json` (`osc8Links`/`osc8Actions` standardmäßig aus).
  - Erstellt den Symlink `~/.local/bin/antigravity-hud` (Unix) bzw. den Admin-freien `antigravity-hud.cmd`-PATH-Shim (Windows).
  - Installiert idempotente `agy`-Wrapper-Hooks für **`zsh`**, **`bash`**, **`fish`** und **Windows `PowerShell`** (`AGY_HUD_SKIP_SHELL_RC=1` oder `--shell-hook=false` zum Überspringen).
  - Falls beim allerersten Start noch kein `statusLine` aktiv war, führen Sie `/statusline on` aus oder starten `agy` einmal neu (und öffnen für die Maussteuerung in `wrap` einen neuen Terminal-Tab).
- `antigravity-hud install [--stack] [--shell-hook=false]` steht für eigene Flags oder manuelle Reparaturen bereit; `antigravity-hud doctor` prüft lokal ohne Netzwerkzugriff.

Installation aus dem Quellcode:

```sh
# Lokaler Git-Checkout (./bin/antigravity-hud legt Builds in bin/.antigravity-hud-<os>-<arch> ab; git status bleibt sauber)
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# Eigenständiges Go-Binary (Go 1.25+, landet in $GOPATH/bin)
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## Aktualisierung

`antigravity-hud update` (Aliase: `upgrade`, `self-update`) prüft und installiert verifizierte Updates direkt von GitHub:

```sh
antigravity-hud update --check              # neuestes Release prüfen ohne Änderungen
antigravity-hud update                      # auf das neueste verifizierte GitHub-Release aktualisieren
antigravity-hud update --version v0.2.0     # bestimmte Version fest installieren
antigravity-hud update --main               # direkt vom main-Branch aktualisieren
```

Alle Updates und Konfigurationsänderungen (`update`, `agy plugin install`, `config set`, `preset`, `theme`) greifen sofort ohne Neustart von `agy` oder Shell-Reload: Hintergrund-Hydratisierung (`AGY_HUD_BG_HYDRATE=1`), Neuzeichnen laufender Sitzungen (`SIGWINCH`), Hot-Delegation von Modalen (`AGY_HUD_MODAL_CHILD=1`) aus `wrap` und In-Place-Neustart von `dock` über `syscall.Exec`. Der Updater nutzt ohne `net/http` die Kette `curl` → `wget` → `powershell.exe`/`pwsh`, prüft SHA-256 gegen `checksums.txt` und rollt bei Fehlern automatisch zurück.

## Saubere Deinstallation

`antigravity-hud uninstall` (Aliase: `clean-uninstall`, `purge`, `remove`) führt standardmäßig eine **saubere Komplett-Deinstallation** durch — es entfernt automatisch alle Plugin-Dateien, Hooks, PATH-Links/-Shims, OS-Protokollhandler sowie sämtliche vom Plugin angelegten Dateien, **fragt jedoch vor dem Löschen der Plugin-Logs interaktiv nach Bestätigung**.

```sh
antigravity-hud uninstall                   # interaktive Komplett-Deinstallation (fragt [y/N] für Logs)
antigravity-hud uninstall --keep-logs       # alles entfernen, aber plugin_data/antigravity-hud/logs/ behalten
antigravity-hud uninstall --delete-logs     # alles inklusive Plugin-Logs ohne Rückfrage löschen
antigravity-hud uninstall --soft            # nur Hooks & statusLine entfernen, Plugin und Daten behalten
```

| Flag | Standard (Clean) | Wirkung |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | Rückfrage `[y/N]` | Plugin-Logs (`plugin_data/antigravity-hud/logs/` & `*.log`/`*.jsonl` im Datenstamm) ohne Rückfrage löschen |
| `--keep-logs` | — | Plugin-Logs ohne Rückfrage behalten |
| `-y`, `--yes` | `false` | Nicht-interaktive Bestätigung (löscht auch Plugin-Logs) |
| `--restore` | `true` / `false` (`--soft`) | Gesichertes vorheriges `statusLine` in `settings.json` wiederherstellen |
| `--soft`, `--keep-data` | `false` | Nur `statusLine` und Shell-Hooks entfernen; `plugins/` und `plugin_data/` behalten |
| `--json` | `false` | Strukturierten JSON-Bereinigungsbericht (`CleanUninstallReport`) ausgeben |

- **Deinstallation über `/hud` oder `/plugins` in `agy`:**
  - Bei einer Anfrage an `/hud` fragt der Agent zuerst, ob Logs gelöscht werden sollen, und ruft entsprechend `--keep-logs` oder `--delete-logs` auf.
  - Auch beim Entfernen über die native `/plugins`-Ansicht oder `agy plugin uninstall antigravity-hud` räumt der nächste Prüfaufruf die übrigen Plugin-Reste automatisch auf (Logs bleiben bis zum expliziten Löschen erhalten).
- **Automatisch bereinigte Elemente:**
  1. Abmeldung per `agy plugin uninstall antigravity-hud` sowie Löschung von `~/.gemini/config/plugins/antigravity-hud` inkl. `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*`.
  2. Beenden aktiver `dock-*.pid`-Prozesse und Entfernen/Wiederherstellen von `statusLine` in `settings.json` (unter verlustfreier Beibehaltung aller übrigen Schlüssel und großen Ganzzahlen).
  3. Entfernen verwalteter `agy`-Hooks aus `zsh`, `bash`, `fish` und Windows PowerShell 7 / 5.1 (inkl. OneDrive `Documents`); nur für das HUD angelegte, danach leere PowerShell-/`fish`-Profildateien werden samt leeren Ordnern mitgelöscht.
  4. Entfernen der PATH-Symlinks (`~/.local/bin/antigravity-hud`) und Windows-`.cmd`-Shims.
  5. Deregistrieren (`lsregister -u` unter macOS) und Löschen der `agy-hud://`-Protokollhandler (`.app`, Windows-`HKCU`-Registry, Linux-`.desktop`).
  6. Bereinigung von `plugin_data/antigravity-hud/` (`config.json`, `bin/`, `cache/`, `state/`, `staged/`, `stashes/`, `checkpoints/`, `integrations/`, Marker), altem `~/.gemini/antigravity-cli/hud/config.json`, benutzerdefiniertem `$AGY_HUD_CONFIG` (`*antigravity-hud*`), `brain/*/scratch/hud-staged` sowie `/tmp`/`%TEMP%`-Resten.
  7. Unter Windows wird eine laufende `antigravity-hud.exe` per NTFS-Umbenennung nach `%TEMP%` verschoben, damit `plugin_data\antigravity-hud` sofort gelöscht werden kann; eine abgekoppelte `cmd.exe` löscht die temporäre `.exe` 1 s nach Beendigung (`.cmd`-Shims nutzen einzeiliges `"..." %* & exit /b`).
- **Sicherheitsgrenze:** Eigene Logs der Antigravity CLI (`~/.gemini/antigravity-cli/log/`) sowie Gesprächs-Transkripte (`transcript*.jsonl`) werden niemals verändert oder gelöscht.

## Nutzung

| Oberfläche | Start | Zweck |
| :--- | :--- | :--- |
| `wrap` (Standard) | `agy` (via Shell-Hook) oder `antigravity-hud wrap` | Reiner Go-PTY-Wrapper mit Hover-Unterstreichung, Klick-Panels, nativem Scrollback und DEC 2026. |
| `media view` | `Alt+i`, `[🔍]` oder `antigravity-hud media view` | Schwebender Bildbetrachter (Kitty, iTerm2, 24-Bit `▀`), 100 %–400 % Zoom, Schwenken, Filmstreifen, Anheften. |
| `dashboard` | `Alt+h`, `[≡]` oder `antigravity-hud dashboard` | 4-Tab-Steuerzentrale: `1: Aktuelle Agenten`, `2: Kontext & Kontingent`, `3: Git, Medien & Stash`, `4: Globale Einstellungen`. |
| `dock` | `antigravity-hud dock` | Optionaler 2-zeiliger unterer Bereich für `tmux`, WezTerm, Kitty oder Zellij. |
| `render` | Automatisch via `statusLine` in `settings.json` | Zustandsloser stdin→stdout ANSI-Renderer mit garantiertem Exit-Code `0`. |

Tastaturkürzel:

| Bereich | Tasten | Aktion |
| :--- | :--- | :--- |
| In `wrap` | `Alt+i` / `Alt+h` | Bildvorschau öffnen / 4-Tab-Dashboard umschalten |
| Bildvorschau | `+` `-` `0` `f` | Zoom 100 %–400 % / an Fenster anpassen |
| Bildvorschau | Pfeile, `hjkl`, `wasd`, Rad | Im Zoom schwenken; bei 100 % vorheriges/nächstes Bild |
| Bildvorschau | `1`-`9`, `[` `]`, `Tab` | Bild im Filmstreifen wählen |
| Bildvorschau | `m` / `p` / `x` / `Esc` | HD vs. 24-Bit / Anheften / vor Versand löschen / schließen |
| Dashboard | `1`-`4`, `Tab` / `j` `k` | Tabs wechseln / Auswahl bewegen |
| Dashboard | `p` / `t` / `g` / `u` / `q` | Preset / Thema / Sprache / letzten Prüfpunkt zurücksetzen / schließen |

Integrierte Slash-Skills in `agy`:
- `/hud`: Presets, Themen, Menüsprache, Widget-Schalter, Updates, saubere Deinstallation und `doctor`.
- `/img`: Bilder prüfen, optimieren (`media optimize`, Retina-Zwischenablage auf `<= 1280px` skalieren), Bild aus Zwischenablage bei Erhalt von Text löschen oder Vorschau öffnen.
- `/undo`: Rundenbasierte Git-Schattenprüfpunkte auflisten, vergleichen und wiederherstellen (`checkpoint list`, `checkpoint diff <n>`, `checkpoint restore <n> [file...]`).
- `/stash`: Prompt-Entwürfe samt vorgemerkten Bildern parken und wieder hervorholen (`stash push "<msg>"`, `stash list`, `stash pop <id>`).

## Konfiguration

Alle **137 Konfigurationsfelder**, **45+ Layout-`{Variablen}`**, **33 anpassbaren Emojis (`icons.*`)**, **13 Fortschrittsbalken-Stile**, Umgebungsvariablen und eine vollständige `config.json`-Vorlage stehen in **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**.

Einstellungen werden über vier Ebenen zusammengeführt (niedrigste bis höchste Priorität):
1. Integrierte Standardwerte (`core.DefaultConfig()`)
2. Benutzerkonfiguration: `~/.gemini/config/plugin_data/antigravity-hud/config.json` (Fallback: `~/.gemini/antigravity-cli/hud/config.json`)
3. Projektkonfiguration: `<workspace>/.agents/antigravity-hud.json` dann `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` sowie Umgebungsvariablen (`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH` usw.)

### Überblick der Konfigurationsbereiche

| Bereich | Felder | Wichtigste Optionen | Details |
| :--- | :---: | :--- | :--- |
| **Top-Level (`Config`)** | 13 | `preset` (4 Presets), `theme` (8 Themen), `language` (8 Sprachen), `lineLayout`, `lineWrap`, `elementOrder`, `lines` (`{Variablen}`), `separator`, `pathLevels` (`0..6`), `iconMode`, `osc8Links`/`osc8Actions`, `preferredEditor` | [§2 Config](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **Freies Layout (`lines`)** | 45+ Var. | 14 Verbund- (`{model}`, `{project}`, `{git}`, `{context}`, `{quota}`, ...) & 31 Einzelvariablen (`{model_name}`, `{effort}`, `{git_branch}`, `{context_bar}`, `{plan}`, `{quota_bar}`, `{quota_gem}`, `{cost}`, `{duration}`, ...); leere Abschnitte klappen automatisch ein | [§3 Variablen](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **Anzeige & Balken (`display`)** | 45 | Alle Widget-Schalter (`showPlanTier`, `quotaBarEnabled`, `showToast`, `toastStyle`: `bubble`/`line`/`inline`/`off`, `showClipboard`, ...), **13 Balken-Stile** (`barStyle`), Größe (`barWidth` `0..40`, `barHeight` `1..3`) & **Kontingentbalken** (`quotaDisplay`) | [§5 Display](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **Emojis & Icons (`icons`)** | 33 | Jedes Emoji/Icon anpassen oder per `"none"` ausblenden (`icons.context`/`brain`, `icons.quota`/`battery`, `icons.project`/`folder`, `icons.model`, `icons.git`, `icons.speed` usw.) | [§9 Icons](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`, `showDirty`, `showAheadBehind`, `showFileStats`, `showStash`, `showWorktree`, `showCheckpoints`, `useIcon`, `timeoutMs`, `cacheTtlSeconds` | [§4 Git](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **Schwellen & Checkpoints** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`, `quotaLowWarning`/`quotaLowCritical`, `mediaLargeBytes`, `costMinUsd`; `autoCheckpoint`, `maxCheckpoints`, `maxUntrackedFileBytes` | [§6 & §7](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **Farben (`colors`)** | 24 | Beliebige semantische Farb-Tokens über dem aktiven Thema überschreiben (`#RRGGBB`, 256-Farb-Index oder ANSI-16-Name) | [§8 Colors](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

```sh
antigravity-hud config list
antigravity-hud config set language de                          # Untermenüs auf Deutsch umstellen
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram       # 13 Balken-Stile
antigravity-hud config set display.barWidth 12                  # Breite 0..40
antigravity-hud config set display.barHeight 2                  # Höhe 1..3 Zeilen
antigravity-hud config set display.quotaDisplay bar             # Kontingent-% durch Balken ersetzen
antigravity-hud config set icons.context "🧬"                   # 🧠 anpassen (oder "none" zum Ausblenden)
antigravity-hud config set icons.quota "⚡"                     # 🔋 anpassen
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## CLI-Referenz

```text
antigravity-hud [render]                              HUD-Statusleiste aus stdin-JSON rendern (<3ms)
antigravity-hud wrap [agy args...]                    agy im reinen Go-PTY-Wrapper starten (Aliase: start, agy)
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                4-Tab-Steuerzentrale öffnen
antigravity-hud dock [spawn|toggle|--once]            Optionale 2-Zeilen-Multiplexer-Leiste starten
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              Prompt-Entwürfe & Medien-Stashes verwalten
antigravity-hud config [list|show|get|set|reset|path] Konfiguration prüfen oder ändern
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                Interaktive Aktions-URI ausführen
antigravity-hud install [--stack] [--shell-hook=false]  Benutzerdefinierte Flags oder manuelle Reparatur
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   Saubere Deinstallation (mit Log-Abfrage)
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                Alias für saubere Deinstallation (purge)
antigravity-hud setup-links                           tmux-, WezTerm- & OS-agy-hud://-Handler erzeugen
antigravity-hud doctor                                CLI-, Einstellungs-, Binary- & Update-Cache-Diagnose
antigravity-hud hook <event>                          Lifecycle-Hook-Handler für hooks.json
antigravity-hud mcp                                   Werkzeugloser Stdio-Bootstrap-MCP-Server (mcp_config.json)
antigravity-hud bench [--runs 50]                     Render-Latenz messen
antigravity-hud version                               Version ausgeben
```

## Architektur

Die Kaltstart-Latenz von `render` liegt bei ca. `1.8-2.7 ms` p99 (`< 0.05 ms` bei unverändertem Transkript-Ende) — mit **0 externen Go-Abhängigkeiten**, `CGO_ENABLED=0`, **keinem `net/http`/`crypto/tls`-Ballast**, reinen Go-ConPTY- & Win32-Console-APIs unter Windows neben `/dev/ptmx` unter Unix, kompiliertem Template-AST-Cache (`sync.Map`) und null Netzwerkaufrufen zur Laufzeit. Die Struktur aller 20 Go-Pakete, PTY/ConPTY- & DEC-2026-Interna, automatische Einrichtung und der Rollback-fähige Updater sind in [ARCHITECTURE.md](ARCHITECTURE.md) dokumentiert.

## Lizenz

[MIT](LICENSE) (c) 2026 redpeak5421.
