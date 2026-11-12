param([switch]$SkipDocker)
$ErrorActionPreference = 'Stop'
$releaseArgs = @((Join-Path $PSScriptRoot 'check-release-week8.mjs'))
if ($SkipDocker) { $releaseArgs += '--skip-docker' }
& node @releaseArgs
if ($LASTEXITCODE -ne 0) { throw 'Week 8 release checks failed; see the release report.' }
