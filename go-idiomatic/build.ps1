<#
.SYNOPSIS
    Baut die sprachidiomatische Go-Variante von TRP (CGO_ENABLED=0, getrennte Entrypoints cmd/trp & cmd/trpw).
#>
[CmdletBinding()]
param(
    [string]$GoExe = "",
    [string]$OutputDir = "",
    [switch]$RunTests
)

$ErrorActionPreference = "Stop"

function Resolve-GoExecutable {
    param([string]$ExplicitPath)

    if ($ExplicitPath) {
        if (-not (Test-Path -LiteralPath $ExplicitPath -PathType Leaf)) {
            throw "Angegebenes Go-Executable nicht gefunden: $ExplicitPath"
        }
        return (Resolve-Path -LiteralPath $ExplicitPath).Path
    }

    $cmd = Get-Command go -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd -and $cmd.Source -and (Test-Path -LiteralPath $cmd.Source -PathType Leaf)) {
        return $cmd.Source
    }

    $fallback = "C:\Apps\Go\bin\go.exe"
    if (Test-Path -LiteralPath $fallback -PathType Leaf) {
        return $fallback
    }

    throw "Kein go.exe gefunden."
}

$scriptRoot = $PSScriptRoot
$resolvedOutput = if ($OutputDir) { $OutputDir } else { Join-Path $scriptRoot "dist" }
$tasksOutDir = Join-Path $resolvedOutput "tasks"
$go = Resolve-GoExecutable -ExplicitPath $GoExe

Write-Host "Verwende Go: $go" -ForegroundColor Cyan
New-Item -ItemType Directory -Path $tasksOutDir -Force | Out-Null

$prevCgo = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = "0"

    $builds = @(
        @{ Out = (Join-Path $resolvedOutput "trp.exe"); Pkg = "./cmd/trp"; Ld = "-s -w" },
        @{ Out = (Join-Path $resolvedOutput "trpw.exe"); Pkg = "./cmd/trpw"; Ld = "-s -w -H=windowsgui" },
        @{ Out = (Join-Path $tasksOutDir "task.play_video.exe"); Pkg = "./cmd/task_play_video"; Ld = "-s -w" },
        @{ Out = (Join-Path $tasksOutDir "task.example.exe"); Pkg = "./cmd/task_example"; Ld = "-s -w" }
    )

    foreach ($b in $builds) {
        & $go build -C $scriptRoot -trimpath "-ldflags=$($b.Ld)" -o $b.Out $b.Pkg
        if ($LASTEXITCODE -ne 0) {
            throw "go build für '$($b.Pkg)' fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }

    Write-Host "`nBuild erfolgreich abgeschlossen in: $resolvedOutput" -ForegroundColor Green
    Get-ChildItem -LiteralPath $resolvedOutput -Recurse -File |
        Select-Object FullName, Length |
        Format-Table -AutoSize

    if ($RunTests) {
        Write-Host "`nStarte Go-Tests..." -ForegroundColor Cyan
        & $go test -C $scriptRoot -v ./...
        if ($LASTEXITCODE -ne 0) {
            throw "Go-Tests fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }
}
finally {
    if ($null -eq $prevCgo) {
        Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }
    else {
        $env:CGO_ENABLED = $prevCgo
    }
}
