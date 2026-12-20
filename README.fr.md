<div align="center">

<img src="assets/logo.svg" alt="Antigravity HUD Logo" width="80" height="80" />

# antigravity-hud

Barre d'état HUD, wrapper PTY avec prise en charge complète de la souris, visionneuse d'images intégrée au terminal et points de contrôle Git fantômes pour Google Antigravity CLI (`agy`).

[![Go 1.25+ Stdlib](https://img.shields.io/badge/Go_1.25+-0_dépendance_externe-00ADD8?style=flat-square&logo=go)](#installation)
[![Platforms](https://img.shields.io/badge/OS-Windows_%7C_macOS_%7C_Linux_%7C_WSL2-3B82F6?style=flat-square)](#plateformes-et-terminaux)
[![Render Latency](https://img.shields.io/badge/Render_p99-%3C_3ms-10B981?style=flat-square)](#architecture)
[![License](https://img.shields.io/badge/License-MIT-64748B?style=flat-square)](LICENSE)

[English](README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Русский](README.ru.md) · **Français** · [Deutsch](README.de.md)

[Plateformes et terminaux](#plateformes-et-terminaux) · [Installation](#installation) · [Mise à jour](#mise-à-jour) · [Désinstallation propre](#désinstallation-propre) · [Utilisation](#utilisation) · [Configuration](#configuration) · [Référence CLI](#référence-cli)

</div>

---

`antigravity-hud` lit le flux JSON `statusLine` d'`agy` ainsi que les fichiers locaux `transcript.jsonl`, `/swarm` et l'état Git pour afficher un HUD terminal en moins de 3 ms sur **Windows (ConPTY natif + console Win32), macOS, Linux et WSL2**. Écrit uniquement avec la bibliothèque standard Go 1.25+ (zéro dépendance tierce, zéro CGO, sans `net/http` ni `crypto/tls`), il ne nécessite **aucun prérequis externe**, n'effectue aucune requête réseau en fonctionnement normal et retourne toujours `0` dans les chemins `render` et `hook` afin de ne jamais déclencher le coupe-circuit d'`agy`.

Lancé via son wrapper PTY pur Go (`antigravity-hud wrap`, injecté automatiquement comme fonction `agy` dans `zsh`, `bash`, `fish` et Windows `PowerShell`), il offre une interaction souris native sans `tmux` ni fenêtres de confirmation de liens OSC 8 :

- Les capsules cliquables du HUD se soulignent au survol et ouvrent des tiroirs intégrés (quotas, contexte, Git, médias, sous-agents, outils, points de contrôle et thèmes). **Cliquer sur le répertoire local (`📁 ...`) ouvre directement le dossier dans le Finder (macOS), l'Explorateur (Windows et WSL2) ou `xdg-open` (Linux) ; un clic droit copie le chemin complet**.
- La sélection par glisser-déposer et copie automatique fonctionne fluidement dans le wrapper PTY : le texte sélectionné est surligné en direct puis copié dans le presse-papiers système au relâchement (Win32 UTF-16 `CF_UNICODETEXT` + `clip.exe`/PowerShell sous Windows/WSL2, `pbcopy` sous macOS, `wl-copy`/`xclip`/`xsel` sous Linux, plus OSC 52 via `tmux` et GNU `screen`). Le double-clic copie un mot/chemin/URL et la molette rend la main au défilement natif du terminal.
- Le regroupement de trames DEC 2026 (`?2026h`/`?2026l`) évite tout scintillement multiligne, tandis que l'AST compilé et mis en cache garde les modèles personnalisés `{variable}` (`lines`) quasiment sans allocation mémoire.
- La barre principale, le tiroir `Agents` et l'onglet 1 du tableau de bord (`1: Current Agents`) n'affichent que les sous-agents et membres `/swarm` de la conversation active ; les sessions multi-espaces et agents globaux sont regroupés dans l'onglet 4 (`4: Global Settings`).
- Par défaut dans `standard` et `full`, les quotas affichent votre badge d'abonnement (`[Ultra]`/`[Pro]`) et une barre verte (`██▎░░`), séparés par groupe de modèles actifs (`Gem` pour Gemini, `C/G` pour Claude et GPT) avec fenêtres `5h` et `week`, compte à rebours, rythme (`▲safe`/`▼fast`) et recharges en réserve — et peuvent afficher uniquement des barres via `display.quotaDisplay`.
- Personnalisation complète : **13 styles de barres** (`smooth`, `block`, `shaded`, `parallelogram`, `pill`, `pipe`, `segmented`, `diamond`, `dot`, `star`, `thin`, `braille`, `ascii`) avec largeur (`0..40`) et hauteur (`1..3` lignes), **33 emojis/icônes configurables (`icons.*`)** et mise en page libre par `{variables}` (`lines`).
- Les images collées (`Cmd+V`/`Ctrl+V`/`Alt+V`), glissées ou préparées apparaissent avant envoi (`[#1 ui.png 1440×900 🔍 ×]`). `Alt+i` ou `[🔍]` ouvre la visionneuse flottante (Kitty Graphics, iTerm2 OSC 1337 ou demi-blocs 24 bits `▀`) avec zoom 100 %–400 %, déplacement, pellicule, épinglage (`p`) et suppression unitaire (`[×]`). `Enter` envoie les images restantes avec le prompt et nettoie celles non épinglées.
- Chaque tour crée un point de contrôle Git hors branche (`git stash create`, sans toucher à `HEAD`, `.git/index` ni `refs/stash`) pour `/undo`, tandis que `/stash` met de côté brouillons de prompt et images.
- Les menus secondaires (tiroirs, tableau de bord, visionneuse) prennent en charge 8 langues dont le français, tout en gardant la barre HUD principale concise en anglais et symboles.

## Aperçu

Préréglage `standard` par défaut (deux lignes plus une ligne optionnelle de médias avant envoi) :

```text
│ ✦ Gemini 4 Carbon · Med │ 📁 ~/D/antigravity-hud │ 🌿 main* ↑2 +148/-19 [🛡 Undo] │ 🧠 ████▎░░░ 32% (335k/1.0M) ~14t │
│ 🔋 [Ultra] ██▎░░ Gem 5h:85.8%(3h40m) week:44.1%(3d14h) · C/G 5h:100% ▲safe │ ⚡ 94 tok/s ⣀⣄⣤⣦⣶ │ $0.08 │ [◈ Std ▾] [≡] │
│ [#1 ui.png 1440×900 🔍 ×] [#2 trace.png 1280×720 🔍 ×] [×All]                                                             │
```

Quatre préréglages sont disponibles : `compact` (1 ligne), `standard` (par défaut, 2 lignes), `full` (3 lignes complètes avec détail des jetons, badge, durée et compteurs) et `zen` (barre minimale d'une ligne). Cliquer sur `[◈ Std ▾]` fait défiler `compact -> standard -> full` sans basculer par erreur dans `zen`.

Visionneuse d'images flottante (`Alt+i`, `[🔍]` ou `antigravity-hud media view`) :

```text
╭─ 🖼 Aperçu d'image [1/2] · ui-mockup.png ────────────────────────────────── [✕ Fermer Esc] ─╮
│ 1440×900 · 186 KB · ~780 tok [✦ HD] 100%   [◀ Préc] [Suiv ▶] [+] [-] [Ajuster] [📌 Épingler] [🗑 Suppr. ×] │
├───────────────────────────────────────────────────────────────────────────────────────────┤
│                 [ Kitty Graphics / iTerm2 OSC 1337 / Canevas 24 bits ▀ ]                  │
│ [▶ #1 ui-mockup.png (1440×900)]  [#2 error-trace.png (1280×720)]                          │
╰─ +/- Zoom · 0/f Ajuster · Flèches/WASD Déplacer · m HD/24b · p Épingler · x Suppr. · 1-9 · Esc ─╯
```

## Plateformes et terminaux

Fonctionnement identique sur chaque OS de bureau, shell et terminal moderne, avec **zéro prérequis externe** (sans Go, `tmux`, WSL/Git Bash sous Windows ni droits administrateur) :

| Plateforme | Moteur PTY & console natif | Hooks shell & PATH automatiques | Presse-papiers, captures & fichiers |
| :--- | :--- | :--- | :--- |
| **Windows 10/11** (`amd64`, `arm64`) | **ConPTY** pur Go (`CreatePseudoConsole`) + **Console Win32** mode raw/VT & surveillance de taille 120 ms (`kernel32.dll` / `user32.dll`, zéro CGO) | Hook `agy` pour **PowerShell 7 et Windows PowerShell 5.1** + amorceur `bin/antigravity-hud.cmd` (résolu vers `antigravity-hud.exe` via `PATHEXT`) + **shim PATH `antigravity-hud.cmd` sans droits admin** | Win32 UTF-16 `CF_UNICODETEXT` natif + presse-papiers image PowerShell, `%USERPROFILE%\Pictures\Screenshots` / OneDrive, Explorateur |
| **macOS** (`arm64`, `amd64`) | `/dev/ptmx` PTY pur Go, `termios` raw, `TIOCGWINSZ`, `SIGWINCH` temps réel | Hooks **`zsh`**, **`bash`**, **`fish`** + lien symbolique `~/.local/bin/antigravity-hud` | `pbcopy`/`pbpaste` + OSC 52, captures macOS, Finder |
| **Linux** (`amd64`, `arm64`) & **WSL2** | `/dev/ptmx` PTY pur Go, `termios` raw, `TIOCGWINSZ`, `SIGWINCH` temps réel | Hooks **`zsh`**, **`bash`**, **`fish`** + lien symbolique `~/.local/bin/antigravity-hud` | `wl-copy`/`wl-paste`, `xclip`, `xsel` + repli WSL2 `clip.exe`/`powershell.exe`, captures XDG, `xdg-open` / Explorateur WSL2 |

Terminaux modernes pris en charge (détection automatique TrueColor, souris SGR, sortie synchrone DEC 2026 et meilleur protocole d'image) :

- **Protocole graphique Kitty (Retina HD) :** Kitty, Ghostty, WezTerm, Konsole
- **Images en ligne iTerm2 (OSC 1337) :** iTerm2, WezTerm, Rio, Tabby
- **Demi-blocs TrueColor 24 bits (`▀`) & mode universel :** Windows Terminal, Alacritty, Warp, Foot, Hyper, macOS Terminal.app, VS Code, Cursor, Zed, JetBrains (`JediTerm`), VTE/GNOME Terminal, Contour, ConEmu/Cmder, `tmux`, GNU `screen` et Zellij

**Windows** — Dans CMD ou sans le hook `agy`, lancez `antigravity-hud wrap` pour activer les clics. `AGY_HUD_ALTSCREEN=0` désactive le passage automatique à l’écran alternatif. Mintty nécessite `stty.exe` dans le PATH.

## Installation

Installation en une commande depuis GitHub sur **Windows (PowerShell / CMD / Git Bash), macOS, Linux et WSL2** — sans aucun outil préalable ni script manuel :

```sh
agy plugin install https://github.com/redpeak5421/antigravity-hud
```

Pour épingler un tag ou une branche, ajoutez `/tree/<ref>` (par ex. `.../antigravity-hud/tree/v0.1.0`). Relancer `agy plugin install` met à jour le plugin sur place.

Lancez simplement `agy` après `agy plugin install` pour tout finaliser automatiquement :
- **Amorçage multiplateforme (`mcp_config.json`) :** Lance dès le démarrage d'`agy` un bootstrap stdio sans outil ni jeton consommé (`"command": "./bin/antigravity-hud"`, `"args": ["mcp"]`, `"cwd": "${PLUGIN_ROOT}"`, sans dépendance `/bin/sh`) avec hydratation non bloquante en arrière-plan :
  - **macOS, Linux, WSL2 et Git Bash :** `bin/antigravity-hud` télécharge le binaire vérifié par SHA-256 (`checksums.txt`, ou compile localement si Go 1.25+ est présent), se remplace atomiquement et supprime les fichiers non nécessaires à l'exécution.
  - **Windows (PowerShell & CMD) :** `PATHEXT` résout `./bin/antigravity-hud` vers `bin/antigravity-hud.cmd` au premier lancement à froid, télécharge et vérifie l'archive via `curl.exe` & `tar.exe` intégrés (ou PowerShell), et place le binaire dans `%USERPROFILE%\.gemini\config\plugin_data\antigravity-hud\bin\antigravity-hud.exe` (hors `plugins\antigravity-hud` pour éviter tout verrou de fichier Windows lors des installations/désinstallations).
- **Configuration automatique des shells et du PATH (`installer.EnsureInstalled()`) :**
  - Configure atomiquement `statusLine` dans `~/.gemini/antigravity-cli/settings.json` (en préservant les clés existantes et en sauvegardant l'ancienne commande pour `uninstall --restore`) et génère `config.json` (`osc8Links`/`osc8Actions` désactivés par défaut).
  - Crée le lien `~/.local/bin/antigravity-hud` sous Unix ou le shim `antigravity-hud.cmd` sans droits admin sous Windows.
  - Installe les hooks dynamiques `agy` dans **`zsh`**, **`bash`**, **`fish`** et **Windows `PowerShell`** (`AGY_HUD_SKIP_SHELL_RC=1` ou `--shell-hook=false` pour désactiver).
  - Lors d'une toute première installation, si `settings.json` n'avait pas de `statusLine` au démarrage d'`agy`, exécutez `/statusline on` ou rouvrez `agy` une fois (et ouvrez un nouvel onglet de terminal pour activer la souris dans `wrap`).
- `antigravity-hud install [--stack] [--shell-hook=false]` reste disponible pour des options personnalisées ou une réparation manuelle, et `antigravity-hud doctor` effectue un diagnostic sans réseau.

Installation depuis les sources :

```sh
# Dépôt Git local (./bin/antigravity-hud met en cache les binaires dans bin/.antigravity-hud-<os>-<arch> sans salir git status)
git clone https://github.com/redpeak5421/antigravity-hud.git
agy plugin install ./antigravity-hud

# Binaire Go autonome (Go 1.25+, installé dans $GOPATH/bin)
go install github.com/redpeak5421/antigravity-hud/cmd/antigravity-hud@latest
antigravity-hud install
```

## Mise à jour

`antigravity-hud update` (alias : `upgrade`, `self-update`) vérifie et installe les mises à jour vérifiées depuis GitHub :

```sh
antigravity-hud update --check              # vérifier la dernière version sans rien modifier
antigravity-hud update                      # mettre à niveau vers la dernière GitHub Release vérifiée
antigravity-hud update --version v0.2.0     # épingler une version précise
antigravity-hud update --main               # mettre à jour directement depuis la branche main
```

Toutes les mises à jour et modifications de configuration (`update`, `agy plugin install`, `config set`, `preset`, `theme`) s'appliquent à chaud sans redémarrer `agy` ni recharger le shell : hydratation en arrière-plan (`AGY_HUD_BG_HYDRATE=1`), notification des sessions actives (`SIGWINCH`), délégation à chaud des modales (`AGY_HUD_MODAL_CHILD=1`) depuis `wrap`, et redémarrage en place de `dock` via `syscall.Exec`. Le téléchargeur sans `net/http` enchaîne `curl` → `wget` → `powershell.exe`/`pwsh` avec vérification SHA-256 (`checksums.txt`) et retour arrière automatique en cas d'erreur.

## Désinstallation propre

`antigravity-hud uninstall` (alias : `clean-uninstall`, `purge`, `remove`) exécute par défaut une **désinstallation propre complète**, supprimant automatiquement le plugin, les hooks, les liens/shims PATH, les gestionnaires d'URL système et tous les fichiers créés sur le disque par le plugin — tout en **demandant confirmation avant de supprimer les journaux (logs) du plugin**.

```sh
antigravity-hud uninstall                   # désinstallation propre interactive (demande [y/N] pour les logs)
antigravity-hud uninstall --keep-logs       # désinstallation propre en conservant plugin_data/antigravity-hud/logs/
antigravity-hud uninstall --delete-logs     # désinstallation propre incluant les logs sans confirmation
antigravity-hud uninstall --soft            # désinstallation légère : retire uniquement hooks et statusLine
```

| Option | Par défaut | Rôle |
| :--- | :---: | :--- |
| `--delete-logs`, `--purge-logs` | question `[y/N]` | Supprimer les logs du plugin (`plugin_data/antigravity-hud/logs/` et `*.log`/`*.jsonl` à la racine) sans demander |
| `--keep-logs` | — | Conserver les logs du plugin sans demander |
| `-y`, `--yes` | `false` | Confirmation non interactive (supprime également les logs) |
| `--restore` | `true` / `false` (`--soft`) | Restaurer l'ancien `statusLine` sauvegardé dans `settings.json` |
| `--soft`, `--keep-data` | `false` | Retirer uniquement `statusLine` et les hooks shell, en gardant `plugins/` et `plugin_data/` |
| `--json` | `false` | Produire un rapport JSON structuré (`CleanUninstallReport`) |

- **Désinstallation via `/hud` ou `/plugins` dans `agy` :**
  - Demander la désinstallation à `/hud` amène l'agent à vérifier d'abord si vous souhaitez supprimer les logs, puis à lancer `--keep-logs` ou `--delete-logs`.
  - La suppression via l'interface native `/plugins` ou `agy plugin uninstall antigravity-hud` déclenche automatiquement le nettoyage complet au contrôle suivant (en préservant les logs jusqu'à suppression explicite).
- **Éléments nettoyés automatiquement :**
  1. Désinscription via `agy plugin uninstall antigravity-hud` et suppression de `~/.gemini/config/plugins/antigravity-hud` ainsi que des dossiers temporaires `.antigravity-hud.stage-*` / `.antigravity-hud.bak-*`.
  2. Arrêt des processus `dock-*.pid` actifs et suppression/restauration de `statusLine` dans `settings.json` (en préservant les autres clés et la précision des grands entiers).
  3. Suppression des hooks `agy` gérés dans `zsh`, `bash`, `fish` et Windows PowerShell 7 / 5.1 (y compris OneDrive `Documents`) ; suppression des fichiers/dossiers de profil PowerShell/`fish` créés uniquement pour le HUD s'ils deviennent vides.
  4. Suppression des liens symboliques PATH (`~/.local/bin/antigravity-hud`) et shims `.cmd` Windows.
  5. Désenregistrement (`lsregister -u` sous macOS) et suppression des gestionnaires `agy-hud://` (`.app`, clés `HKCU` Windows, fichier `.desktop` Linux).
  6. Suppression de `plugin_data/antigravity-hud/` (`config.json`, `bin/`, `cache/`, `state/`, `staged/`, `stashes/`, `checkpoints/`, `integrations/`, marqueurs), de `~/.gemini/antigravity-cli/hud/config.json`, du `$AGY_HUD_CONFIG` personnalisé (`*antigravity-hud*`), de `brain/*/scratch/hud-staged` et des fichiers temporaires `/tmp` / `%TEMP%`.
  7. Sous Windows, renommage NTFS sur le même volume de l'exécutable `antigravity-hud.exe` en cours vers `%TEMP%` pour supprimer `plugin_data\antigravity-hud` immédiatement, suivi d'un nettoyage différé d'1 s en arrière-plan (`.cmd` sur une seule ligne `"..." %* & exit /b`).
- **Périmètre de sécurité :** Ne modifie ni ne supprime jamais les journaux propres d'Antigravity CLI (`~/.gemini/antigravity-cli/log/`) ni les transcriptions de conversations (`transcript*.jsonl`).

## Utilisation

| Interface | Lancement | Usage |
| :--- | :--- | :--- |
| `wrap` (défaut) | `agy` (via hook shell) ou `antigravity-hud wrap` | Wrapper PTY pur Go avec survol souligné, tiroirs au clic, défilement natif et DEC 2026. |
| `media view` | `Alt+i`, `[🔍]` ou `antigravity-hud media view` | Visionneuse flottante (Kitty, iTerm2, 24 bits `▀`), zoom 100 %–400 %, pellicule, épingle et suppression. |
| `dashboard` | `Alt+h`, `[≡]` ou `antigravity-hud dashboard` | Centre de commande à 4 onglets : `1: Agents actuels`, `2: Contexte & quotas`, `3: Git, médias & stash`, `4: Paramètres globaux`. |
| `dock` | `antigravity-hud dock` | Volet inférieur optionnel sur 2 lignes dans `tmux`, WezTerm, Kitty ou Zellij. |
| `render` | Automatique via `statusLine` dans `settings.json` | Moteur ANSI sans état stdin→stdout, code de retour `0` garanti. |

Raccourcis clavier :

| Contexte | Touches | Action |
| :--- | :--- | :--- |
| Dans `wrap` | `Alt+i` / `Alt+h` | Ouvrir l'aperçu d'image / basculer le tableau de bord 4 onglets |
| Aperçu d'image | `+` `-` `0` `f` | Zoom 100 %–400 % / ajuster à l'écran |
| Aperçu d'image | Flèches, `hjkl`, `wasd`, molette | Déplacer la vue zoomée ; image préc./suiv. à 100 % |
| Aperçu d'image | `1`-`9`, `[` `]`, `Tab` | Changer d'image dans la pellicule |
| Aperçu d'image | `m` / `p` / `x` / `Esc` | HD vs 24 bits / épingler / supprimer avant envoi / fermer |
| Tableau de bord | `1`-`4`, `Tab` / `j` `k` | Changer d'onglet / déplacer la sélection |
| Tableau de bord | `p` / `t` / `g` / `u` / `q` | Préréglage / thème / langue / annuler dernier point de contrôle / fermer |

Compétences slash intégrées dans `agy` :
- `/hud` : changer de préréglage, thème, langue des menus, options d'affichage, mises à jour, désinstallation propre et `doctor`.
- `/img` : inspecter, optimiser (`media optimize`, réduction Retina `<= 1280px`), vider l'image du presse-papiers sans perdre le texte, ou prévisualiser les pièces jointes.
- `/undo` : lister, comparer et restaurer les points de contrôle Git fantômes (`checkpoint list`, `checkpoint diff <n>`, `checkpoint restore <n> [file...]`).
- `/stash` : mettre en réserve et restaurer brouillons de prompt et images (`stash push "<msg>"`, `stash list`, `stash pop <id>`).

## Configuration

Les **137 champs de configuration**, **45+ `{variables}` de mise en page**, **33 emojis personnalisables (`icons.*`)**, **13 styles de barres**, variables d'environnement et un modèle complet `config.json` sont documentés dans **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**.

Fusion profonde sur quatre couches (du moins prioritaire au plus prioritaire) :
1. Valeurs par défaut intégrées (`core.DefaultConfig()`)
2. Configuration utilisateur : `~/.gemini/config/plugin_data/antigravity-hud/config.json` (repli : `~/.gemini/antigravity-cli/hud/config.json`)
3. Configuration projet : `<workspace>/.agents/antigravity-hud.json` puis `<workspace>/.antigravity-hud.json`
4. `$AGY_HUD_CONFIG` et variables d'environnement (`AGY_HUD_PRESET`, `AGY_HUD_THEME`, `AGY_HUD_LANG`, `NO_COLOR`, `AGY_HUD_WIDTH`, etc.)

### Aperçu des sections de configuration

| Section | Champs | Options principales | Détails |
| :--- | :---: | :--- | :--- |
| **Général (`Config`)** | 13 | `preset` (4 modes), `theme` (8 thèmes), `language` (8 langues), `lineLayout`, `lineWrap`, `elementOrder`, `lines` (modèles `{variables}`), `separator`, `pathLevels` (`0..6`), `iconMode`, `osc8Links`/`osc8Actions`, `preferredEditor` | [§2 Config](docs/CONFIGURATION.md#2-top-level-settings-config-13-fields--顶层配置项) |
| **Mise en page (`lines`)** | 45+ var. | 14 blocs composites (`{model}`, `{project}`, `{git}`, `{context}`, `{quota}`, ...) & 31 atomiques (`{model_name}`, `{effort}`, `{git_branch}`, `{context_bar}`, `{plan}`, `{quota_bar}`, `{quota_gem}`, `{cost}`, `{duration}`, ...); clauses vides masquées | [§3 Variables](docs/CONFIGURATION.md#3-free-layout-composition--variable-reference-lines--全元素变量与自由组合布局) |
| **Affichage (`display`)** | 45 | Tous les widgets (`showPlanTier`, `quotaBarEnabled`, `showToast`, `toastStyle`: `bubble`/`line`/`inline`/`off`, `showClipboard`, ...), **13 styles de barres** (`barStyle`), taille (`barWidth` `0..40`, `barHeight` `1..3`) et **barres de quota** (`quotaDisplay`) | [§5 Display](docs/CONFIGURATION.md#5-display-settings-display-45-fields--显示进度条与配额配置) |
| **Icônes (`icons`)** | 33 | Personnaliser ou masquer (`"none"`) tout emoji/icône (`icons.context`/`brain`, `icons.quota`/`battery`, `icons.project`/`folder`, `icons.model`, `icons.git`, `icons.speed`, ...) | [§9 Icons](docs/CONFIGURATION.md#9-custom-emojis--icons-icons-33-fields--自定义-emoji-与图标) |
| **Git (`git`)** | 10 | `enabled`, `showDirty`, `showAheadBehind`, `showFileStats`, `showStash`, `showWorktree`, `showCheckpoints`, `useIcon`, `timeoutMs`, `cacheTtlSeconds` | [§4 Git](docs/CONFIGURATION.md#4-git-settings-git--gitstatus-10-fields--git-遥测配置) |
| **Seuils & Checkpoints** | 9 + 3 | `contextWarning`/`contextCompactSoon`/`contextCritical`, `quotaLowWarning`/`quotaLowCritical`, `mediaLargeBytes`, `costMinUsd` ; `autoCheckpoint`, `maxCheckpoints`, `maxUntrackedFileBytes` | [§6 & §7](docs/CONFIGURATION.md#6-thresholds-thresholds-9-fields--语义告警阈值) |
| **Couleurs (`colors`)** | 24 | Surcharger n'importe quel jeton sémantique (`#RRGGBB`, index 256 couleurs ou nom ANSI-16) | [§8 Colors](docs/CONFIGURATION.md#8-colors-colors-24-fields--自定义色彩令牌) |

```sh
antigravity-hud config list
antigravity-hud config set language fr                          # passer les menus secondaires en français
antigravity-hud config set theme tokyo-night
antigravity-hud config set display.barStyle parallelogram       # 13 styles de barres
antigravity-hud config set display.barWidth 12                  # largeur 0..40
antigravity-hud config set display.barHeight 2                  # hauteur 1..3 lignes
antigravity-hud config set display.quotaDisplay bar             # remplacer les % par des barres
antigravity-hud config set icons.context "🧬"                   # personnaliser 🧠 (ou "none" pour masquer)
antigravity-hud config set icons.quota "⚡"                     # personnaliser 🔋
antigravity-hud config set lines "{model_name} {effort} | {project} | {git_branch} ;; {context_bar} {context_pct} | {plan} {quota_bar} {quota_gem} | {dashboard}"
antigravity-hud config reset
```

## Référence CLI

```text
antigravity-hud [render]                              Afficher le HUD statusLine depuis stdin JSON (<3ms)
antigravity-hud wrap [agy args...]                    Lancer agy dans le wrapper PTY pur Go (alias : start, agy)
antigravity-hud media | img <view|preview|clipboard|optimize|clear-clipboard|session>
antigravity-hud dashboard [--tab 1..4]                Ouvrir le centre de commande à 4 onglets
antigravity-hud dock [spawn|toggle|--once]            Lancer le panneau inférieur optionnel sur 2 lignes
antigravity-hud checkpoint | undo <list|diff|create|restore>
antigravity-hud stash <push|list|pop|rm>              Gérer brouillons de prompt et images mises en réserve
antigravity-hud config [list|show|get|set|reset|path] Inspecter ou modifier la configuration
antigravity-hud preset [zen|compact|standard|full|next|list]
antigravity-hud theme [name|next|list]
antigravity-hud action <agy-hud://...>                Exécuter une URI d'action interactive
antigravity-hud install [--stack] [--shell-hook=false]  Options personnalisées ou réparation manuelle
antigravity-hud update [--check|--version vX.Y.Z|--main|--force|--repo owner/repo|--json]
antigravity-hud uninstall [--delete-logs|--keep-logs|-y|--soft] [--restore]   Désinstallation propre (demande pour les logs)
antigravity-hud clean-uninstall [--delete-logs|--keep-logs|-y]                Alias de désinstallation propre (purge)
antigravity-hud setup-links                           Générer les gestionnaires tmux, WezTerm et agy-hud:// OS
antigravity-hud doctor                                Vérifier CLI, paramètres, binaire et cache de mise à jour
antigravity-hud hook <event>                          Gestionnaire de cycle de vie pour hooks.json
antigravity-hud mcp                                   Serveur MCP stdio sans outil d'auto-amorçage (mcp_config.json)
antigravity-hud bench [--runs 50]                     Mesurer la latence de rendu
antigravity-hud version                               Afficher la version
```

## Architecture

La latence `render` à froid se situe autour de `1.8-2.7 ms` au p99 (`< 0.05 ms` lorsque la fin du transcript n'a pas changé) avec **0 dépendance Go externe**, `CGO_ENABLED=0`, **aucun alourdissement `net/http`/`crypto/tls`**, les API ConPTY & Win32 Console en pur Go sous Windows et `/dev/ptmx` sous Unix, un cache AST de modèles (`sync.Map`) et 0 appel réseau à l'exécution. L'architecture des 20 paquets Go, les détails PTY/ConPTY, DEC 2026, l'installation sans intervention et la mise à jour avec retour arrière sont documentés dans [ARCHITECTURE.md](ARCHITECTURE.md).

## Licence

[MIT](LICENSE) (c) 2026 redpeak5421.
