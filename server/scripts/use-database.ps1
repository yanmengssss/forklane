if (-not $env:DATABASE_URL) {
  $databasePort = 54329
  if (Get-Command docker -ErrorAction SilentlyContinue) {
    $bindings = docker port forklane-postgres 5432/tcp 2>$null
    foreach ($binding in $bindings) {
      if ($binding -match '^(?:127\.0\.0\.1|0\.0\.0\.0):(\d+)$') {
        $databasePort = [int]$Matches[1]
        break
      }
    }
  }
  $env:DATABASE_URL="postgres://forklane:forklane_local_dev@127.0.0.1:$databasePort/forklane?sslmode=disable"
}
