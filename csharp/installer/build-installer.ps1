[CmdletBinding()]
param(
    [ValidateSet('FrameworkDependent', 'SelfContained')]
    [string]$Mode = 'FrameworkDependent',

    [string]$Version = '1.0.0',

    [switch]$SkipBuild,

    [string[]]$ExtraDotnetArgs = @()
)

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$hostProject = Join-Path $repoRoot 'src\Trp.Host\Trp.Host.csproj'
$playVideoProject = Join-Path $repoRoot 'src\Tasks\Task.PlayVideo\Task.PlayVideo.csproj'
$issPath = Join-Path $PSScriptRoot 'trp.iss'

$profileName = if ($Mode -eq 'SelfContained') {
    'SingleFile-SelfContained'
} else {
    'SingleFile-FrameworkDependent'
}

$hostSubDir = if ($Mode -eq 'SelfContained') {
    'dist\self-contained\trp.exe'
} else {
    'dist\framework-dependent\trp.exe'
}

$tasksDistDir = Join-Path $repoRoot 'dist\tasks'

if (-not $SkipBuild) {
    Write-Host "1/3 Publishe Trp.Host ($profileName)..."
    & dotnet publish $hostProject -p:PublishProfile=$profileName -p:Version=$Version @ExtraDotnetArgs
    if ($LASTEXITCODE -ne 0) {
        throw "dotnet publish für Trp.Host fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }

    Write-Host "2/3 Publishe Task.PlayVideo nach $tasksDistDir..."
    & dotnet publish $playVideoProject -c Release -p:DebugType=none -p:DebugSymbols=false -o $tasksDistDir @ExtraDotnetArgs
    if ($LASTEXITCODE -ne 0) {
        throw "dotnet publish für Task.PlayVideo fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }
}
else {
    Write-Host "1-2/3 Überspringe Publish (-SkipBuild), verwende bestehende Artefakte..."
}

$hostExePath = Join-Path $repoRoot $hostSubDir
$sdkDllPath = Join-Path $repoRoot 'src\Trp.Abstractions\bin\Release\net10.0-windows\Trp.Abstractions.dll'
$samplesDir = Join-Path $repoRoot 'samples\Task.Example'

foreach ($required in @($hostExePath, (Join-Path $tasksDistDir 'task.play_video.dll'), $sdkDllPath, $samplesDir)) {
    if (-not (Test-Path $required)) {
        throw "Benötigte Eingabedatei oder Ordner nicht gefunden: $required"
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

Write-Host "3/3 Kompiliere Installer mit $iscc..."
& $iscc `
    "-DAppVersion=$Version" `
    "-DHostExePath=$hostExePath" `
    "-DTasksDir=$tasksDistDir" `
    "-DSdkDllPath=$sdkDllPath" `
    "-DSamplesDir=$samplesDir" `
    $issPath

if ($LASTEXITCODE -ne 0) {
    throw "ISCC.exe fehlgeschlagen (Exit-Code $LASTEXITCODE)."
}

Write-Host "Fertig! Installer liegt unter: $(Join-Path $repoRoot "dist\installer\trp-csharp-setup-$Version.exe")"
