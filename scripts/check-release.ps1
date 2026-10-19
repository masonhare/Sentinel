# Run from any directory: powershell -File <repo>/scripts/check-release.ps1
$ErrorActionPreference = 'Stop'

function Invoke-ReleaseCheck {
    param([string]$Program, [string[]]$CommandArguments)
    Write-Host "> $Program $($CommandArguments -join ' ')"
    & $Program @CommandArguments
    if ($LASTEXITCODE -ne 0) {
        throw "Release check failed ($LASTEXITCODE): $Program $($CommandArguments -join ' ')"
    }
}

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
	Invoke-ReleaseCheck -Program 'powershell' -CommandArguments @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $PSScriptRoot 'test-live-capture.ps1'))
    Invoke-ReleaseCheck -Program 'node' -CommandArguments @('--test', (Join-Path $PSScriptRoot 'start-dev.test.mjs'))
    Invoke-ReleaseCheck -Program 'go' -CommandArguments @('build', './cmd/...')
    Invoke-ReleaseCheck -Program 'go' -CommandArguments @('test', '-count=1', '-timeout', '5m', './internal/...', './cmd/...')
    Push-Location frontend
    try {
        Invoke-ReleaseCheck -Program 'npm.cmd' -CommandArguments @('ci')
        Invoke-ReleaseCheck -Program 'npm.cmd' -CommandArguments @('run', 'lint')
        Invoke-ReleaseCheck -Program 'npm.cmd' -CommandArguments @('run', 'build')
    } finally {
        Pop-Location
    }
    Write-Host 'All local release checks passed.'
} finally {
    Pop-Location
}
