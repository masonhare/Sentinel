[CmdletBinding()]
param([switch]$SkipDocker,[switch]$LiveCapture)
$ErrorActionPreference='Stop'
$releaseArgs=@()
if($SkipDocker){$releaseArgs+='--skip-docker'}
if($LiveCapture){$releaseArgs+='--live-capture'}
& node (Join-Path $PSScriptRoot 'check-release-week9.mjs') @releaseArgs
exit $LASTEXITCODE
