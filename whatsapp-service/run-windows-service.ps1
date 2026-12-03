param(
    [Parameter(Mandatory = $true)]
    [string]$NodePath,
    [int]$Port = 3002
)

$ErrorActionPreference = 'Stop'
$logPath = Join-Path $PSScriptRoot 'whatsapp-service-output.log'
$taskLogPath = Join-Path $PSScriptRoot 'whatsapp-service-task.log'
$entryPoint = Join-Path $PSScriptRoot 'index.js'

if (@(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue).Count -gt 0) {
    Add-Content -Path $taskLogPath -Encoding UTF8 -Value "[$(Get-Date -Format o)] Port $Port is occupied. Waiting before starting WhatsApp service."
    do {
        Start-Sleep -Seconds 5
    } while (@(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue).Count -gt 0)
}

Add-Content -Path $taskLogPath -Encoding UTF8 -Value "[$(Get-Date -Format o)] Starting WhatsApp service."
$commandLine = '"{0}" "{1}" >> "{2}" 2>&1' -f $NodePath, $entryPoint, $logPath
& $env:ComSpec /d /c $commandLine
$exitCode = $LASTEXITCODE
Add-Content -Path $taskLogPath -Encoding UTF8 -Value "[$(Get-Date -Format o)] WhatsApp service exited with code $exitCode."
exit $exitCode
