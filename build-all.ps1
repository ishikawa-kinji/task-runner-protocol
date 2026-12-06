<#
.SYNOPSIS
    Baut, testet und paketiert alle TRP-Implementierungen (C#, Python und Go) über ein zentrales Skript.
.PARAMETER Target
    Eine oder mehrere Zielsprachen: All (Standard), CSharp, Python, Go.
.PARAMETER CSharpMode
    Publish-Profil für C#: FrameworkDependent (Standard) oder SelfContained.
.PARAMETER PythonInstallerMode
    Installer-Modus für Python: Auto (Standard), SystemPython oder EmbeddedRuntime.
.PARAMETER Version
    Versionsnummer für Builds und alle erzeugten Inno-Setup-Installer.
.PARAMETER SkipTests
    Überspringt die automatisierten Testsuiten.
.PARAMETER SkipInstallers
    Überspringt die Inno-Setup-Kompilierung.
.PARAMETER ExtraDotnetArgs
    Optionale Zusatzargumente für dotnet build / publish.
#>
[CmdletBinding()]
param(
    [ValidateSet('All', 'CSharp', 'Python', 'Go')]
    [string[]]$Target = @('All'),

    [ValidateSet('FrameworkDependent', 'SelfContained')]
    [string]$CSharpMode = 'FrameworkDependent',

    [ValidateSet('Auto', 'SystemPython', 'EmbeddedRuntime')]
    [string]$PythonInstallerMode = 'Auto',

    [string]$Version = '1.0.0',

    [switch]$SkipTests,

    [switch]$SkipInstallers,

    [string[]]$ExtraDotnetArgs = @()
)

$ErrorActionPreference = 'Stop'

$repoRoot = $PSScriptRoot
$runAll = $Target -contains 'All'
$targetsToRun = [System.Collections.Generic.List[string]]::new()

if ($runAll -or ($Target -contains 'CSharp')) { $targetsToRun.Add('CSharp') }
if ($runAll -or ($Target -contains 'Python')) { $targetsToRun.Add('Python') }
if ($runAll -or ($Target -contains 'Go')) { $targetsToRun.Add('Go') }

$summary = [System.Collections.Generic.List[object]]::new()

foreach ($item in $targetsToRun) {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $installerPath = ''

    switch ($item) {
        'CSharp' {
            Write-Host "`n============================================================" -ForegroundColor Magenta
            Write-Host ">>> Ziel: C# (.NET 10) [Mode=$CSharpMode, Version=$Version]" -ForegroundColor Magenta
            Write-Host "============================================================" -ForegroundColor Magenta

            $scriptPath = Join-Path $repoRoot 'csharp\build.ps1'
            $params = @{
                Mode           = $CSharpMode
                Version        = $Version
                RunTests       = (-not $SkipTests)
                BuildInstaller = (-not $SkipInstallers)
            }
            if ($ExtraDotnetArgs.Count -gt 0) {
                $params['ExtraDotnetArgs'] = $ExtraDotnetArgs
            }

            & $scriptPath @params
            if ($LASTEXITCODE -ne 0) {
                throw "C#-Build fehlgeschlagen (Exit-Code $LASTEXITCODE)."
            }

            if (-not $SkipInstallers) {
                $installerPath = Join-Path $repoRoot "csharp\dist\installer\trp-csharp-setup-$Version.exe"
            }
        }
        'Python' {
            Write-Host "`n============================================================" -ForegroundColor Magenta
            Write-Host ">>> Ziel: Python (zipapp) [InstallerMode=$PythonInstallerMode, Version=$Version]" -ForegroundColor Magenta
            Write-Host "============================================================" -ForegroundColor Magenta

            $scriptPath = Join-Path $repoRoot 'python\build.ps1'
            $params = @{
                Version        = $Version
                InstallerMode  = $PythonInstallerMode
                RunTests       = (-not $SkipTests)
                BuildInstaller = (-not $SkipInstallers)
            }

            & $scriptPath @params
            if ($LASTEXITCODE -ne 0) {
                throw "Python-Build fehlgeschlagen (Exit-Code $LASTEXITCODE)."
            }

            if (-not $SkipInstallers) {
                $installerPath = Join-Path $repoRoot "python\dist\installer\trp-python-setup-$Version.exe"
            }
        }
        'Go' {
            Write-Host "`n============================================================" -ForegroundColor Magenta
            Write-Host ">>> Ziel: Go (Subprocess) [Version=$Version]" -ForegroundColor Magenta
            Write-Host "============================================================" -ForegroundColor Magenta

            $scriptPath = Join-Path $repoRoot 'go\build.ps1'
            $params = @{
                Version        = $Version
                RunTests       = (-not $SkipTests)
                BuildInstaller = (-not $SkipInstallers)
            }

            & $scriptPath @params
            if ($LASTEXITCODE -ne 0) {
                throw "Go-Build fehlgeschlagen (Exit-Code $LASTEXITCODE)."
            }

            if (-not $SkipInstallers) {
                $installerPath = Join-Path $repoRoot "go\dist\installer\trp-go-setup-$Version.exe"
            }
        }
    }

    $sw.Stop()
    $installerSizeKB = '-'
    if ($installerPath -and (Test-Path -LiteralPath $installerPath -PathType Leaf)) {
        $bytes = (Get-Item -LiteralPath $installerPath).Length
        $installerSizeKB = "{0:N1} KB" -f ($bytes / 1KB)
    }

    $summary.Add([PSCustomObject]@{
        Target        = $item
        Tests         = if ($SkipTests) { 'übersprungen' } else { 'bestanden' }
        Installer     = if ($SkipInstallers) { 'übersprungen' } else { $installerPath }
        InstallerSize = $installerSizeKB
        Duration      = "{0:N1}s" -f $sw.Elapsed.TotalSeconds
    })
}

Write-Host "`n============================================================" -ForegroundColor Green
Write-Host ">>> Gesamtübersicht" -ForegroundColor Green
Write-Host "============================================================" -ForegroundColor Green
$summary | Format-Table -AutoSize
