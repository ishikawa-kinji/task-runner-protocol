[CmdletBinding()]
param(
    [ValidateSet('Auto', 'SystemPython', 'EmbeddedRuntime')]
    [string]$Mode = 'Auto',

    [string]$Version = '1.0.0',

    [string]$PythonExe = '',

    [switch]$SkipBuild
)

$ErrorActionPreference = 'Stop'

$pythonRoot = Split-Path -Parent $PSScriptRoot
$buildScript = Join-Path $pythonRoot 'build.ps1'
$issPath = Join-Path $PSScriptRoot 'trp.iss'
$distDir = Join-Path $pythonRoot 'dist'
$readmePath = Join-Path $pythonRoot 'README.md'

if (-not $SkipBuild) {
    Write-Host "1/2 Baue Python-zipapp-Distribution..."
    if ($PythonExe) {
        & $buildScript -PythonExe $PythonExe -OutputDir $distDir -Version $Version
    }
    else {
        & $buildScript -OutputDir $distDir -Version $Version
    }
    if ($LASTEXITCODE -ne 0) {
        throw "Python build.ps1 fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }
}
else {
    Write-Host "1/2 Überspringe Build (-SkipBuild), verwende bestehende Artefakte..."
}

$runtimeDir = Join-Path $distDir 'runtime'
$runtimePythonw = Join-Path $runtimeDir 'pythonw.exe'
$hasEmbeddedRuntime = (Test-Path -LiteralPath $runtimePythonw -PathType Leaf)

$embeddedArg = ''
switch ($Mode) {
    'EmbeddedRuntime' {
        if (-not $hasEmbeddedRuntime) {
            throw "EmbeddedRuntime angefordert, aber '$runtimePythonw' wurde nicht gefunden."
        }
        $embeddedArg = $runtimeDir
    }
    'SystemPython' {
        $embeddedArg = ''
    }
    'Auto' {
        if ($hasEmbeddedRuntime) {
            $embeddedArg = $runtimeDir
        }
    }
}

$modeInfo = if ($embeddedArg) { "EmbeddedRuntime ($embeddedArg)" } else { 'SystemPython' }
Write-Host "Installer-Modus: $modeInfo" -ForegroundColor Cyan

foreach ($required in @(
    (Join-Path $distDir 'trp.pyzw'),
    (Join-Path $distDir 'trp.ps1'),
    (Join-Path $distDir 'trp.cmd'),
    (Join-Path $distDir 'tasks\task.play_video.py'),
    (Join-Path $distDir 'tasks\task.example.py')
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

Write-Host "2/2 Kompiliere Python-Installer mit $iscc..."
& $iscc `
    "-DAppVersion=$Version" `
    "-DDistDir=$distDir" `
    "-DEmbeddedRuntimeDir=$embeddedArg" `
    "-DReadmePath=$readmePath" `
    $issPath

if ($LASTEXITCODE -ne 0) {
    throw "ISCC.exe fehlgeschlagen (Exit-Code $LASTEXITCODE)."
}

Write-Host "Fertig! Python-Installer liegt unter: $(Join-Path $distDir "installer\trp-python-setup-$Version.exe")" -ForegroundColor Green
