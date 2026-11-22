# Capture-helper diagnostics and standalone capture. Normal use: start.cmd manages the portal and collector.
[CmdletBinding()]
param(
    [string]$Interface,
    [string]$CapturePath,
    [string]$DumpcapPath = "$env:ProgramFiles\Wireshark\dumpcap.exe",
    [switch]$ListInterfaces,
    [switch]$CheckOnly,
    [switch]$AsJson
)
$ErrorActionPreference = 'Stop'
Import-Module (Join-Path $PSScriptRoot 'LiveCapture.psm1') -Force

if (!(Test-Path -LiteralPath $DumpcapPath -PathType Leaf)) {
    throw 'dumpcap.exe was not found. Install Wireshark/Npcap or specify -DumpcapPath.'
}
$lines = @(& $DumpcapPath -D)
if ($LASTEXITCODE -ne 0) { throw 'Could not list capture interfaces. Check Wireshark/Npcap installation and permissions.' }
$captureInterfaces = @(ConvertFrom-DumpcapInterfaces -Lines $lines)
if ($ListInterfaces) { $lines | Write-Output; return }

$adapters = @(); $routes = @(); $ipInterfaces = @()
if (!$Interface) {
    $adapters = @(Get-NetAdapter -Physical)
    $routes = @(Get-NetRoute -PolicyStore ActiveStore | Where-Object { $_.DestinationPrefix -in @('0.0.0.0/0', '::/0') })
    $ipInterfaces = @(Get-NetIPInterface -PolicyStore ActiveStore)
}
$selected = Select-LiveCaptureAdapter -Adapters $adapters -Routes $routes -IPInterfaces $ipInterfaces -CaptureInterfaces $captureInterfaces -Override $Interface
if ($AsJson) { $selected | ConvertTo-Json -Compress; return }
Write-Host "Selected adapter: $($selected.Description) (dumpcap $($selected.Number))"
if ($CheckOnly) { return }

if (!$CapturePath) {
    $name = 'live-capture-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '-' + [guid]::NewGuid().ToString('N').Substring(0,8) + '.pcap'
    $captureDirectory = Join-Path (Split-Path -Parent $PSScriptRoot) '.sentinel/live/captures/manual'
    New-Item -ItemType Directory -Path $captureDirectory -Force | Out-Null
    $CapturePath = Join-Path $captureDirectory $name
}
$CapturePath = [System.IO.Path]::GetFullPath($CapturePath)
if (Test-Path -LiteralPath $CapturePath) { throw 'Capture file already exists. Choose a new -CapturePath to avoid overwriting it.' }
if (!(Test-Path -LiteralPath (Split-Path -Parent $CapturePath) -PathType Container)) { throw 'Capture output directory does not exist.' }
Write-Host "Paste this capture path in the backend terminal: $CapturePath"
Write-Host 'Capturing until Ctrl+C. Keep this terminal running.'
& $DumpcapPath -i $selected.Device -F pcap -p -s 65535 -w $CapturePath
if ($LASTEXITCODE -ne 0) { throw "dumpcap stopped with exit code $LASTEXITCODE. Check capture permissions and adapter availability." }
