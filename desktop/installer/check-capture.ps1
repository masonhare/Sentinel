# Exit codes consumed by the native installer's Requirements page.
param([string]$ProgramFilesRoot = $env:ProgramFiles, [string]$WindowsRoot = $env:SystemRoot)
$ErrorActionPreference = 'Stop'
$dumpcap = Join-Path $ProgramFilesRoot 'Wireshark\dumpcap.exe'
if (!(Test-Path -LiteralPath $dumpcap -PathType Leaf)) { exit 1 }
$driver = Join-Path $WindowsRoot 'System32\drivers\npcap.sys'
$library = Join-Path $WindowsRoot 'System32\Npcap\wpcap.dll'
if (!(Test-Path -LiteralPath $driver -PathType Leaf) -or !(Test-Path -LiteralPath $library -PathType Leaf)) { exit 2 }
try {
    $interfaces = @(& $dumpcap -D 2>&1)
    if ($LASTEXITCODE -ne 0 -or !($interfaces -match '\\Device\\NPF_')) { exit 3 }
} catch { exit 3 }
exit 0
