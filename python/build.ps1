<#
.SYNOPSIS
    Baut die Python-zipapp-Distribution (trp.pyzw + trp.ps1 + trp.cmd + tasks/*.py), optional inkl. Tests & Inno-Setup-Installer.
.PARAMETER PythonExe
    Optionaler expliziter Pfad zur python.exe.
.PARAMETER OutputDir
    Zielverzeichnis für den Build (Standard: <ScriptDir>\dist).
.PARAMETER InstallerMode
    Auto (bündelt dist\runtime falls vorhanden), SystemPython oder EmbeddedRuntime.
.PARAMETER Version
    Version für den optional gebauten Installer.
#>
[CmdletBinding()]
param(
    [string]$PythonExe = "",
    [string]$OutputDir = "",
    [switch]$RunTests,
    [switch]$BuildInstaller,
    [ValidateSet("Auto", "SystemPython", "EmbeddedRuntime")]
    [string]$InstallerMode = "Auto",
    [string]$Version = "1.0.0"
)

$ErrorActionPreference = "Stop"

function Resolve-WorkingPython {
    param([string]$ExplicitPath)

    if ($ExplicitPath) {
        if (-not (Test-Path -LiteralPath $ExplicitPath -PathType Leaf)) {
            throw "Angegebenes Python-Executable nicht gefunden: $ExplicitPath"
        }
        return (Resolve-Path -LiteralPath $ExplicitPath).Path
    }

    if ($env:TRP_PYTHON) {
        $envPath = $env:TRP_PYTHON.Trim('"')
        if (Test-Path -LiteralPath $envPath -PathType Leaf) {
            return (Resolve-Path -LiteralPath $envPath).Path
        }
    }

    $candidates = Get-Command -All python.exe -ErrorAction SilentlyContinue |
        Where-Object { $_.Source -and ($_.Source -notmatch '\\WindowsApps\\') } |
        Select-Object -ExpandProperty Source -Unique

    foreach ($candidate in $candidates) {
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            return $candidate
        }
    }

    throw "Keine funktionierende python.exe außerhalb von WindowsApps gefunden. Bitte -PythonExe angeben oder TRP_PYTHON setzen."
}

$scriptRoot = $PSScriptRoot
$resolvedOutput = if ($OutputDir) { $OutputDir } else { Join-Path $scriptRoot "dist" }
$python = Resolve-WorkingPython -ExplicitPath $PythonExe

Write-Host "Verwende Python: $python" -ForegroundColor Cyan

$srcPackageDir = Join-Path $scriptRoot "src\trp"
if (-not (Test-Path -LiteralPath $srcPackageDir -PathType Container)) {
    throw "Quellpaket nicht gefunden: $srcPackageDir"
}

$stagingDir = Join-Path ([System.IO.Path]::GetTempPath()) ("trp-zipapp-" + [System.Guid]::NewGuid().ToString("N"))
$stagedPackageDir = Join-Path $stagingDir "trp"

try {
    New-Item -ItemType Directory -Path $stagedPackageDir -Force | Out-Null

    Get-ChildItem -LiteralPath $srcPackageDir -Filter "*.py" -File | ForEach-Object {
        Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $stagedPackageDir $_.Name) -Force
    }

    New-Item -ItemType Directory -Path $resolvedOutput -Force | Out-Null
    $pyzwPath = Join-Path $resolvedOutput "trp.pyzw"
    if (Test-Path -LiteralPath $pyzwPath) {
        Remove-Item -LiteralPath $pyzwPath -Force
    }

    & $python -m zipapp $stagingDir -o $pyzwPath -m "trp.cli:main" -p "/usr/bin/env python3" -c
    if ($LASTEXITCODE -ne 0) {
        throw "zipapp-Erstellung fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }

    $launcherCmdSrc = Join-Path $scriptRoot "launcher\trp.cmd"
    $launcherCmdDst = Join-Path $resolvedOutput "trp.cmd"
    Copy-Item -LiteralPath $launcherCmdSrc -Destination $launcherCmdDst -Force

    $launcherPs1Src = Join-Path $scriptRoot "launcher\trp.ps1"
    $launcherPs1Dst = Join-Path $resolvedOutput "trp.ps1"
    Copy-Item -LiteralPath $launcherPs1Src -Destination $launcherPs1Dst -Force

    $tasksSrcDir = Join-Path $scriptRoot "tasks"
    $tasksDstDir = Join-Path $resolvedOutput "tasks"
    New-Item -ItemType Directory -Path $tasksDstDir -Force | Out-Null

    Get-ChildItem -LiteralPath $tasksSrcDir -Filter "*.py" -File | ForEach-Object {
        Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $tasksDstDir $_.Name) -Force
    }

    Write-Host "`nBuild erfolgreich abgeschlossen in: $resolvedOutput" -ForegroundColor Green
    Get-ChildItem -LiteralPath $resolvedOutput -File |
        Select-Object FullName, Length |
        Format-Table -AutoSize
    Get-ChildItem -LiteralPath $tasksDstDir -File |
        Select-Object FullName, Length |
        Format-Table -AutoSize

    if ($RunTests) {
        Write-Host "`nStarte Python-Unittests..." -ForegroundColor Cyan
        $testsDir = Join-Path $scriptRoot "tests"
        & $python -m unittest discover -s $testsDir -v
        if ($LASTEXITCODE -ne 0) {
            throw "Python-Tests fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }

    if ($BuildInstaller) {
        Write-Host "`nErzeuge Python-Installer ($InstallerMode)..." -ForegroundColor Cyan
        $installerScript = Join-Path $scriptRoot "installer\build-installer.ps1"
        & $installerScript -Mode $InstallerMode -Version $Version -PythonExe $python -SkipBuild
        if ($LASTEXITCODE -ne 0) {
            throw "Python-Installer-Build fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }

    Write-Host "Schnelltest (PowerShell):" -ForegroundColor Yellow
    Write-Host "  `"$launcherPs1Dst`" info"
    Write-Host "  `"$launcherPs1Dst`" `"trp://example?name=Steve&verbose`""
    Write-Host "Schnelltest (cmd.exe):" -ForegroundColor Yellow
    Write-Host "  `"$launcherCmdDst`" `"trp://example?name=Steve&verbose`""
}
finally {
    if (Test-Path -LiteralPath $stagingDir) {
        Remove-Item -LiteralPath $stagingDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
