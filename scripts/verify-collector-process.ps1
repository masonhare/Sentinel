param([string]$Interface = '', [int]$Seconds = 60)
$ErrorActionPreference='Stop'
$projectPath=Split-Path $PSScriptRoot -Parent
Set-Location $projectPath
$qaPath=Join-Path $projectPath ('.sentinel/verification-'+[Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $qaPath | Out-Null
$origin='http://127.0.0.1:8196'
$portalProcess=$null
$collectorProcess=$null
function Start-TestPortal {
    return Start-Process -FilePath (Join-Path $projectPath '.sentinel/qa-portal.exe') -ArgumentList @('--listen','127.0.0.1:8196','--data-dir',('"{0}"' -f $qaPath)) -WorkingDirectory $projectPath -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $qaPath 'portal.log') -RedirectStandardError (Join-Path $qaPath 'portal-error.log')
}
function Wait-Portal {
    for ($i=0;$i -lt 80;$i++) {
        try { $null=Invoke-RestMethod -Uri "$origin/api/portal"; return } catch { Start-Sleep -Milliseconds 250 }
    }
    throw 'QA portal did not start'
}
function Request($account,$path,$data=$null) {
    $headers=@{Origin=$origin;'X-Sentinel-CSRF'=$account.csrf;'X-Sentinel-Workspace'=$account.workspace}
    if ($null -eq $data) { return Invoke-RestMethod -Uri "$origin$path" -Headers $headers -WebSession $account.session }
    return Invoke-RestMethod -Uri "$origin$path" -Method Post -ContentType 'application/json' -Body ($data|ConvertTo-Json -Depth 15 -Compress) -Headers $headers -WebSession $account.session
}
function Create-Account($email,$name,$key) {
    $session=New-Object Microsoft.PowerShell.Commands.WebRequestSession
    $value=Invoke-RestMethod -Uri "$origin/api/portal/register" -Method Post -Headers @{Origin=$origin} -ContentType 'application/json' -Body (@{name=$name;email=$email;password='disposable-local-check-12345';registrationKey=$key}|ConvertTo-Json) -WebSession $session
    $account=@{session=$session;csrf=$value.csrf;workspace=''}
    $list=Request $account '/api/portal/workspaces'
    $account.workspace=$list[0].id
    return $account
}
function Stop-OwnCollector {
 if ($collectorProcess -and !$collectorProcess.HasExited) {
  Get-CimInstance Win32_Process -Filter "ParentProcessId=$($collectorProcess.Id)" | Where-Object Name -eq 'dumpcap.exe' | ForEach-Object { Stop-Process -Id $_.ProcessId }
  Stop-Process -Id $collectorProcess.Id
  $collectorProcess.WaitForExit()
 }
}
try {
 $portalProcess=Start-TestPortal
 Wait-Portal
 $setup=[IO.File]::ReadAllText((Join-Path $qaPath 'registration-key.txt'))
 $owner=Create-Account 'owner@qa.example.test' 'Verification Owner' $setup
 $pair=Request $owner '/api/portal/pair-collector' @{}
 $credential=Join-Path $qaPath 'credential.txt'
 [IO.File]::WriteAllText($credential,$pair.credential)
 $collectorArgs=@('--portal',$origin,'--credential-file',('"{0}"' -f $credential),'--database',('"{0}"' -f (Join-Path $qaPath 'source.db')))
 if ($Interface) { $collectorArgs+=@('--interface',$Interface) } else { $collectorArgs+='--demo-seed' }
 $collectorProcess=Start-Process -FilePath (Join-Path $projectPath '.sentinel/qa-collector.exe') -ArgumentList $collectorArgs -WorkingDirectory $projectPath -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $qaPath 'collector.log') -RedirectStandardError (Join-Path $qaPath 'collector-error.log')
 for($i=0;$i -lt 40;$i++) {
  if($collectorProcess.HasExited){throw 'Collector exited; inspect the verification logs'}
  $state=Request $owner '/api/collector/status'
  if($state.connected -and $state.captureHealthy){break}
  Start-Sleep -Milliseconds 500
 }
 if(!$state.captureHealthy){throw 'Managed capture did not become healthy'}
 Write-Output 'PASS: independent collector connected with verified capture readiness.'
 $watch=[Diagnostics.Stopwatch]::StartNew()
 $cpuStart=$collectorProcess.TotalProcessorTime.TotalSeconds
 $portalCpuStart=$portalProcess.TotalProcessorTime.TotalSeconds
 $peak=0L;$portalPeak=0L;$backlog=0L;$ages=@()
 while($watch.Elapsed.TotalSeconds -lt $Seconds){
  $collectorProcess.Refresh();$portalProcess.Refresh()
  $peak=[Math]::Max($peak,$collectorProcess.PrivateMemorySize64)
  $portalPeak=[Math]::Max($portalPeak,$portalProcess.PrivateMemorySize64)
  $state=Request $owner '/api/collector/status'
  $backlog=[Math]::Max($backlog,$state.backlog)
  if($state.lastObservation -and $state.lastObservation -notlike '0001*'){$ages+=([DateTimeOffset]::UtcNow-[DateTimeOffset]$state.lastObservation).TotalSeconds}
  Start-Sleep -Seconds 2
 }
 $watch.Stop()
 $collectorProcess.Refresh();$portalProcess.Refresh()
 $cpu=100*($collectorProcess.TotalProcessorTime.TotalSeconds-$cpuStart)/$watch.Elapsed.TotalSeconds
 $portalCpu=100*($portalProcess.TotalProcessorTime.TotalSeconds-$portalCpuStart)/$watch.Elapsed.TotalSeconds
 $devices=Request $owner '/api/devices'
 $traffic=@($devices | Where-Object { $_.totalBytes -gt 0 })
 if($traffic.Count -eq 0){throw 'No captured traffic reached the portal'}
 Write-Output 'PASS: captured traffic and synchronized devices visible in the portal.'
 $latest=Request $owner '/api/collector/status'
 $sequence=$latest.sequence
 Stop-Process -Id $portalProcess.Id
 $portalProcess.WaitForExit()
 Start-Sleep -Seconds 8
 if($collectorProcess.HasExited){throw 'Collector stopped when portal went offline'}
 $lock=Join-Path $qaPath 'portal.lock'
 if(Test-Path -LiteralPath $lock){if([int]([IO.File]::ReadAllText($lock).Trim()) -ne $portalProcess.Id){throw 'Unexpected test lock owner'};Remove-Item -LiteralPath $lock}
 $portalProcess=Start-TestPortal
 Wait-Portal
 for($i=0;$i -lt 60;$i++){
  $state=Request $owner '/api/collector/status'
  if($state.connected -and $state.captureHealthy -and $state.sequence -gt $sequence -and $state.backlog -eq 0){break}
  Start-Sleep -Seconds 1
 }
 if(!$state.connected -or !$state.captureHealthy -or $state.sequence -le $sequence){throw 'Collector did not resume after portal restart'}
 if((Request $owner '/api/devices').Count -lt 1){throw 'Restart lost saved history'}
 Write-Output 'PASS: portal process crash/restart with preserved sessions, source and history.'
 if ($Interface) {
  $child=Get-CimInstance Win32_Process -Filter "ParentProcessId=$($collectorProcess.Id)" | Where-Object Name -eq 'dumpcap.exe' | Select-Object -First 1
  if (!$child) { throw 'Managed capture child missing before capture-stop test' }
  Stop-Process -Id $child.ProcessId
  for($i=0;$i -lt 30;$i++) {
   Start-Sleep -Seconds 1
   $state=Request $owner '/api/collector/status'
   if($state.connected -and !$state.captureHealthy -and $state.status -eq 'Capture inactive'){break}
  }
  if($collectorProcess.HasExited -or !$state.connected -or $state.captureHealthy -or $state.captureReason -ne 'Managed dumpcap process stopped'){throw 'Capture-only stop did not preserve collector connection with honest readiness'}
  $diagnostics=Request $owner '/api/health/diagnostics'
  if($diagnostics.collection.running){throw 'Stopped capture diagnostics claimed running'}
  Write-Output 'PASS: stopping managed dumpcap leaves collector connected, capture inactive and saved diagnostics available.'
 }
 Stop-OwnCollector
 Start-Sleep -Seconds 16
 $state=Request $owner '/api/collector/status'
 if($state.connected -or $state.captureHealthy){throw 'Stopped collector reported healthy'}
 if((Request $owner '/api/devices').Count -lt 1){throw 'Collector stop removed portal history'}
 $lines=Get-Content (Join-Path $qaPath 'collector.log')
 $metricsLine=$lines | Where-Object { $_ -like 'synchronization metrics:*' } | Select-Object -Last 1
 $metrics=if($metricsLine){$metricsLine.Substring('synchronization metrics: '.Length) | ConvertFrom-Json}else{$null}
 $report=[ordered]@{mode=$(if($Interface){'managed-live-capture'}else{'progressive-simulation'});measuredSeconds=[Math]::Round($watch.Elapsed.TotalSeconds,2);collectorCpuPercentOfOneCore=[Math]::Round($cpu,2);portalCpuPercentOfOneCore=[Math]::Round($portalCpu,2);collectorPeakPrivateMiB=[Math]::Round($peak/1MB,2);portalPeakPrivateMiB=[Math]::Round($portalPeak/1MB,2);maxObservedBacklog=$backlog;maxObservedTrafficAgeSeconds=$(if($ages.Count){[Math]::Round(($ages|Measure-Object -Maximum).Maximum,2)}else{$null});devicesWithCapturedTraffic=$traffic.Count;synchronizationMetrics=$metrics;portalRestartRecovery=$true;collectorOfflineHistory=$true}
 $report|ConvertTo-Json -Depth 6|Set-Content (Join-Path $qaPath 'verification.json')
 $report|ConvertTo-Json -Depth 6
 Write-Output "Verification evidence: $qaPath"
} finally {
 Stop-OwnCollector
 if($portalProcess -and !$portalProcess.HasExited){Stop-Process -Id $portalProcess.Id}
}
