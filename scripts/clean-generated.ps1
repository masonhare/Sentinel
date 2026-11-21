param([Parameter(Mandatory=$true)][string]$Plan, [switch]$Apply)
$ErrorActionPreference = 'Stop'
$projectRoot = [IO.Path]::GetFullPath((Split-Path -Parent $PSScriptRoot)).TrimEnd('\','/')
$planData = Get-Content -LiteralPath $Plan -Raw | ConvertFrom-Json
if ($planData.root -ne $projectRoot) { throw 'Cleanup plan belongs to a different project.' }
$comparison = [StringComparison]::OrdinalIgnoreCase
function Resolve-ProjectPath([string]$relative) {
    $path = [IO.Path]::GetFullPath((Join-Path $projectRoot $relative))
    if (!$path.StartsWith($projectRoot + [IO.Path]::DirectorySeparatorChar,$comparison)) { throw "Cleanup path escapes project: $relative" }
    return $path
}
$protected = @('.git','.sentinel-portal','.sentinel/demo','.sentinel/public-tls','.sentinel/lan-auto-tls','.sentinel/tools','.sentinel/checks','.sentinel/logs','.sentinel/archive','.sentinel/legacy-demo','.sentinel/desktop-launch.json','.sentinel/public-https.json','.sentinel/duckdns-token.txt','.sentinel/desktop-live-key.txt','.sentinel/clinic-collector-key.txt','.sentinel/network-settings.json','.sentinel/collector-live.db','.sentinel/collector-demo.db','.sentinel/sentinel-portal.exe','.sentinel/sentinel-collector.exe','.sentinel/sentinel-domain-cert.exe') | ForEach-Object { Resolve-ProjectPath $_ }
$tracked = @(& git -C $projectRoot ls-files)
if ($LASTEXITCODE -ne 0) { throw 'Cannot verify tracked source files.' }
$processes = @(Get-CimInstance Win32_Process)
$targets = @()
foreach ($relative in $planData.delete) {
    $target = Resolve-ProjectPath $relative
    if (!(Test-Path -LiteralPath $target)) { continue }
    foreach ($keep in $protected) {
        if ($target -eq $keep -or $target.StartsWith($keep + [IO.Path]::DirectorySeparatorChar,$comparison) -or $keep.StartsWith($target + [IO.Path]::DirectorySeparatorChar,$comparison)) { throw "Protected data selected: $relative" }
    }
    $gitPrefix = $relative.Replace('\','/').TrimEnd('/')
    if (@($tracked | Where-Object { $_ -eq $gitPrefix -or $_.StartsWith($gitPrefix + '/') }).Count) { throw "Tracked project files selected: $relative" }
    $item = Get-Item -LiteralPath $target -Force
    if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { throw "Linked path refused: $relative" }
    if ($item.PSIsContainer -and @(Get-ChildItem -LiteralPath $target -Recurse -Force -Attributes ReparsePoint).Count) { throw "Linked descendant refused: $relative" }
    if (@($processes | Where-Object { $_.ProcessId -ne $PID -and (($_.ExecutablePath -and $_.ExecutablePath.StartsWith($target,$comparison)) -or ($_.CommandLine -and $_.CommandLine.IndexOf($target,$comparison) -ge 0)) }).Count) { throw "A running process still references: $relative" }
    $targets += [pscustomobject]@{Relative=$relative;Absolute=$target}
}
if (!$Apply) { Write-Output "Validated $($targets.Count) obsolete generated targets. Use -Apply to remove them."; return }
foreach ($move in $planData.move) {
    $source = Resolve-ProjectPath $move.source; $destination = Resolve-ProjectPath $move.destination
    if (!(Test-Path -LiteralPath $source -PathType Leaf)) { throw "Expected preserved file is missing: $($move.source)" }
    if (Test-Path -LiteralPath $destination) { throw "Preserved destination already exists: $($move.destination)" }
    New-Item -ItemType Directory -Path (Split-Path -Parent $destination) -Force | Out-Null
    Move-Item -LiteralPath $source -Destination $destination
}
foreach ($copy in $planData.copy) {
    $source = Resolve-ProjectPath $copy.source; $destination = Resolve-ProjectPath $copy.destination
    New-Item -ItemType Directory -Path (Split-Path -Parent $destination) -Force | Out-Null
    Copy-Item -LiteralPath $source -Destination $destination -Force
}
$removed = @()
foreach ($target in $targets) {
    # Recheck the resolved absolute boundary immediately before recursive removal.
    $verified = Resolve-ProjectPath $target.Relative
    if ($verified -ne $target.Absolute) { throw 'Cleanup target changed during execution.' }
    Remove-Item -LiteralPath $verified -Recurse -Force
    $removed += $target.Relative
}
$report = [ordered]@{completed=(Get-Date).ToUniversalTime().ToString('o');removedTargets=$removed.Count;estimatedBytesRemoved=$planData.estimatedBytesRemoved;moved=$planData.move;preservedReports=$planData.copy;removed=$removed}
$report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath (Resolve-ProjectPath '.sentinel/checks/cleanup-last.json') -Encoding utf8
Write-Output "Removed $($removed.Count) obsolete generated targets; preserved current runtime data and exported documents."
