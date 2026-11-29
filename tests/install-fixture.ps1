# Offline fixture. Every invocation uses a checked TEMP copy with an in-memory
# substitute for the registry root, including invocations with -NoPath.
$ErrorActionPreference = 'Stop'

class RiptideFixtureHive {
    [string]$Value
    [string]$Fault
    [int]$Opens
    [int]$Writes
    [int]$ReadsBeforeExternalEdit

    [object]CreateSubKey([string]$subkey) {
        if ($subkey -cne 'Environment') { throw "Unexpected subkey: $subkey" }
        $this.Opens++
        return $this
    }
    [object]OpenSubKey([string]$subkey, [bool]$writable) {
        if (!$writable) { throw 'Expected writable fixture key' }
        return $this.CreateSubKey($subkey)
    }
    [string]GetValue([string]$name, [object]$fallback, [string]$options) {
        if ($name -cne 'Path' -or $options -cne 'DoNotExpandEnvironmentNames') { throw 'Expected raw PATH read' }
        if ($this.ReadsBeforeExternalEdit -gt 0) {
            $this.ReadsBeforeExternalEdit--
            if ($this.ReadsBeforeExternalEdit -eq 0) { $this.Value += ';C:\external' }
        }
        return $this.Value
    }
    [string]GetValueKind([string]$name) {
        if ($name -cne 'Path') { throw "Unexpected value: $name" }
        return 'ExpandString'
    }
    [void]SetValue([string]$name, [string]$value, [string]$kind) {
        if ($name -cne 'Path' -or $kind -cne 'ExpandString') { throw 'Unexpected PATH value kind' }
        if ($this.Fault -eq 'before') { throw 'Fixture PATH fault before mutation' }
        $this.Value = $value
        $this.Writes++
        if ($this.Fault -eq 'after') { throw 'Fixture PATH fault after mutation' }
    }
    [void]Dispose() {}
}

$repo = Split-Path -Parent $PSScriptRoot
$before = @{}
foreach ($name in 'APPDATA', 'LOCALAPPDATA', 'RIPTIDE_INSTALL_DIR', 'PROCESSOR_ARCHITECTURE', 'TEMP', 'TMP') {
    $before[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
$tmp = [IO.Directory]::CreateDirectory((Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()))).FullName
try {
    $fixtureHive = [RiptideFixtureHive]::new()
    $rootRef = '[Microsoft.Win32.Registry]::CurrentUser'
    foreach ($scriptName in 'install.ps1', 'uninstall.ps1') {
        $source = [IO.File]::ReadAllText((Join-Path $repo $scriptName))
        if ([regex]::Matches($source, [regex]::Escape($rootRef)).Count -ne 1) { throw "Unexpected registry call sites in $scriptName" }
        $copy = $source.Replace($rootRef, '$fixtureHive')
        if ($copy -match 'Registry|HKCU:|HKEY_|reg\.exe|SetEnvironmentVariable|env:Path\b') { throw "Unsafe access left in $scriptName fixture" }
        [IO.File]::WriteAllText((Join-Path $tmp $scriptName), $copy)
    }
    $installCopy = Join-Path $tmp 'install.ps1'
    $uninstallCopy = Join-Path $tmp 'uninstall.ps1'
    $env:TEMP = $tmp
    $env:TMP = $tmp
    $env:APPDATA = Join-Path $tmp 'roaming'
    $env:LOCALAPPDATA = Join-Path $tmp 'local'
    $env:RIPTIDE_INSTALL_DIR = Join-Path $tmp 'custom [bin]'
    $env:PROCESSOR_ARCHITECTURE = 'AMD64'
    $dir = [IO.Directory]::CreateDirectory((Join-Path $tmp 'payload')).FullName
    $binary = Join-Path $dir 'riptide.exe'
    [IO.File]::WriteAllText($binary, 'fixture bytes - never execute')
    $zipFixture = Join-Path $tmp 'fixture.zip'
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    function Package-Fixture {
        [IO.File]::Delete($zipFixture)
        $z = [IO.Compression.ZipFile]::Open($zipFixture, 'Create')
        try { [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($z, $binary, 'riptide-windows-amd64/riptide.exe') } finally { $z.Dispose() }
        return "$( (Get-FileHash -LiteralPath $zipFixture).Hash )  riptide-windows-amd64.zip"
    }
    $sumLine = Package-Fixture
    # Shadow the executable without changing the process or user PATH.
    function curl.exe {
        $out = $args[[array]::IndexOf($args, '-o') + 1]
        if ($args[-1] -like '*/checksums.txt') {
            [IO.File]::WriteAllText($out, $manifestText)
        } elseif ($args[-1] -like '*/riptide-windows-amd64.zip') {
            [IO.File]::Copy($zipFixture, $out)
        } else { throw 'unexpected fixture URL' }
        $global:LASTEXITCODE = 0
    }
    function Install-Fixture([switch]$WithPath) {
        if ((Get-Command curl.exe).CommandType -ne 'Function') { throw 'Fixture download stub is not active' }
        & $installCopy -NoPath:(!$WithPath) -Version v1.2.3
    }
    $dest = Join-Path $env:RIPTIDE_INSTALL_DIR 'riptide.exe'
    foreach ($manifestText in @('', 'bad  riptide-windows-amd64.zip', "$sumLine`n$sumLine", ('0'*64 + '  riptide-windows-amd64.zip'))) {
        $failed = $false
        try { Install-Fixture } catch { $failed = $true }
        if (!$failed -or (Test-Path -LiteralPath $dest)) { throw 'Verification failed open' }
    }
    $manifestText = $sumLine
    $cfg = Join-Path $env:APPDATA 'riptide'
    $receipt = Join-Path $cfg 'install.json'
    # A directory can't be atomically replaced by the first receipt.
    [void][IO.Directory]::CreateDirectory($receipt)
    $failed = $false
    try { Install-Fixture } catch { $failed = $true }
    if (!$failed -or [IO.File]::Exists($dest)) { throw 'First receipt failure published an unowned binary' }
    [IO.Directory]::Delete($receipt)
    Install-Fixture
    Install-Fixture
    if ([IO.File]::ReadAllText($dest) -cne [IO.File]::ReadAllText($binary)) { throw 'Wrong installed content' }
    $first = [IO.File]::ReadAllText($dest)
    [IO.File]::WriteAllText($binary, 'updated fixture bytes')
    $manifestText = Package-Fixture
    # Deny deletion/replacement, but permit reading/hashing. First interrupt
    # receipt preparation, then interrupt binary replacement after preparation.
    foreach ($locked in $receipt, $dest) {
        $handle = [IO.File]::Open($locked, 'Open', 'Read', 'Read')
        try {
            $failed = $false
            try { Install-Fixture } catch { $failed = $true }
            if (!$failed) { throw "Expected failed publication with $locked locked" }
        } finally { $handle.Dispose() }
        if ([IO.File]::ReadAllText($dest) -cne $first) { throw 'Interrupted publication modified original binary' }
    }
    $intent = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
    if ($intent.previousDigest -ne (Get-FileHash -LiteralPath $dest).Hash -or $intent.digest -ne (Get-FileHash -LiteralPath $binary).Hash) { throw 'Invalid recovery state' }
    [IO.File]::WriteAllText($dest, 'user replacement')
    $failed = $false
    try { Install-Fixture } catch { $failed = $true }
    if (!$failed -or [IO.File]::ReadAllText($dest) -cne 'user replacement') { throw 'Recovery clobbered changed binary' }
    [IO.File]::WriteAllText($dest, $first)
    Install-Fixture
    $final = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
    if ($final.previousDigest -or $final.digest -ne (Get-FileHash -LiteralPath $dest).Hash -or [IO.File]::ReadAllText($dest) -cne 'updated fixture bytes') { throw 'Retry did not finalize update' }
    $extra = Join-Path $cfg 'unknown.txt'
    $db = Join-Path $cfg 'riptide.db'
    [IO.File]::WriteAllText($extra, 'keep')
    [IO.File]::WriteAllText($db, 'placeholder')
    if ($final.pathAdded -ne $false -or $fixtureHive.Opens -ne 0) { throw '-NoPath unexpectedly accessed PATH' }
    & $uninstallCopy -Purge -Yes
    if ([IO.File]::Exists($dest) -or [IO.File]::Exists($db) -or ![IO.File]::Exists($extra)) { throw 'Unexpected removal set' }
    # Fault on either side of the surrogate write. Both must leave a
    # recoverable binary and an explicitly *unconfirmed* PATH receipt.
    function Interrupt-PathWrite([string]$when) {
        $fixtureHive.Fault = $when
        try {
            Install-Fixture -WithPath
            throw 'Expected a fixture PATH fault'
        } catch {
            if ($_.Exception.ToString() -notlike "*Fixture PATH fault $when mutation*") { throw }
        } finally { $fixtureHive.Fault = '' }
        $r = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
        if ($r.pathPending -ne $true -or $r.pathAdded -ne $false -or $r.digest -ne (Get-FileHash -LiteralPath $dest).Hash) { throw 'Missing recoverable PATH intent' }
    }

    $original = 'C:\one;;%OTHERBIN%\tools;C:\two'
    $added = "$original;$env:RIPTIDE_INSTALL_DIR"
    $fixtureHive.Value = $original
    $fixtureHive.ReadsBeforeExternalEdit = 2
    try {
        Install-Fixture -WithPath
        throw 'Expected concurrent PATH change to stop installation'
    } catch {
        if ($_.Exception.Message -cne 'User PATH changed; retry') { throw }
    }
    $r = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
    if ($fixtureHive.Value -cne "$original;C:\external" -or $fixtureHive.Writes -ne 0 -or $r.pathPending -ne $true -or $r.pathAdded -ne $false) {
        throw 'Concurrent PATH edit was lost or claimed'
    }
    & $uninstallCopy -Yes
    $fixtureHive.Value = $original
    Interrupt-PathWrite before
    if ($fixtureHive.Value -cne $original -or $fixtureHive.Writes -ne 0) { throw 'Failed mutation altered PATH' }
    Install-Fixture -WithPath
    $r = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
    if ($fixtureHive.Value -cne $added -or $fixtureHive.Writes -ne 1 -or $r.pathAdded -ne $true -or $r.pathPending) { throw 'Retry did not add and confirm exactly one entry' }
    $fixtureHive.Value += ';C:\later'
    & $uninstallCopy -Yes
    if ($fixtureHive.Value -cne "$original;C:\later" -or $fixtureHive.Writes -ne 2) { throw 'Uninstall did not preserve other entries' }

    foreach ($retry in $false, $true) {
        $fixtureHive.Value = $original
        Interrupt-PathWrite after
        $writes = $fixtureHive.Writes
        if ($fixtureHive.Value -cne $added) { throw 'Expected an ambiguous existing entry' }
        if ($retry) {
            Install-Fixture -WithPath
            $r = [IO.File]::ReadAllText($receipt) | ConvertFrom-Json
            if ($r.pathAdded -ne $false -or $r.pathPending) { throw 'Retry claimed ambiguous entry' }
        }
        $opens = $fixtureHive.Opens
        & $uninstallCopy -Yes
        if ($fixtureHive.Value -cne $added -or $fixtureHive.Opens -ne $opens -or $fixtureHive.Writes -ne $writes) { throw 'Uninstall touched unconfirmed PATH' }
        if ([IO.File]::Exists($dest) -or [IO.File]::Exists($receipt)) { throw 'Uninstall did not finish' }
    }
    Write-Host 'Windows installer and isolated PATH fixtures passed.'
} finally {
    foreach ($name in $before.Keys) {
        [Environment]::SetEnvironmentVariable($name, $before[$name], 'Process')
    }
    [IO.Directory]::Delete($tmp, $true)
}
