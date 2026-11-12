param([switch]$SkipDocker)
$ErrorActionPreference = 'Stop'
$releaseArgs = @((Join-Path $PSScriptRoot 'check-release-week6.mjs'))
if ($SkipDocker) { $releaseArgs += '--skip-docker' }
& node @releaseArgs
if ($LASTEXITCODE -ne 0) { throw 'Unified release checks failed; see the release report.' }
