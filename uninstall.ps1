[CmdletBinding()]
param([string]$InstallDir = $env:RIPTIDE_INSTALL_DIR, [switch]$Purge, [switch]$Yes)
$ErrorActionPreference = 'Stop'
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
$cfg = Join-Path $env:APPDATA 'riptide'
$receipt = Join-Path $cfg 'install.json'
Check-Plain $receipt
$r = $null
if ([IO.File]::Exists($receipt)) {
    if ((Get-Item -LiteralPath $receipt).Length -gt 16384) { throw 'Oversized receipt' }
    $r = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
    if ($r.dir -isnot [string] -or $r.dir -notmatch '^[A-Za-z]:\\' -or $r.dir -match '[;%\x00-\x1f]' -or
        [IO.Path]::GetFullPath($r.dir) -cne $r.dir -or $r.digest -isnot [string] -or $r.digest -notmatch '\A[0-9a-f]{64}\z' -or $r.pathAdded -isnot [bool]) { throw 'Invalid installer receipt' }
    if ($null -ne $r.previousDigest -and ($r.previousDigest -isnot [string] -or $r.previousDigest -notmatch '\A[a-f0-9]{64}\z')) { throw 'Invalid previous digest' }
    if ($null -ne $r.pathPending -and ($r.pathPending -isnot [bool] -or $r.pathAdded)) { throw 'Invalid PATH transaction state' }
    if ($r.pathPending) { Write-Warning "Interrupted PATH change: inspect $($r.dir) manually. Not editing user PATH." }
    if ($InstallDir -and [IO.Path]::GetFullPath($InstallDir).TrimEnd('\') -ne $r.dir) { throw '-InstallDir does not match receipt' }
    $dest = Join-Path $r.dir 'riptide.exe'
    Check-Plain $dest
    if (Test-Path -LiteralPath $dest) {
        $observed = (Get-FileHash -LiteralPath $dest).Hash
        if (!$observed -or ($observed -ne $r.digest -and $observed -ne $r.previousDigest)) { throw 'Installed binary changed; inspect before uninstalling' }
    }
    Write-Host "Installer-owned binary: $dest"
} else {
    Write-Host 'No receipt. Use your package manager or remove a manual/Go install yourself.'
    if (!$Purge) { throw 'No installer-owned binary' }
}
if ($Purge) { Write-Host "Remove riptide.db and SQLite sidecars from $cfg" }
if (!$Yes) {
    if ([Console]::IsInputRedirected) { throw 'Noninteractive uninstall requires -Yes' }
    if ((Read-Host 'Proceed? [y/N]') -notin @('y','yes')) { return }
}
if ($r) {
    if ($r.pathAdded) {
        $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
        if ($key) {
            try {
                $raw = $key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames')
                $entries = @($raw -split ';')
                if (@($entries | Where-Object { $_ -ceq $r.dir }).Count -eq 1) {
                    $value = @($entries | Where-Object { $_ -cne $r.dir }) -join ';'
                    $key.SetValue('Path', $value, $key.GetValueKind('Path'))
                    Notify-EnvChange
                }
            } finally { $key.Dispose() }
        }
    }
    [IO.File]::Delete($dest)
    [IO.File]::Delete($receipt)
}
if ($Purge -and [IO.Directory]::Exists($cfg)) {
    foreach ($suffix in '', '-wal', '-shm', '-journal') {
        $file = Join-Path $cfg "riptide.db$suffix"
        Check-Plain $file
        [IO.File]::Delete($file)
    }
    if (![IO.Directory]::GetFileSystemEntries($cfg).Count) { [IO.Directory]::Delete($cfg) }
}
Write-Host 'Done.'
