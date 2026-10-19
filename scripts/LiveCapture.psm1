function ConvertFrom-DumpcapInterfaces {
    param([string[]]$Lines)
    foreach ($line in $Lines) {
        if ($line -match '^\s*(\d+)\.\s+(\S+)\s*(.*)$') {
            [pscustomobject]@{ Number = [int]$Matches[1]; Device = $Matches[2]; Description = $Matches[3] }
        }
    }
}

function Select-LiveCaptureAdapter {
    param(
        [object[]]$Adapters,
        [object[]]$Routes,
        [object[]]$IPInterfaces,
        [object[]]$CaptureInterfaces,
        [string]$Override
    )
    if ($Override) {
        $selected = @($CaptureInterfaces | Where-Object {
            $_.Number.ToString() -eq $Override -or $_.Device -eq $Override
        })
        if ($selected.Count -ne 1) { throw 'Interface override must match a dumpcap interface number or device ID. Use -ListInterfaces.' }
        return $selected[0]
    }

    $candidates = @()
    foreach ($adapter in $Adapters) {
        # IF_TYPE_ETHERNET_CSMACD=6, IF_TYPE_IEEE80211=71. Exclude VPNs,
        # loopback, disconnected devices and virtual Ethernet switches.
        if ($adapter.Status -ne 'Up' -or !$adapter.HardwareInterface -or $adapter.Virtual -or
            [int]$adapter.InterfaceType -notin @(6, 71)) { continue }
        $guid = ([string]$adapter.InterfaceGuid).Trim('{}')
        if (!$guid) { continue }
        $device = '\Device\NPF_{' + $guid + '}'
        $capture = @($CaptureInterfaces | Where-Object { $_.Device -eq $device })
        if ($capture.Count -ne 1) { continue }

        $bestMetric = [double]::PositiveInfinity
        foreach ($route in $Routes) {
            if ([int]$route.InterfaceIndex -ne [int]$adapter.ifIndex -or
                $route.DestinationPrefix -notin @('0.0.0.0/0', '::/0')) { continue }
            # AddressFamily is numeric in Windows CIM: 2=IPv4, 23=IPv6.
            $ip = @($IPInterfaces | Where-Object {
                [int]$_.InterfaceIndex -eq [int]$adapter.ifIndex -and
                [string]$_.AddressFamily -eq [string]$route.AddressFamily
            })
            if ($ip.Count -eq 0) { continue }
            $metric = [double]$route.RouteMetric + [double]$ip[0].InterfaceMetric
            if ($metric -lt $bestMetric) { $bestMetric = $metric }
        }
        $candidates += [pscustomobject]@{
            Number = $capture[0].Number; Device = $capture[0].Device
            Description = $adapter.Name; Metric = $bestMetric; Index = [int]$adapter.ifIndex
        }
    }
    if ($candidates.Count -eq 0) { throw 'No active physical Wi-Fi/Ethernet adapter is available in dumpcap. Check Npcap or use -ListInterfaces and -Interface.' }
    $ranked = @($candidates | Sort-Object Metric, Index)
    if ($ranked.Count -gt 1 -and [double]::IsPositiveInfinity($ranked[0].Metric)) {
        throw 'Multiple active adapters have no usable default route. Choose one with -Interface.'
    }
    return $ranked[0]
}

Export-ModuleMember -Function ConvertFrom-DumpcapInterfaces, Select-LiveCaptureAdapter
