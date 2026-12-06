# Sprachneutrales Manifest-Plugin in PowerShell für den Go-TRP-Host
# Demonstriert die Nutzung einer Skriptsprache per task.<name>.json + env-Übergabe.

$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[Console]::InputEncoding = $utf8NoBom
[Console]::OutputEncoding = $utf8NoBom
$OutputEncoding = $utf8NoBom

function Write-JsonResult {
    param(
        [int]$Status,
        [string]$Message
    )
    $payload = [ordered]@{
        status  = $Status
        message = $Message
    } | ConvertTo-Json -Compress
    [Console]::Out.WriteLine($payload)
    [Console]::Out.Flush()
}

function Get-LastArg {
    param($ValuesObj, [string]$Key)
    if ($null -eq $ValuesObj) { return $null }
    foreach ($prop in $ValuesObj.PSObject.Properties) {
        if ($prop.Name.Equals($Key, [System.StringComparison]::OrdinalIgnoreCase)) {
            $arr = @($prop.Value)
            if ($arr.Count -gt 0) {
                return [string]$arr[$arr.Count - 1]
            }
        }
    }
    return $null
}

function Test-BoolFlag {
    param($ValuesObj, [string]$Key)
    $val = Get-LastArg -ValuesObj $ValuesObj -Key $Key
    if ($null -eq $val) { return $false }
    if ($val.Length -eq 0) { return $true }
    return @('1', 'true', 'yes') -contains $val.ToLowerInvariant()
}

# Schritt 1: Optionales --trp-describe (falls im Manifest keine description steht)
if ($args.Count -gt 0 -and $args[0] -eq '--trp-describe') {
    $desc = [ordered]@{
        name        = 'ps_demo'
        description = 'Manifest-gestütztes PowerShell-Plugin für den Go-Host.'
    } | ConvertTo-Json -Compress
    [Console]::Out.WriteLine($desc)
    [Console]::Out.Flush()
    exit 0
}

# Schritt 2: Request-JSON von stdin einlesen
try {
    $rawInput = [Console]::In.ReadToEnd()
    $request = $rawInput | ConvertFrom-Json
    if ($null -eq $request) {
        Write-JsonResult -Status 1 -Message 'Leerer Request auf stdin.'
        exit 1
    }
}
catch {
    Write-JsonResult -Status 1 -Message "Ungültiges Request-JSON auf stdin: $($_.Exception.Message)"
    exit 1
}

# Schritt 3: Live-Logs (inkl. env aus dem Manifest) zeilenweise nach stderr
if (Test-BoolFlag -ValuesObj $request.values -Key 'verbose') {
    [Console]::Error.WriteLine("[ps_demo] RawURL:                 $($request.rawUrl)")
    [Console]::Error.WriteLine("[ps_demo] HostDirectory:          $($request.hostDirectory)")
    [Console]::Error.WriteLine("[ps_demo] PowerShell:             $($PSVersionTable.PSVersion)")
    [Console]::Error.WriteLine("[ps_demo] TRP_DEMO_GREETING:      $env:TRP_DEMO_GREETING")
    [Console]::Error.WriteLine("[ps_demo] TRP_DEMO_MANIFEST_DIR:  $env:TRP_DEMO_MANIFEST_DIR")

    if ($null -ne $request.values) {
        $sortedProps = $request.values.PSObject.Properties | Sort-Object Name
        foreach ($prop in $sortedProps) {
            $joined = (@($prop.Value) -join ', ')
            [Console]::Error.WriteLine("[ps_demo] Values['$($prop.Name)'] = [$joined]")
        }
    }
}

# Schritt 4: Fehlerfall (Exit-Code 2) oder Erfolgs-JSON auf stdout
if (Test-BoolFlag -ValuesObj $request.values -Key 'fail') {
    Write-JsonResult -Status 2 -Message 'Simulierter Fehler aus dem PowerShell-Manifest-Plugin.'
    exit 2
}

$name = Get-LastArg -ValuesObj $request.values -Key 'name'
if ([string]::IsNullOrWhiteSpace($name)) {
    $name = 'Welt'
}

$greeting = if ($env:TRP_DEMO_GREETING) { $env:TRP_DEMO_GREETING } else { 'Hallo' }
Write-JsonResult -Status 0 -Message "$greeting $name aus PowerShell ($($PSVersionTable.PSVersion)) via Manifest!"
exit 0
