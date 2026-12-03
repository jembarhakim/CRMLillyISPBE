$ErrorActionPreference = 'Stop'

$taskName = 'LilyISP WhatsApp Service'
$taskUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
$nodePath = (Get-Command node.exe -ErrorAction Stop).Source
$port = 3002
if ($env:WHATSAPP_SERVICE_PORT -and -not [int]::TryParse($env:WHATSAPP_SERVICE_PORT, [ref]$port)) {
    throw 'WHATSAPP_SERVICE_PORT must be a valid port number.'
}
$runnerPath = Join-Path $PSScriptRoot 'run-windows-service.ps1'
$powerShellPath = Join-Path $PSHOME 'powershell.exe'
$arguments = '-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "{0}" -NodePath "{1}" -Port {2}' -f $runnerPath, $nodePath, $port

$action = New-ScheduledTaskAction -Execute $powerShellPath -Argument $arguments -WorkingDirectory $PSScriptRoot
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $taskUser
$principal = New-ScheduledTaskPrincipal -UserId $taskUser -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet `
    -StartWhenAvailable `
    -RestartCount 5 `
    -RestartInterval (New-TimeSpan -Minutes 1) `
    -MultipleInstances IgnoreNew `
    -ExecutionTimeLimit ([TimeSpan]::Zero)

Register-ScheduledTask `
    -TaskName $taskName `
    -Action $action `
    -Trigger $trigger `
    -Principal $principal `
    -Settings $settings `
    -Description 'Starts and monitors the LilyISP WhatsApp service when this Windows user signs in.' `
    -Force | Out-Null

Start-ScheduledTask -TaskName $taskName
Write-Host "Installed and started '$taskName'. It will wait if port $port is occupied and start after it becomes available."
