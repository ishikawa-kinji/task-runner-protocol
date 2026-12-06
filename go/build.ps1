<#
.SYNOPSIS
    Baut die Go-Subprocess-Distribution (trp.exe, trpw.exe und tasks\task.*.exe) mit CGO_ENABLED=0, optional inkl. Tests & Inno-Setup-Installer.
.PARAMETER GoExe
    Optionaler expliziter Pfad zur go.exe.
.PARAMETER OutputDir
    Zielverzeichnis für den Build (Standard: <ScriptDir>\dist).
.PARAMETER Version
    Version für den optional gebauten Installer.
#>
[CmdletBinding()]
param(
    [string]$GoExe = "",
    [string]$OutputDir = "",
    [string]$Version = "1.0.0",
    [switch]$RunTests,
    [switch]$BuildInstaller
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

    throw "Kein go.exe gefunden. Bitte -GoExe angeben oder Go zum PATH hinzufügen."
}

function Invoke-GoBuild {
    param(
        [string]$GoBinary,
        [string]$WorkDir,
        [string]$OutFile,
        [string]$Pkg,
        [string]$LdFlags
    )

    & $GoBinary build -C $WorkDir -trimpath "-ldflags=$LdFlags" -o $OutFile $Pkg
    if ($LASTEXITCODE -ne 0) {
        throw "go build für '$Pkg' -> '$OutFile' fehlgeschlagen (Exit-Code $LASTEXITCODE)."
    }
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

    $trpOut = Join-Path $resolvedOutput "trp.exe"
    $trpwOut = Join-Path $resolvedOutput "trpw.exe"
    $playVideoOut = Join-Path $tasksOutDir "task.play_video.exe"
    $exampleOut = Join-Path $tasksOutDir "task.example.exe"

    Invoke-GoBuild -GoBinary $go -WorkDir $scriptRoot -OutFile $trpOut -Pkg "./cmd/trp" -LdFlags "-s -w"
    Invoke-GoBuild -GoBinary $go -WorkDir $scriptRoot -OutFile $trpwOut -Pkg "./cmd/trp" -LdFlags "-s -w -H=windowsgui -X trp/internal/ui.guiMode=true"
    Invoke-GoBuild -GoBinary $go -WorkDir $scriptRoot -OutFile $playVideoOut -Pkg "./cmd/task_play_video" -LdFlags "-s -w"
    Invoke-GoBuild -GoBinary $go -WorkDir $scriptRoot -OutFile $exampleOut -Pkg "./cmd/task_example" -LdFlags "-s -w"

    Write-Host "`nBuild erfolgreich abgeschlossen in: $resolvedOutput" -ForegroundColor Green
    Get-ChildItem -LiteralPath $resolvedOutput -File |
        Select-Object FullName, Length |
        Format-Table -AutoSize
    Get-ChildItem -LiteralPath $tasksOutDir -File |
        Select-Object FullName, Length |
        Format-Table -AutoSize

    if ($RunTests) {
        Write-Host "`nStarte Go-Tests..." -ForegroundColor Cyan
        & $go test -C $scriptRoot -v ./...
        if ($LASTEXITCODE -ne 0) {
            throw "Go-Tests fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }

    if ($BuildInstaller) {
        Write-Host "`nErzeuge Go-Installer..." -ForegroundColor Cyan
        $installerScript = Join-Path $scriptRoot "installer\build-installer.ps1"
        & $installerScript -Version $Version -GoExe $go -SkipBuild
        if ($LASTEXITCODE -ne 0) {
            throw "Go-Installer-Build fehlgeschlagen (Exit-Code $LASTEXITCODE)."
        }
    }

    Write-Host "Schnelltest:" -ForegroundColor Yellow
    Write-Host "  `"$trpOut`" info"
    Write-Host "  `"$trpOut`" `"trp://example?name=Steve&verbose`""
}
finally {
    if ($null -eq $prevCgo) {
        Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }
    else {
        $env:CGO_ENABLED = $prevCgo
    }
}
