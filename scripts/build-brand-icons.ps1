# Convert the unchanged supplied logo into Windows icon sizes; no cropping or artwork edits.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$projectRoot = Split-Path $PSScriptRoot -Parent
$imagePath = Join-Path $projectRoot 'frontend/public/brand/sentinel.png'
$sourceImage = [System.Drawing.Image]::FromFile($imagePath)
try {
    $frames = @()
    foreach ($dimension in @(16,24,32,48,64,128,256)) {
        $bitmap = [System.Drawing.Bitmap]::new($dimension,$dimension)
        $graphics = [System.Drawing.Graphics]::FromImage($bitmap)
        $stream = [System.IO.MemoryStream]::new()
        try {
            $graphics.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
            $graphics.DrawImage($sourceImage,0,0,$dimension,$dimension)
            $bitmap.Save($stream,[System.Drawing.Imaging.ImageFormat]::Png)
            $frames += @{Size=$dimension;Data=$stream.ToArray()}
        } finally { $stream.Dispose();$graphics.Dispose();$bitmap.Dispose() }
    }
    $output = [System.IO.MemoryStream]::new()
    $writer = [System.IO.BinaryWriter]::new($output)
    try {
        $writer.Write([uint16]0);$writer.Write([uint16]1);$writer.Write([uint16]$frames.Count)
        $offset = 6 + 16 * $frames.Count
        foreach ($frame in $frames) {
            $sizeByte = if ($frame.Size -eq 256) {0} else {$frame.Size}
            $writer.Write([byte]$sizeByte);$writer.Write([byte]$sizeByte)
            $writer.Write([byte]0);$writer.Write([byte]0)
            $writer.Write([uint16]1);$writer.Write([uint16]32)
            $writer.Write([uint32]$frame.Data.Length);$writer.Write([uint32]$offset)
            $offset += $frame.Data.Length
        }
        foreach ($frame in $frames) {$writer.Write([byte[]]$frame.Data)}
        $writer.Flush()
        [System.IO.File]::WriteAllBytes((Join-Path $projectRoot 'desktop/assets/sentinel.ico'),$output.ToArray())
        [System.IO.File]::WriteAllBytes((Join-Path $projectRoot 'frontend/public/favicon.ico'),$output.ToArray())
    } finally {$writer.Dispose();$output.Dispose()}
} finally {$sourceImage.Dispose()}
Write-Output 'Created Windows and browser icons from the supplied Sentinel logo.'
