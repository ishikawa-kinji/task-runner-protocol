$ErrorActionPreference = "Continue"

$appPath = Join-Path $PSScriptRoot "trp.pyzw"
$runtimePython = Join-Path $PSScriptRoot "runtime\python.exe"

$pythonExe = $null
$extraPrefix = @()

if ($env:TRP_PYTHON) {
    $candidate = $env:TRP_PYTHON.Trim('"')
    if ($candidate) {
        $pythonExe = $candidate
    }
}

if (-not $pythonExe -and (Test-Path -LiteralPath $runtimePython -PathType Leaf)) {
    $pythonExe = $runtimePython
}

if (-not $pythonExe) {
    $candidates = Get-Command -All python.exe -ErrorAction SilentlyContinue |
        Where-Object { $_.Source -and ($_.Source -notmatch '\\WindowsApps\\') } |
        Select-Object -ExpandProperty Source -Unique

    foreach ($candidate in $candidates) {
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            $pythonExe = $candidate
            break
        }
    }
}

if (-not $pythonExe) {
    $pyLauncher = Get-Command py.exe -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source
    if ($pyLauncher) {
        $pythonExe = $pyLauncher
        $extraPrefix = @("-3")
    }
}

if (-not $pythonExe) {
    $pythonExe = "python"
}

& $pythonExe @extraPrefix $appPath @args
exit $LASTEXITCODE
