$ErrorActionPreference = 'Stop'
node "$PSScriptRoot\check-live.mjs" @args
if ($LASTEXITCODE -ne 0) { throw 'Live verification failed; see the report.' }
