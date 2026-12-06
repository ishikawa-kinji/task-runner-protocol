<#
.SYNOPSIS
    Baut die sprachidiomatische Python-zipapp-Variante von TRP (EAFP, argparse, logging, ast-Discovery).
#>
[CmdletBinding()]
param(
    [string]$PythonExe = "",
    [string]$OutputDir = "",
    [switch]$RunTests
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

    throw "Keine funktionierende python.exe außerhalb von WindowsApps gefunden."
}

$scriptRoot = $PSScriptRoot
$resolvedOutput = if ($OutputDir) { $OutputDir } else { Join-Path $scriptRoot "dist" }
$python = Resolve-WorkingPython -ExplicitPath $PythonExe

Write-Host "Verwende Python: $python" -ForegroundColor Cyan

$srcPackageDir = Join-Path $scriptRoot "src\trp"
$stagingDir = Join-Path ([System.IO.Path]::GetTempPath()) ("trp-py-idiomatic-" + [System.Guid]::NewGuid().ToString("N"))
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

    Copy-Item -LiteralPath (Join-Path $scriptRoot "launcher\trp.cmd") -Destination (Join-Path $resolvedOutput "trp.cmd") -Force
    Copy-Item -LiteralPath (Join-Path $scriptRoot "launcher\trp.ps1") -Destination (Join-Path $resolvedOutput "trp.ps1") -Force

    $tasksDstDir = Join-Path $resolvedOutput "tasks"
    New-Item -ItemType Directory -Path $tasksDstDir -Force | Out-Null
    Get-ChildItem -LiteralPath (Join-Path $scriptRoot "tasks") -Filter "*.py" -File | ForEach-Object {
        Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $tasksDstDir $_.Name) -Force
    }

    Write-Host "`nBuild erfolgreich abgeschlossen in: $resolvedOutput" -ForegroundColor Green
    Get-ChildItem -LiteralPath $resolvedOutput -Recurse -File |
        Select-Object FullName, Length |
        Format-Table -AutoSize

    if ($RunTests) {
        Write-Host "`nStarte Python-Unittests..." -ForegroundColor Cyan
        & $python -m unittest discover -s (Join-Path $scriptRoot "tests") -v
        if ($LASTEXITCODE -ne 0) {
            throw "Python-Tests fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }
}
finally {
    if (Test-Path -LiteralPath $stagingDir) {
        Remove-Item -LiteralPath $stagingDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
