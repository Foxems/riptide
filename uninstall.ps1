# Riptide uninstaller for Windows (PowerShell 5.1+).
# Usage:
#   irm https://raw.githubusercontent.com/Foxemsx/riptide/main/uninstall.ps1 | iex
#   .\uninstall.ps1 [-Purge] [-Yes]

[CmdletBinding()]
param(
    [switch]$Purge,
    [switch]$Yes
)

$ErrorActionPreference = "Stop"

function Write-Step([string]$Msg) { Write-Host "==> " -ForegroundColor Cyan -NoNewline; Write-Host $Msg }
function Write-Ok([string]$Msg)   { Write-Host "[ok] " -ForegroundColor Green -NoNewline; Write-Host $Msg }

$defaultDir = Join-Path $env:LOCALAPPDATA "riptide\bin"
$candidates = New-Object System.Collections.Generic.List[string]

$cmd = Get-Command riptide -ErrorAction SilentlyContinue
if ($cmd -and $cmd.Source -and (Test-Path $cmd.Source)) {
    $candidates.Add($cmd.Source)
}
foreach ($p in @(
    (Join-Path $defaultDir "riptide.exe"),
    (Join-Path $env:USERPROFILE "go\bin\riptide.exe")
)) {
    if ((Test-Path $p) -and -not ($candidates -contains $p)) {
        $candidates.Add($p)
    }
}

$dataDir = Join-Path $env:APPDATA "riptide"

Write-Host ""
Write-Host "riptide uninstaller" -ForegroundColor Cyan
Write-Host ""

if ($candidates.Count -eq 0 -and -not (Test-Path $dataDir)) {
    Write-Step "riptide does not appear to be installed."
    exit 0
}

if ($candidates.Count -gt 0) {
    Write-Host "Binaries to remove:"
    foreach ($b in $candidates) { Write-Host "  - $b" }
}
if ($Purge -and (Test-Path $dataDir)) {
    Write-Host "Config and history to remove:"
    Write-Host "  - $dataDir"
}
Write-Host ""

if (-not $Yes) {
    $ans = Read-Host "Proceed with uninstall? [y/N]"
    if ($ans -notin @("y", "Y", "yes", "YES")) {
        Write-Step "Uninstall cancelled."
        exit 0
    }
}

foreach ($b in $candidates) {
    Remove-Item -Path $b -Force
    Write-Ok "Removed $b"
}

$installRoot = Join-Path $env:LOCALAPPDATA "riptide"
if ((Test-Path $defaultDir) -and ((Get-ChildItem $defaultDir -Force | Measure-Object).Count -eq 0)) {
    Remove-Item -Path $defaultDir -Force
}
if ((Test-Path $installRoot) -and ((Get-ChildItem $installRoot -Force | Measure-Object).Count -eq 0)) {
    Remove-Item -Path $installRoot -Force
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath) {
    $entries = $userPath -split ';' | Where-Object { $_ -ne '' -and $_ -ne $defaultDir }
    $cleaned = $entries -join ';'
    if ($cleaned -ne $userPath) {
        [Environment]::SetEnvironmentVariable("Path", $cleaned, "User")
        Write-Ok "Removed $defaultDir from user PATH"
    }
}

if ($Purge) {
    if (Test-Path $dataDir) {
        Remove-Item -Path $dataDir -Recurse -Force
        Write-Ok "Removed config and database ($dataDir)"
    }
} elseif (Test-Path $dataDir) {
    Write-Host ""
    Write-Host "Kept config and history at: $dataDir" -ForegroundColor DarkGray
    Write-Host "Re-run with -Purge to remove saved data as well." -ForegroundColor DarkGray
}

Write-Host ""
Write-Ok "riptide uninstalled."
Write-Host ""
