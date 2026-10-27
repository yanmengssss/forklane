$ErrorActionPreference = 'Stop'
$run = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../.run'))
# Stop only Forklane binaries while retaining the database and its persistent volume.
Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and ( $_.ExecutablePath -eq (Join-Path $run 'server.exe') -or $_.ExecutablePath -eq (Join-Path $run 'worker.exe') -or $_.ExecutablePath -eq (Join-Path $run 'dispatcher.exe') ) } | ForEach-Object { Stop-Process -Id $_.ProcessId }
Write-Output 'Forklane API/worker/dispatcher stopped; PostgreSQL data retained.'
