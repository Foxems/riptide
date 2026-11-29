<p align="center">
  <img src="assets/hero.webp" alt="Riptide — terminal speed test and bandwidth monitor" width="840">
</p>

<p align="center">
  <a href="https://github.com/Foxems/riptide/releases"><img src="https://img.shields.io/github/v/release/Foxems/riptide?style=flat-square&color=39d0d8" alt="Release"></a>
  <a href="https://github.com/Foxems/riptide/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Foxems/riptide/ci.yml?style=flat-square&label=CI" alt="CI"></a>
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
- **Bandwidth Monitor** — Reads 64-bit OS interface counters without generating traffic. To avoid counting the same bytes at both a VPN and its underlying adapter, the default scope is hardware-backed non-loopback interfaces on Linux and Windows, and up `enN` ports (the usual Wi-Fi/Ethernet names) on macOS. Set `RIPTIDE_INTERFACE` to one exact interface name (e.g. `eth0`, `utun2`, or the Windows adapter alias `Wi-Fi`) to select just that interface, including a tunnel or container interface. No matching readable counters is reported separately from zero traffic. Press `a` for local socket counts by process, or `l` to explicitly probe TCP latency to `1.1.1.1:443` / `8.8.8.8:443`. No probe is scheduled by default.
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
curl -fsSLo install.sh https://raw.githubusercontent.com/Foxems/riptide/main/install.sh
sh install.sh
```

### Windows (PowerShell)

Downloads the latest Windows release, verifies SHA-256, and adds `%LocalAppData%\riptide\bin` to your user `PATH`:

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/Foxems/riptide/main/install.ps1 -OutFile "$env:TEMP\install.ps1"
& "$env:TEMP\install.ps1"
```

Inspect the downloaded script before running it, or use a tagged script and
`--version TAG` / `-Version TAG` to pin the release. Archive installs require
one matching SHA-256 entry from `checksums.txt` (integrity against that release,
not an independent signature). Windows requires `curl.exe` and PowerShell 5.1+.
Use `--dir /absolute/bin` or `-InstallDir C:\custom\bin` to change the prefix,
and `--no-path` / `-NoPath` to skip PATH changes. Unix install directory names
accept letters, numbers, spaces and `._+-/`; symlinked profiles are not edited.
Unix can build with Go 1.25+ if the archive returns 404, or with `--from-source`.
An explicitly requested version never retries at `@main`.

### Go / from source

```sh
go install github.com/Foxemsx/riptide/cmd/riptide@latest
```

The Go module path intentionally retains its original account name. This
method does not create a script receipt or change PATH. The binary is under
`go env GOBIN` if set, otherwise `bin` under the **first** entry of `go env GOPATH`.

Or build locally from a clone:

```sh
git clone https://github.com/Foxems/riptide
cd riptide
make build
./riptide
```

`make dist` builds the six supported archives and their checksum manifest.
It requires a fresh `dist` directory name (no existing directory is cleaned
or reused); verify with `cd dist && sha256sum -c checksums.txt` on Linux.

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
| `s` | Name the current speed test (saved only on successful completion), or rename the saved result |
| `y` | Copy result (`↓342 ↑85 11ms`) to clipboard |
| `c` | Cycle units (`Mbps` · `KB/s` · `MB/s` · `GB/s`) |
| `p` | Pause / resume the bandwidth monitor |
| `l` | Request one public TCP latency measurement (monitor only) |
| `a` | Toggle the active apps panel in the bandwidth monitor |
| `r` | Restart test or reset monitor session counters |
| `/` | Search inside Settings |
| `t` | Toggle compact header |
| `?` | Show controls overlay |
| `esc` / `m` | Back to main menu |
| `q` / `ctrl+c` | Quit |

Successful results are saved even while the naming prompt is open. **Esc**
discards the draft name only; it does not cancel, schedule or retry a history
write. If an insert is pending, the draft stays editable; press Enter after
the insert completes to rename that same row.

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
| Linux | `$XDG_CONFIG_HOME/riptide/riptide.db` if absolute, otherwise `~/.config/riptide/riptide.db` |
| macOS | `~/Library/Application Support/riptide/riptide.db` |
| Windows | `%AppData%\riptide\riptide.db` |

The interactive UI requires a terminal on stdin **and** stdout. The main menu
checks GitHub Releases once per session. Starting directly in the monitor does
not perform that check until you visit the menu. `--version`, `--list-themes`,
and `--help` are usable in pipelines without opening the database.

For script installs, quit Riptide first. The uninstaller reads a private
receipt in the config directory and verifies the installed binary still
matches its digest, even for custom or off-PATH prefixes. It removes only
that binary and the installer-added PATH entry. **Download and run locally**:

```sh
# Linux / macOS
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/Foxems/riptide/main/uninstall.sh
sh uninstall.sh
```

```powershell
# Windows (PowerShell)
Invoke-WebRequest https://raw.githubusercontent.com/Foxems/riptide/main/uninstall.ps1 -OutFile "$env:TEMP\uninstall.ps1"
& "$env:TEMP\uninstall.ps1"
```

`--dir DIR` / `-InstallDir DIR` checks the expected installer prefix.
`--purge` / `-Purge` also removes `riptide.db` and its SQLite sidecars;
unrelated files stay in place. Automation must pass `--yes` / `-Yes`.
For package-manager installs use that manager's uninstall command. For Go,
manual or pre-receipt installs, inspect and remove **your specific binary**
from its installation directory (including a custom `GOBIN`/`GOPATH`) and
review any old profile/PATH entries manually. Scripts will not claim or
overwrite an unreceipted existing binary; uninstall or move it first.

After an interrupted installation, rerun the installer with the same prefix
or run the uninstaller. During an upgrade the receipt recognizes the verified
old and new binary digests until publication finishes; a different digest is
never replaced as part of recovery. An interrupted PATH edit is ambiguous:
the scripts warn and leave any existing entry for you to inspect manually.

## License

[MIT](LICENSE)

<p align="center">
  <img src="assets/footer.svg" alt="Riptide — Measure the wave" width="840">
</p>
