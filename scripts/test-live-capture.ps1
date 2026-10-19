# Selection tests use synthetic adapter metadata; no real packets are captured.
$ErrorActionPreference = 'Stop'
Import-Module (Join-Path $PSScriptRoot 'LiveCapture.psm1') -Force
function Assert-Equal($Actual, $Expected) { if ($Actual -ne $Expected) { throw "Expected '$Expected', got '$Actual'" } }
function Assert-Throws([scriptblock]$Action) {
    $failed = $false
    try { & $Action | Out-Null } catch { $failed = $true }
    if (!$failed) { throw 'Expected selection failure.' }
}
function New-Adapter($Name, $Index, $Guid, $Type=71, $Status='Up', $Virtual=$false) {
    [pscustomobject]@{ Name=$Name; ifIndex=$Index; InterfaceGuid=$Guid; InterfaceType=$Type; Status=$Status; HardwareInterface=$true; Virtual=$Virtual }
}
$wifiGuid = '11111111-1111-1111-1111-111111111111'
$lanGuid = '22222222-2222-2222-2222-222222222222'
$captures = @(ConvertFrom-DumpcapInterfaces @(
    '1. \Device\NPF_Loopback (Loopback)',
    "4. \Device\NPF_{$wifiGuid} (Wi-Fi)",
    "8. \Device\NPF_{$lanGuid} (Ethernet)"
))
Assert-Equal $captures.Count 3
$adapters = @((New-Adapter 'Wi-Fi' 9 $wifiGuid), (New-Adapter 'Ethernet' 15 $lanGuid 6))
$routes = @(
    [pscustomobject]@{ InterfaceIndex=9; DestinationPrefix='0.0.0.0/0'; AddressFamily=2; RouteMetric=0 },
    [pscustomobject]@{ InterfaceIndex=15; DestinationPrefix='0.0.0.0/0'; AddressFamily=2; RouteMetric=10 }
)
$ips = @(
    [pscustomobject]@{ InterfaceIndex=9; AddressFamily=2; InterfaceMetric=50 },
    [pscustomobject]@{ InterfaceIndex=15; AddressFamily=2; InterfaceMetric=5 }
)
Assert-Equal (Select-LiveCaptureAdapter $adapters $routes $ips $captures).Number 8
# Windows index 9 maps to dumpcap index 4 through the GUID, never by number.
Assert-Equal (Select-LiveCaptureAdapter @($adapters[0]) $routes $ips $captures).Number 4
Assert-Equal (Select-LiveCaptureAdapter $adapters $routes $ips $captures -Override '4').Number 4
Assert-Equal (Select-LiveCaptureAdapter $adapters $routes $ips $captures -Override $captures[2].Device).Number 8
Assert-Throws { Select-LiveCaptureAdapter $adapters $routes $ips $captures -Override '99' }
Assert-Throws { Select-LiveCaptureAdapter $adapters @() @() $captures }
Assert-Throws { Select-LiveCaptureAdapter @() @() @() $captures }
$excluded = @((New-Adapter 'Disconnected' 9 $wifiGuid 71 'Disconnected'), (New-Adapter 'Virtual' 15 $lanGuid 6 'Up' $true))
Assert-Throws { Select-LiveCaptureAdapter $excluded $routes $ips $captures }
$ipv6Route = @([pscustomobject]@{ InterfaceIndex=9; DestinationPrefix='::/0'; AddressFamily=23; RouteMetric=0 })
$ipv6IP = @([pscustomobject]@{ InterfaceIndex=9; AddressFamily=23; InterfaceMetric=1 })
Assert-Equal (Select-LiveCaptureAdapter $adapters $ipv6Route $ipv6IP $captures).Number 4
Write-Host 'Live capture adapter selection tests passed.'
