# Standalone PowerShell 5.1+ installer. Requires the Windows curl.exe.
[CmdletBinding()]
param(
    [string]$Version = $env:RIPTIDE_VERSION,
    [string]$InstallDir = $(if ($env:RIPTIDE_INSTALL_DIR) { $env:RIPTIDE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'riptide\bin' }),
    [switch]$NoPath
)
$ErrorActionPreference = 'Stop'
function Fetch([string]$Url, [string]$File, [int]$Limit) {
    & curl.exe --proto '=https' --proto-redir '=https' -fsSL --max-redirs 5 --connect-timeout 10 --max-time 120 --max-filesize $Limit -o $File $Url
    if ($LASTEXITCODE -ne 0) { throw "Download failed: $Url" }
    if ((Get-Item -LiteralPath $File).Length -gt $Limit) { throw 'Download too large' }
}
function Notify-EnvChange {
    try {
        if (-not ('RiptideNativeEnv' -as [type])) {
            Add-Type -Namespace '' -Name RiptideNativeEnv -MemberDefinition '[DllImport("user32.dll", CharSet=CharSet.Unicode, SetLastError=true)] public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);'
        }
        $res = [UIntPtr]::Zero
        [void][RiptideNativeEnv]::SendMessageTimeout([IntPtr]0xffff, 0x001A, [UIntPtr]::Zero, 'Environment', 2, 2000, [ref]$res)
    } catch {}
}
function Check-Plain([string]$Path) {
    for ($p = $Path; $p; $p = [IO.Path]::GetDirectoryName($p)) {
        $item = Get-Item -Force -LiteralPath $p -ErrorAction SilentlyContinue
        if ($item -and ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) { throw "Refusing reparse point: $p" }
    }
}
if ($InstallDir -notmatch '^[A-Za-z]:[\\/]' -or $InstallDir -match '[;%\x00-\x1f]') { throw 'Expected an absolute local install directory' }
$InstallDir = [IO.Path]::GetFullPath($InstallDir).TrimEnd('\')
if ($InstallDir.Length -lt 3) { throw 'Choose a directory below the drive root' }
$dest = Join-Path $InstallDir 'riptide.exe'
$cfg = Join-Path $env:APPDATA 'riptide'
$receipt = Join-Path $cfg 'install.json'
Check-Plain $dest
Check-Plain $receipt
$added = $false
$observed = $null
$old = $null
$stage = $null
$state = $null
if ([IO.File]::Exists($receipt)) {
    if ((Get-Item -LiteralPath $receipt).Length -gt 16384) { throw 'Oversized receipt' }
    $old = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
    if ($old.dir -isnot [string] -or $old.dir -cne $InstallDir -or $old.digest -isnot [string] -or $old.digest -notmatch '\A[a-f0-9]{64}\z' -or $old.pathAdded -isnot [bool]) { throw 'Invalid receipt or different installation directory' }
    if ($null -ne $old.previousDigest -and ($old.previousDigest -isnot [string] -or $old.previousDigest -notmatch '\A[a-f0-9]{64}\z')) { throw 'Invalid previous digest' }
    if ($null -ne $old.pathPending -and ($old.pathPending -isnot [bool] -or $old.pathAdded)) { throw 'Invalid PATH transaction state' }
    if ($old.pathPending) { Write-Warning "Interrupted PATH change: inspect $InstallDir manually. Existing entries will not be claimed." }
    $added = $old.pathAdded
}
if (Test-Path -LiteralPath $dest) {
    $observed = (Get-FileHash -LiteralPath $dest).Hash
    if (!$old -or !$observed -or ($observed -ne $old.digest -and $observed -ne $old.previousDigest)) { throw "Refusing to replace unowned or changed $dest" }
}
switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { $arch = 'amd64' }; 'ARM64' { $arch = 'arm64' }; default { throw 'Unsupported architecture' }
}
$tmp = [IO.Directory]::CreateDirectory((Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()))).FullName
try {
    if (!$Version) {
        $api = Join-Path $tmp 'release'
        Fetch 'https://api.github.com/repos/Foxems/riptide/releases/latest' $api 1048576
        $Version = ([IO.File]::ReadAllText($api) | ConvertFrom-Json).tag_name
    }
    if ($Version -notmatch '\A[A-Za-z0-9][A-Za-z0-9._+-]{0,127}\z') { throw 'Invalid release tag' }
    $stem = "riptide-windows-$arch"
    $archive = "$stem.zip"
    $base = "https://github.com/Foxems/riptide/releases/download/$Version"
    $zip = Join-Path $tmp 'archive'
    $manifest = Join-Path $tmp 'checksums'
    Fetch "$base/$archive" $zip 134217728
    Fetch "$base/checksums.txt" $manifest 65536
    $name = [regex]::Escape($archive)
    $lines = @([IO.File]::ReadAllLines($manifest) | Where-Object { $_ -cmatch "(^|\s)\*?$name\s*$" })
    if ($lines.Count -ne 1 -or $lines[0] -cnotmatch "^([a-fA-F0-9]{64})\s+\*?$name\s*$") { throw 'Missing, invalid or duplicate SHA-256 checksum' }
    $expected = $Matches[1]
    if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $expected) { throw 'Checksum mismatch' }
    [void][IO.Directory]::CreateDirectory($InstallDir)
    [void][IO.Directory]::CreateDirectory($cfg)
    $stage = Join-Path $InstallDir ([guid]::NewGuid())
    $state = Join-Path $cfg ([guid]::NewGuid())
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $reader = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        $entry = $reader.GetEntry("$stem/riptide.exe")
        if (!$entry -or !$entry.Length) { throw 'Missing executable' }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $stage)
    } finally { $reader.Dispose() }
    $digest = (Get-FileHash -LiteralPath $stage -Algorithm SHA256).Hash
    function Record([string]$Previous, [switch]$PendingPath) {
        $data = @{dir=$InstallDir; digest=$digest; pathAdded=$added}
        if ($Previous) { $data.previousDigest = $Previous }
        if ($PendingPath) { $data.pathPending = $true }
        [IO.File]::WriteAllText($state, ($data | ConvertTo-Json))
        if ([IO.File]::Exists($receipt)) { [IO.File]::Replace($state, $receipt, [NullString]::Value) } else { [IO.File]::Move($state, $receipt) }
    }
    # Prepare ownership before publishing the executable. Until finalization
    # either the previously observed or staged bytes can legitimately be there.
    $transition = if ($digest -ne $observed) { $observed }
    Record -Previous $transition
    Check-Plain $dest
    if ($observed) {
        if ((Get-FileHash -LiteralPath $dest).Hash -ne $observed) { throw 'Installed binary changed during download' }
        [IO.File]::Replace($stage, $dest, [NullString]::Value)
    } else {
        [IO.File]::Move($stage, $dest)
    }
    if ($transition) { Record }
    if (!$NoPath -and !$added) {
        $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
        try {
            $raw = $key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames')
            if (($raw -split ';') -notcontains $InstallDir) {
                $kind = if ($null -eq $raw) { 'ExpandString' } else { $key.GetValueKind('Path') }
                $value = if ($raw) { "$raw;$InstallDir" } else { $InstallDir }
                Record -PendingPath
                if ($key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames') -cne $raw) { throw 'User PATH changed; retry' }
                $key.SetValue('Path', $value, $kind)
                $added = $true
                Record
                Notify-EnvChange
            }
        } finally { $key.Dispose() }
    }
    Write-Host "Installed $dest. Open a new terminal window and run 'riptide'."
} finally {
    if ($stage) { [IO.File]::Delete($stage) }
    if ($state) { [IO.File]::Delete($state) }
    [IO.Directory]::Delete($tmp, $true)
}
