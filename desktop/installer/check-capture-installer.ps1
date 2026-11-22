# Only launch authentic capture installers selected by the user.
$ErrorActionPreference = 'Stop'
try {
    $path = $env:SENTINEL_CAPTURE_INSTALLER
    if (!$path -or !(Test-Path -LiteralPath $path -PathType Leaf)) { exit 1 }
    $signature = Get-AuthenticodeSignature -LiteralPath $path
    if ($signature.Status -ne 'Valid' -or !$signature.SignerCertificate) { exit 1 }
    $subject = $signature.SignerCertificate.Subject
    if ($subject -notmatch '(^|,\s*)CN=(Wireshark Foundation|Insecure\.Com LLC|Nmap Software LLC)(,|$)') { exit 1 }
    $product = (Get-Item -LiteralPath $path).VersionInfo.ProductName
    if ($product -notmatch '^(Wireshark|Npcap)') { exit 1 }
    exit 0
} catch { exit 1 }
