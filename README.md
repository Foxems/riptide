<p align="center">
  <img src="assets/hero.webp" alt="Riptide — terminal speed test and bandwidth monitor" width="840">
</p>

<p align="center">
  <a href="https://github.com/Foxemsx/riptide/releases"><img src="https://img.shields.io/github/v/release/Foxemsx/riptide?style=flat-square&color=39d0d8" alt="Release"></a>
  <a href="https://github.com/Foxemsx/riptide/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Foxemsx/riptide/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Linux%20%7C%20macOS%20%7C%20Windows-supported-2ea44f?style=flat-square" alt="Platforms">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="MIT License"></a>
</p>

A fast terminal tool for testing your internet speed and watching real-time network traffic. Built in Go with Bubble Tea, Lip Gloss, and local SQLite history.

<p align="center">
  <img src="assets/showcase.webp" alt="Riptide TUI walkthrough" width="760">
</p>

<p align="center">
  <img src="assets/divider.svg" alt="" width="840">
</p>

## Screens

- **Speed Test** — Runs parallel download and upload phases followed by a round-trip latency probe. Saves results to SQLite, tracks your rolling average, grades common tasks (gaming, 4K/2K/1080p video, calls), and estimates real file transfer times.
- **Bandwidth Monitor** — Reads OS interface counters directly without generating traffic. Shows live download/upload graphs, peaks, session totals, periodic ping, and an optional active apps panel (`a`).
- **Settings** — Filterable settings with 20 color themes and a live preview card, history reset, uninstall instructions, and version info.

<p align="center">
  <img src="assets/mainmenu.png" alt="Main menu" width="49%">
  <img src="assets/speedtest.png" alt="Speed test in progress" width="49%">
</p>
<p align="center">
  <img src="assets/finished.png" alt="Completed speed test" width="49%">
  <img src="assets/bandwidth.png" alt="Bandwidth monitor with active apps" width="49%">
</p>
<p align="center">
  <img src="assets/settings.png" alt="Settings with live theme preview" width="62%">
</p>

<p align="center">
  <img src="assets/divider.svg" alt="" width="840">
</p>

## Install

### Linux / macOS

Downloads the latest prebuilt release, verifies its SHA-256 checksum, and installs to `~/.local/bin` (no root required):

```sh
curl -fsSL https://raw.githubusercontent.com/Foxemsx/riptide/main/install.sh | sh
```

### Windows (PowerShell)

Downloads the latest Windows release, verifies SHA-256, and adds `%LocalAppData%\riptide\bin` to your user `PATH`:

```powershell
irm https://raw.githubusercontent.com/Foxemsx/riptide/main/install.ps1 | iex
```

### Go / from source

```sh
go install github.com/Foxemsx/riptide/cmd/riptide@latest
```

Or build locally from a clone:

```sh
git clone https://github.com/Foxemsx/riptide
cd riptide
make build
./riptide
```

<p align="center">
  <img src="assets/divider.svg" alt="" width="840">
</p>

## Usage

```sh
riptide                          # start at the main menu
riptide --mode speed             # jump straight into a speed test
riptide --mode monitor           # start the live bandwidth monitor
riptide --theme tokyo            # launch with a specific theme (also saves it)
riptide --compact                # use the single-line header
riptide --list-themes            # print all available themes
riptide --version                # print version and exit
```

### Controls

| Key | Action |
|-----|--------|
| `← → ↑ ↓` / `h j k l` | Navigate menu, tabs, and theme list |
| `1`–`4` | Jump directly to a menu card or settings tab |
| `enter` | Open selection / apply theme |
| `s` | Save or rename the current speed test run |
| `y` | Copy result (`↓342 ↑85 11ms`) to clipboard |
| `c` | Cycle units (`Mbps` · `KB/s` · `MB/s` · `GB/s`) |
| `p` | Pause / resume the bandwidth monitor |
| `a` | Toggle the active apps panel in the bandwidth monitor |
| `r` | Restart test or reset monitor session counters |
| `/` | Search inside Settings |
| `t` | Toggle compact header |
| `?` | Show controls overlay |
| `esc` / `m` | Back to main menu |
| `q` / `ctrl+c` | Quit |

<p align="center">
  <img src="assets/divider.svg" alt="" width="840">
</p>

## Themes

20 built-in palettes, selectable in **Settings** (with live preview) or via `--theme <name>`:

<p align="center">
  <img src="assets/palettes.svg" alt="All 20 Riptide color themes" width="840">
</p>

`default` · `ocean` · `midnight` · `sunset` · `forest` · `rose` · `nord` · `dracula` · `cyber` · `ember` · `arctic` · `gruvbox` · `tokyo` · `catppuccin` · `solarized` · `rosepine` · `monokai` · `onedark` · `github` · `everforest`

<p align="center">
  <img src="assets/divider.svg" alt="" width="840">
</p>

## Data & Uninstall

Preferences and completed runs are saved locally in SQLite (`riptide.db`):

| OS | Path |
|----|------|
| Linux | `~/.config/riptide/riptide.db` |
| macOS | `~/Library/Application Support/riptide/riptide.db` |
| Windows | `%AppData%\riptide\riptide.db` |

To uninstall the binary and clean up the installer's `PATH` entry (pass `--purge` / `-Purge` to also remove `riptide.db`):

```sh
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/Foxemsx/riptide/main/uninstall.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/Foxemsx/riptide/main/uninstall.ps1 | iex
```

## License

[MIT](LICENSE)

<p align="center">
  <img src="assets/footer.svg" alt="Riptide — Measure the wave" width="840">
</p>
