# Riptide installer for Windows (PowerShell 5.1+).
# Usage:
#   irm https://raw.githubusercontent.com/Foxemsx/riptide/main/install.ps1 | iex
#   .\install.ps1 [-Version v2.0.0] [-InstallDir C:\path\to\bin] [-NoPath]

[CmdletBinding()]
param(
    [string]$Version = $env:RIPTIDE_VERSION,
    [string]$InstallDir = $(if ($env:RIPTIDE_INSTALL_DIR) { $env:RIPTIDE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "riptide\bin" }),
    [switch]$NoPath
)

$ErrorActionPreference = "Stop"
$Repo = "Foxemsx/riptide"
$BinName = "riptide.exe"

function Write-Step([string]$Msg) { Write-Host "==> " -ForegroundColor Cyan -NoNewline; Write-Host $Msg }
function Write-Ok([string]$Msg)   { Write-Host "[ok] " -ForegroundColor Green -NoNewline; Write-Host $Msg }

function Get-Arch {
    $arch = $env:PROCESSOR_ARCHITECTURE
    switch ($arch) {
        "AMD64" { return "amd64" }
        "ARM64" { return "arm64" }
        default { throw "Unsupported Windows architecture: $arch (supported: AMD64, ARM64)" }
    }
}

function Resolve-LatestVersion {
    $headers = @{ "Accept" = "application/vnd.github+json"; "User-Agent" = "riptide-installer" }
    $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers $headers
    return $rel.tag_name
}

$arch = Get-Arch
Write-Host ""
Write-Host "riptide installer " -ForegroundColor Cyan -NoNewline
Write-Host "(windows/$arch)" -ForegroundColor DarkGray
Write-Host ""

if (-not $Version) {
    $Version = Resolve-LatestVersion
}
if (-not $Version) {
    throw "Could not determine the latest release version."
}

$archive = "riptide-windows-$arch.zip"
$baseUrl = "https://github.com/$Repo/releases/download/$Version"
$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("riptide-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

try {
    $zipPath = Join-Path $tmpDir $archive
    Write-Step "Downloading riptide $Version (windows/$arch)..."
    Invoke-WebRequest -Uri "$baseUrl/$archive" -OutFile $zipPath -UseBasicParsing

    $checksumPath = Join-Path $tmpDir "checksums.txt"
    try {
        Invoke-WebRequest -Uri "$baseUrl/checksums.txt" -OutFile $checksumPath -UseBasicParsing
        $line = Get-Content $checksumPath | Where-Object { $_ -match "\s+\*?$([regex]::Escape($archive))$" } | Select-Object -First 1
        if ($line) {
            $expected = ($line -split '\s+')[0].ToLowerInvariant()
            $actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
            if ($actual -ne $expected) {
                throw "Checksum mismatch for $archive (expected $expected, got $actual)"
            }
            Write-Ok "Verified SHA-256 checksum"
        }
    } catch {
        if ($_.Exception.Message -like "Checksum mismatch*") { throw }
    }

    $extractDir = Join-Path $tmpDir "extract"
    Expand-Archive -Path $zipPath -DestinationPath $extractDir -Force
    $exe = Get-ChildItem -Path $extractDir -Recurse -Filter $BinName | Select-Object -First 1
    if (-not $exe) {
        throw "Archive did not contain $BinName"
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $dest = Join-Path $InstallDir $BinName
    Copy-Item -Path $exe.FullName -Destination $dest -Force

    if (-not $NoPath) {
        $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
        $entries = @()
        if ($userPath) { $entries = $userPath -split ';' | Where-Object { $_ -ne '' } }
        if ($entries -notcontains $InstallDir) {
            $newPath = ($entries + $InstallDir) -join ';'
            [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
            Write-Ok "Added $InstallDir to user PATH"
        }
        if (($env:Path -split ';') -notcontains $InstallDir) {
            $env:Path = "$InstallDir;$env:Path"
        }
    }

    $verOut = & $dest --version 2>$null
    if (-not $verOut) { $verOut = "riptide $Version" }
    Write-Host ""
    Write-Ok "Installed $verOut to $dest"
    Write-Host ""
    Write-Host "Run " -NoNewline
    Write-Host "riptide" -ForegroundColor White -NoNewline
    Write-Host " to launch (open a new terminal if PATH just updated)."
    Write-Host ""
} finally {
    Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
