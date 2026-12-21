param([switch]$SkipDatabase, [switch]$Queue, [switch]$ApiOnly)
$ErrorActionPreference = 'Stop'
$repo = Join-Path $PSScriptRoot '..'
$repo = (Resolve-Path -LiteralPath $repo).Path
$run = Join-Path $repo '.run'
$privateConfig = Join-Path $repo 'config.private.json'
if (-not $env:FORKLANE_CONFIG -and (Test-Path -LiteralPath $privateConfig)) {
  $env:FORKLANE_CONFIG = $privateConfig
}
New-Item -ItemType Directory -Force $run | Out-Null
if (-not $SkipDatabase) {
  docker info --format '{{.ServerVersion}}' | Out-Null
  if ($LASTEXITCODE -ne 0) { throw '请先启动 Docker Desktop' }
  docker inspect forklane-postgres *> $null
  if ($LASTEXITCODE -eq 0) { docker start forklane-postgres | Out-Null }
  else {
    docker volume create forklane_pgdata | Out-Null
    docker compose -f (Join-Path $repo 'compose.yaml') up -d postgres
    if ($LASTEXITCODE -ne 0) { throw '数据库启动失败' }
  }
  $ready = $false
  for ($i=0; $i -lt 30; $i++) {
    docker exec forklane-postgres pg_isready -U forklane -d forklane *> $null
    if ($LASTEXITCODE -eq 0) { $ready=$true; break }
    Start-Sleep -Seconds 1
  }
  if (-not $ready) { throw '数据库未就绪' }
}
& (Join-Path $PSScriptRoot 'use-database.ps1')
if (-not $env:FORKLANE_FFMPEG) {
  $detected = python -c "import imageio_ffmpeg; print(imageio_ffmpeg.get_ffmpeg_exe())" 2>$null
  if ($LASTEXITCODE -eq 0 -and $detected) { $env:FORKLANE_FFMPEG = $detected.Trim() }
}
if ($Queue) {
  docker compose -f (Join-Path $repo 'compose.yaml') up -d redis namesrv broker
  if ($LASTEXITCODE -ne 0) { throw 'Redis/RocketMQ 启动失败' }
  $topicReady = $false
  for ($i=0; $i -lt 45; $i++) {
    $topicResult = docker exec forklane-broker sh mqadmin updateTopic -n namesrv:9876 -c DefaultCluster -t forklane_jobs 2>&1
    if ($topicResult -match 'success') { $topicReady=$true; break }
    Start-Sleep -Seconds 1
  }
  if (-not $topicReady) { throw 'RocketMQ topic 创建失败' }
  if (-not $env:REDIS_URL) { $env:REDIS_URL='redis://127.0.0.1:56379/0' }
  if (-not $env:ROCKETMQ_NAMESRV) { $env:ROCKETMQ_NAMESRV='127.0.0.1:59876' }
}
elseif ($env:REDIS_URL -or $env:ROCKETMQ_NAMESRV) {
  throw '已设置队列环境变量，请使用 -Queue 启动匹配的 dispatcher 和 worker。'
}
$storageSettings = Join-Path $run 'oss.local.json'
if ($env:FORKLANE_CLUSTER_MODE -ne '1' -and -not $env:FORKLANE_STORAGE_BASE_URL -and
    (Test-Path -LiteralPath $storageSettings -PathType Leaf)) {
  & (Join-Path $PSScriptRoot 'use-local-storage.ps1') -SettingsPath $storageSettings
}
$originalSkillsDir = $env:FORKLANE_MCP_SKILLS_DIR
Push-Location $repo
try {
  if (-not $originalSkillsDir) { $env:FORKLANE_MCP_SKILLS_DIR = Join-Path $repo 'skills' }
  go run ./cmd/checkconfig
  if ($LASTEXITCODE -ne 0) { throw '模型或 OSS 配置校验失败；尚未停止现有 API 与 Worker。请检查 FORKLANE_CONFIG 指向的文件或 config.local.json 中的 storage 和模型配置。' }
  if (-not $env:HTTPS_PROXY) {
    $configPath = if ($env:FORKLANE_CONFIG) { $env:FORKLANE_CONFIG } else { Join-Path $repo 'config.local.json' }
    $config = Get-Content -Raw -LiteralPath $configPath | ConvertFrom-Json
    foreach ($target in @($config.jev.endpoint)) {
      if (-not $target) { continue }
      $targetUri = [uri]$target
      $systemProxy = [System.Net.Http.HttpClient]::DefaultProxy
      if ($systemProxy.IsBypassed($targetUri)) { continue }
      $proxyUri = $systemProxy.GetProxy($targetUri)
      if ($proxyUri.Scheme -in @('http', 'https') -and -not $proxyUri.UserInfo) {
        $env:HTTPS_PROXY = $proxyUri.AbsoluteUri
        Write-Output 'API and Worker will use the configured system HTTPS proxy'
        break
      }
    }
  }
  $processes = @('server')
  if (-not $ApiOnly) {
    $dispatcherExe = Join-Path $run 'dispatcher.exe'
    Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath -eq $dispatcherExe } | ForEach-Object { Stop-Process -Id $_.ProcessId }
    $processes += 'worker'
    if ($Queue) { $processes += 'dispatcher' }
  }
  foreach ($name in $processes) {
    $exe = Join-Path $run "$name.exe"
    # Stop only this project's executable before rebuilding it.
    Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath -and $_.ExecutablePath -eq $exe } | ForEach-Object { Stop-Process -Id $_.ProcessId }
    go build -o $exe "./cmd/$name"
    if ($LASTEXITCODE -ne 0) { throw "$name 编译失败" }
    $started = Start-Process -FilePath $exe -WorkingDirectory $repo -WindowStyle Hidden -RedirectStandardOutput (Join-Path $run "$name.out.log") -RedirectStandardError (Join-Path $run "$name.err.log") -PassThru
    Start-Sleep -Milliseconds 800
    if ($started.HasExited) { throw "$name 启动失败，请检查 .run/$name.err.log" }
  }
} finally {
  $env:FORKLANE_MCP_SKILLS_DIR = $originalSkillsDir
  Pop-Location
}
Write-Output 'Forklane API: http://127.0.0.1:8080/api/v1/health ; provider loaded from config'
