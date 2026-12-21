param(
  [Parameter(Mandatory)][string]$Email,
  [string]$Name,
  [string]$Owner,
  [switch]$Reset
)
$ErrorActionPreference = 'Stop'
& (Join-Path $PSScriptRoot 'use-database.ps1')
$arguments = @('-email', $Email)
if ($Name) { $arguments += @('-name', $Name) }
if ($Owner) { $arguments += @('-owner', $Owner) }
if ($Reset) { $arguments += '-reset' }
Push-Location (Join-Path $PSScriptRoot '..')
try {
  go run ./cmd/account @arguments
  if ($LASTEXITCODE -ne 0) { throw '未完成账号操作' }
} finally { Pop-Location }
