# Load only the local file service settings for this API/worker launch.
param([Parameter(Mandatory)][string]$SettingsPath)
$ErrorActionPreference = 'Stop'
$settings = Get-Content -Raw -LiteralPath $SettingsPath | ConvertFrom-Json
$baseRoot = (Resolve-Path -LiteralPath $settings.baseRoot).Path
$baseEnv = Join-Path $baseRoot '.env'
$python = Join-Path $baseRoot '.venv\Scripts\python.exe'
if (-not (Test-Path -LiteralPath $baseEnv -PathType Leaf)) {
  throw '本机文件服务缺少 .env，请检查 oss.local.json 中的 baseRoot。'
}
$env:FORKLANE_STORAGE_BASE_URL = 'http://127.0.0.1:8000'
$env:FORKLANE_OSS_REGION = $settings.region
if (-not (Get-NetTCPConnection -LocalPort 8000 -State Listen -ErrorAction SilentlyContinue)) {
  Push-Location $baseRoot
  try {
    docker compose --env-file .env.local -f compose.yaml -f compose.local.yaml up -d --no-recreate postgres redis
    if ($LASTEXITCODE -ne 0) { throw '本机文件服务的数据库或 Redis 无法启动。' }
    $proc = Start-Process -FilePath $python -WorkingDirectory $baseRoot -ArgumentList @(
      '-m', 'uvicorn', 'ye_base_server.main:app', '--host', '127.0.0.1', '--port', '8000', '--no-access-log'
    ) -WindowStyle Hidden -PassThru
    for ($i=0; $i -lt 40; $i++) {
      if ($proc.HasExited) { throw '本机文件服务启动失败。' }
      if (Get-NetTCPConnection -LocalPort 8000 -State Listen -ErrorAction SilentlyContinue) { break }
      Start-Sleep -Milliseconds 300
    }
  } finally { Pop-Location }
}
$info = Invoke-RestMethod -Uri "$env:FORKLANE_STORAGE_BASE_URL/openapi.json" -TimeoutSec 5
if (-not $info.paths.'/api/v1/files/get-token' -or -not $info.paths.'/api/v1/files/upload-path') {
  throw '本机 8000 端口未运行预期的 BaseServer。'
}
# Never persist or print the cloud credentials.
foreach ($entry in Get-Content -LiteralPath $baseEnv) {
  if ($entry -match '^APP_QINIU_(ACCESS_KEY|SECRET_KEY)=(.+)$') {
    [Environment]::SetEnvironmentVariable('FORKLANE_OSS_' + $Matches[1], $Matches[2].Trim().Trim('"').Trim("'"), 'Process')
  }
}
if (-not $env:FORKLANE_OSS_ACCESS_KEY -or -not $env:FORKLANE_OSS_SECRET_KEY) {
  throw '本机文件服务未配置七牛签名读取所需的凭据。'
}
