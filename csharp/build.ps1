<#
.SYNOPSIS
    Baut die C#-/.NET-10-Implementierung von TRP (Single-File-Host, Plugin-DLL, optional Tests & Inno-Setup-Installer).
#>
[CmdletBinding()]
param(
    [ValidateSet('FrameworkDependent', 'SelfContained')]
    [string]$Mode = 'FrameworkDependent',

    [string]$Version = '1.0.0',

    [switch]$RunTests,

    [switch]$BuildInstaller,

    [string[]]$ExtraDotnetArgs = @()
)

$ErrorActionPreference = 'Stop'

$csharpRoot = $PSScriptRoot
$hostProject = Join-Path $csharpRoot 'src\Trp.Host\Trp.Host.csproj'
$playVideoProject = Join-Path $csharpRoot 'src\Tasks\Task.PlayVideo\Task.PlayVideo.csproj'
$testsProject = Join-Path $csharpRoot 'tests\Trp.Tests\Trp.Tests.csproj'
$distDir = Join-Path $csharpRoot 'dist'
$tasksDistDir = Join-Path $distDir 'tasks'

$profileName = if ($Mode -eq 'SelfContained') {
    'SingleFile-SelfContained'
} else {
    'SingleFile-FrameworkDependent'
}

$profileSubDir = if ($Mode -eq 'SelfContained') {
    'self-contained'
} else {
    'framework-dependent'
}

Write-Host "=== C# Build ($profileName) ===" -ForegroundColor Cyan

Write-Host "1/2 Publishe Trp.Host ($profileName)..."
& dotnet publish $hostProject -p:PublishProfile=$profileName -p:Version=$Version @ExtraDotnetArgs
if ($LASTEXITCODE -ne 0) {
    throw "dotnet publish für Trp.Host fehlgeschlagen (Exit-Code $LASTEXITCODE)."
}

$publishedHostExe = Join-Path (Join-Path $distDir $profileSubDir) 'trp.exe'
$convenienceHostExe = Join-Path $distDir 'trp.exe'
Copy-Item -LiteralPath $publishedHostExe -Destination $convenienceHostExe -Force

Write-Host "2/2 Publishe Task.PlayVideo nach $tasksDistDir..."
New-Item -ItemType Directory -Path $tasksDistDir -Force | Out-Null
& dotnet publish $playVideoProject -c Release -p:DebugType=none -p:DebugSymbols=false -o $tasksDistDir @ExtraDotnetArgs
if ($LASTEXITCODE -ne 0) {
    throw "dotnet publish für Task.PlayVideo fehlgeschlagen (Exit-Code $LASTEXITCODE)."
}

if ($RunTests) {
    Write-Host "`nBaue & starte Trp.Tests..." -ForegroundColor Cyan
    & dotnet build $testsProject -c Release @ExtraDotnetArgs
    if ($LASTEXITCODE -ne 0) {
        throw "dotnet build für Trp.Tests fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }

    $testExe = Join-Path $csharpRoot 'tests\Trp.Tests\bin\Release\net10.0-windows\Trp.Tests.exe'
    & $testExe --exe $convenienceHostExe
    if ($LASTEXITCODE -ne 0) {
        throw "Trp.Tests fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }
}

if ($BuildInstaller) {
    Write-Host "`nErzeuge C#-Installer..." -ForegroundColor Cyan
    $installerScript = Join-Path $csharpRoot 'installer\build-installer.ps1'
    & $installerScript -Mode $Mode -Version $Version -SkipBuild -ExtraDotnetArgs $ExtraDotnetArgs
    if ($LASTEXITCODE -ne 0) {
        throw "C#-Installer-Build fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }
}

Write-Host "`nC#-Build erfolgreich abgeschlossen in: $distDir" -ForegroundColor Green
Get-ChildItem -LiteralPath $distDir -File | Select-Object FullName, Length | Format-Table -AutoSize
Get-ChildItem -LiteralPath $tasksDistDir -File | Select-Object FullName, Length | Format-Table -AutoSize
