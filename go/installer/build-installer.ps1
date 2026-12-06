[CmdletBinding()]
param(
    [string]$Version = '1.0.0',

    [string]$GoExe = '',

    [switch]$SkipBuild
)

$ErrorActionPreference = 'Stop'

$goRoot = Split-Path -Parent $PSScriptRoot
$buildScript = Join-Path $goRoot 'build.ps1'
$issPath = Join-Path $PSScriptRoot 'trp.iss'
$distDir = Join-Path $goRoot 'dist'

if (-not $SkipBuild) {
    Write-Host "1/2 Baue Go-Distribution..."
    if ($GoExe) {
        & $buildScript -GoExe $GoExe -OutputDir $distDir -Version $Version
    }
    else {
        & $buildScript -OutputDir $distDir -Version $Version
    }
    if ($LASTEXITCODE -ne 0) {
        throw "Go build.ps1 fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }
}
else {
    Write-Host "1/2 Überspringe Build (-SkipBuild), verwende bestehende Artefakte..."
}

foreach ($required in @(
    (Join-Path $distDir 'trp.exe'),
    (Join-Path $distDir 'trpw.exe'),
    (Join-Path $distDir 'tasks\task.play_video.exe'),
    (Join-Path $distDir 'tasks\task.example.exe')
)) {
    if (-not (Test-Path -LiteralPath $required)) {
        throw "Benötigte Eingabedatei nicht gefunden: $required"
    }
}

$isccCandidates = @(
    'C:\Program Files\Inno Setup 7\ISCC.exe',
    'C:\Program Files (x86)\Inno Setup 7\ISCC.exe',
    'C:\Program Files\Inno Setup 6\ISCC.exe',
    'C:\Program Files (x86)\Inno Setup 6\ISCC.exe'
)

$iscc = $isccCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) {
    $cmd = Get-Command iscc -ErrorAction SilentlyContinue
    if ($cmd) {
        $iscc = $cmd.Source
    }
}

if (-not $iscc) {
    throw 'Inno Setup Compiler (ISCC.exe) nicht gefunden.'
}

Write-Host "2/2 Kompiliere Go-Installer mit $iscc..."
& $iscc `
    "-DAppVersion=$Version" `
    "-DDistDir=$distDir" `
    "-DGoRootDir=$goRoot" `
    $issPath

if ($LASTEXITCODE -ne 0) {
    throw "ISCC.exe fehlgeschlagen (Exit-Code $LASTEXITCODE)."
}

Write-Host "Fertig! Go-Installer liegt unter: $(Join-Path $distDir "installer\trp-go-setup-$Version.exe")" -ForegroundColor Green
