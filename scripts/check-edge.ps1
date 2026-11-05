param()
$ErrorActionPreference = 'Stop'
& node (Join-Path $PSScriptRoot 'check-edge.mjs')
if ($LASTEXITCODE -ne 0) { throw 'Edge packaging checks failed; see the generated edge report.' }
