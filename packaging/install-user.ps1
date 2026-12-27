# Install the unpacked build for the current user without changing monitoring data.
[CmdletBinding()]
param(
    [string] $InstallRoot = (Join-Path $env:LOCALAPPDATA 'Programs\SteadyNet'),
    [string] $ShortcutDirectory = [Environment]::GetFolderPath('Programs')
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
function Get-NerviskDigest([string] $FilePath) {
    $stream = [System.IO.File]::OpenRead($FilePath)
    try {
        $hash = [System.Security.Cryptography.SHA256]::Create()
        try {
            return [Convert]::ToBase64String($hash.ComputeHash($stream))
        } finally {
            $hash.Dispose()
        }
    } finally {
        $stream.Dispose()
    }
}
$revision = (Get-Content -LiteralPath (Join-Path $PSScriptRoot 'REVISION') -Raw).Trim()
if ($revision -cnotmatch '^[0-9a-f]{40}$') { throw 'Invalid build revision.' }
$label = '0.2.0-dev-' + $revision.Substring(0, 10)
$destination = Join-Path ([System.IO.Path]::GetFullPath($InstallRoot)) $label
$shortcut = Join-Path ([System.IO.Path]::GetFullPath($ShortcutDirectory)) ("Nervisk " + $label + ".lnk")
$files = @('SteadyNet.exe', 'steadynetd.exe', 'steadyctl.exe', 'REVISION', 'LICENSE', 'THIRD_PARTY.txt',
    'docs\QUICKSTART.md', 'docs\MANAGEMENT.md', 'docs\INTEGRATIONS.md', 'docs\openapi.yaml', 'docs\foundation\PROFILES.md')
foreach ($name in $files) {
    if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot $name) -PathType Leaf)) {
        throw "Unpack the complete archive. Missing $name."
    }
}
if ((Test-Path -LiteralPath $destination) -or (Test-Path -LiteralPath $shortcut)) {
    throw 'This revision or its shortcut is already installed. No files were replaced.'
}
$null = [System.IO.Directory]::CreateDirectory((Split-Path -Parent $shortcut))
$null = [System.IO.Directory]::CreateDirectory((Join-Path $destination 'docs\foundation'))
foreach ($name in $files) {
    $sourcePath = Join-Path $PSScriptRoot $name
    $targetPath = Join-Path $destination $name
    [System.IO.File]::Copy($sourcePath, $targetPath, $false)
    if ((Get-NerviskDigest $sourcePath) -cne (Get-NerviskDigest $targetPath)) {
        throw "Copy check failed for $name."
    }
}
$shell = New-Object -ComObject WScript.Shell
$link = $shell.CreateShortcut($shortcut)
$link.TargetPath = Join-Path $destination 'SteadyNet.exe'
$link.WorkingDirectory = $destination
$link.Description = 'Nervisk network monitor'
$link.Save()
Write-Output "Installed $destination"
Write-Output "Start menu shortcut $shortcut"
Write-Output 'Stop any earlier service and back up your data before starting a newer version.'
