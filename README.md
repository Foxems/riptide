<p align="center">
  <img src="assets/hero.webp" alt="Riptide — terminal speed test and bandwidth monitor" width="100%">
</p>

<p align="center">
  <b>How fast is the Wi-Fi in the next room?</b><br>
  Riptide lets you test your connection and watch live network traffic from your terminal.
</p>

<p align="center">
  <a href="#install">Install</a> · <a href="#speed-test">Speed test</a> · <a href="#bandwidth-monitor">Bandwidth monitor</a> · <a href="#themes">Themes</a> · <a href="#uninstall">Uninstall</a>
</p>

<p align="center">
  <img src="assets/showcase.webp" alt="Riptide's main menu, speed test, live traffic graphs and theme picker" width="760">
</p>

## Install

Choose the commands for your system or download Riptide from [Releases](https://github.com/Foxems/riptide/releases).
The first command downloads the installer. Take a look at the script before you run the second one.

### Linux and macOS

```sh
curl -fsSLo install.sh https://raw.githubusercontent.com/Foxems/riptide/main/install.sh
sh install.sh
```

This puts `riptide` in `~/.local/bin`. You don't need `sudo`.

### Windows

Run these in PowerShell 5.1 or later. You'll need `curl.exe`.

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/Foxems/riptide/main/install.ps1 -OutFile "$env:TEMP\install.ps1"
& "$env:TEMP\install.ps1"
```

The installer adds `%LocalAppData%\riptide\bin` to your user `PATH`.

<details>
<summary>Choose a version or install folder</summary>

| What you want | Linux and macOS | Windows |
| --- | --- | --- |
| A specific release | `--version TAG` | `-Version TAG` |
| A different folder | `--dir /absolute/bin` | `-InstallDir C:\custom\bin` |
| Leave `PATH` alone | `--no-path` | `-NoPath` |

By default, the scripts fetch the latest release. To pin the installer too, replace `main` in the download URL with the release tag.
Both scripts check the archive against exactly one SHA-256 entry in the release's `checksums.txt`. This verifies that the download matches the release, not who published it.

On Linux and macOS, use letters, numbers, spaces or `._+-/` in the install path. The installer skips shell profiles that are symlinks.
If the archive returns a 404, the script can build from source with Go 1.25 or later. Use `--from-source` to build directly. A pinned version never falls back to `main`.

</details>

<details>
<summary>Install with Go or build from source</summary>

With Go 1.25 or later:

```sh
go install github.com/Foxemsx/riptide/cmd/riptide@latest
```

`Foxemsx` is the original Go module name. `go install` doesn't change your `PATH` or create an installer receipt.
Look in `go env GOBIN` for the install folder. If that's empty, use `bin` under the first path in `go env GOPATH`.

To run a local build instead:

```sh
git clone https://github.com/Foxems/riptide
cd riptide
make build
./riptide
```

`make dist` builds all six release archives and `checksums.txt`. It needs a new `dist` directory, so move any previous build out of the way first.
On Linux, check the archives with `cd dist && sha256sum -c checksums.txt`.

</details>

<p align="center"><img src="assets/divider.svg" width="100%" alt=""></p>

## Speed test

Open a new terminal and type `riptide`. Use the arrow keys to select **Speed Test** and press `Enter`.
Press `?` for shortcuts, `Esc` to go back or `q` to quit.

To skip the menu, run `riptide --mode speed`.
Riptide measures download speed, upload speed and latency, then shows how the result compares with your recent average.

<p align="center">
  <img src="assets/mainmenu.png" alt="Main menu with Speed Test selected" width="49%">
  <img src="assets/speedtest.png" alt="Download and upload graphs during a test" width="49%">
</p>

Try a test next to the router. Press `s`, call it `Living room` and hit `Enter`.
Take your laptop upstairs and press `r` to run it again.

<p align="center">
  <img src="assets/finished.png" alt="Finished test with streaming and gaming ratings and estimated transfer times" width="76%">
</p>

Riptide saves each successful test on your computer, even if you leave it unnamed.
`Esc` discards just the name. You can press `s` again to rename the result once it's saved.
To share the numbers, press `y` to copy a short summary like `↓342 ↑85 11ms`.

<p align="center"><img src="assets/divider.svg" width="100%" alt=""></p>

## Bandwidth monitor

To see how much traffic a download or video call generates, run `riptide --mode monitor`.
The graphs show what your computer is already sending and receiving. Watching them doesn't use extra bandwidth.

<p align="center">
  <img src="assets/bandwidth.png" alt="Live upload and download graphs with the active apps panel open" width="76%">
</p>

Press `a` to see which apps have network sockets open. The number beside each app is a socket count, not its download speed.
Press `p` to pause the graphs or `r` to reset the session totals and peaks.

For a one-off latency check, press `l`. This opens a TCP connection to `1.1.1.1:443` or `8.8.8.8:443`.
The monitor never runs this check on its own.

<details>
<summary>Watch one connection, including a VPN</summary>

Set `RIPTIDE_INTERFACE` to the exact name of the interface you want to watch.
For example, to watch just `eth0` on Linux:

```sh
RIPTIDE_INTERFACE=eth0 riptide --mode monitor
```

You can also pick a tunnel such as `utun2` on macOS, a container interface or a Windows adapter alias such as `Wi-Fi`.

By default, Riptide watches physical adapters on Linux and Windows and active `en` interfaces such as `en0` on macOS.
That way, traffic through a VPN usually gets counted once rather than once for the tunnel and again for the adapter.
If Riptide can't read any matching counters, it tells you rather than showing zero traffic.

</details>

<details>
<summary>More shortcuts and command-line options</summary>

| Key | What it does |
| --- | --- |
| Arrow keys or `h` `j` `k` `l` | Move through menus, tabs and themes |
| `1` to `4` | Jump to a menu item or settings tab |
| `c` | Switch between Mbps, KB/s, MB/s and GB/s |
| `t` | Switch to a smaller header or back to the full one |
| `Esc` or `m` | Return to the menu from a test or the monitor |
| `q` or `Ctrl+C` | Quit |

Short on space? Run `riptide --mode monitor --compact` to start with a single-line header.

The interactive screens need a terminal for both input and output. You can use `--help`, `--version` and `--list-themes` in scripts without opening the database.
The main menu checks GitHub Releases once per session. If you start in the monitor, that check waits until you open the menu.

</details>

<p align="center"><img src="assets/divider.svg" width="100%" alt=""></p>

## Themes

Open **Settings** or run `riptide --mode settings`. Press `/` to search the 20 themes.
Move through the list to preview the colors, then press `Enter` to keep the one you like.

<p align="center">
  <img src="assets/settings.png" alt="Theme picker with a live preview" width="76%">
</p>

<p align="center">
  <img src="assets/palettes.svg" alt="Color swatches for all 20 themes" width="100%">
</p>

Already know the name? `riptide --theme tokyo` switches to Tokyo and remembers it next time.
Run `riptide --list-themes` for the full list.

<p align="center"><img src="assets/divider.svg" width="100%" alt=""></p>

## History and settings

You can clear your speed test history in **Settings** without losing your theme.
Riptide keeps both in a local SQLite database:

| OS | Path |
|----|------|
| Linux | `$XDG_CONFIG_HOME/riptide/riptide.db` if absolute, otherwise `~/.config/riptide/riptide.db` |
| macOS | `~/Library/Application Support/riptide/riptide.db` |
| Windows | `%AppData%\riptide\riptide.db` |

## Uninstall

Quit Riptide first. If you used one of the install scripts, run the matching uninstaller.
It removes the copy it installed and any `PATH` entry it added. **Your history and settings stay on disk.**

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

To delete your history and settings too, add `--purge` on Linux or macOS, or `-Purge` on Windows.
This removes the database and its SQLite companion files, leaving unrelated files alone.

If you used a package manager, uninstall Riptide through that manager.
For a Go or manual install, remove the `riptide` binary from the folder you installed it in and undo any `PATH` changes you made.

<details>
<summary>If an install stopped halfway or the script won't remove a copy</summary>

The scripts keep a receipt in Riptide's config folder. They check the binary against that receipt before replacing or removing it, even if it isn't on your `PATH`.
If you have an older copy without a receipt, move it aside or uninstall it first.

After an interrupted upgrade, run the installer again with the same folder or run the uninstaller.
During recovery, the scripts recognize both the old and new versions by their checksums. If a `PATH` edit was interrupted, check the entry yourself. The scripts leave it alone.

Use `--dir DIR` or `-InstallDir DIR` to check the install location before removal.
For unattended removal, pass `--yes` or `-Yes`.

</details>

## License

[MIT](LICENSE)

<p align="center">
  <img src="assets/footer.svg" alt="Riptide — Measure the wave" width="100%">
</p>
