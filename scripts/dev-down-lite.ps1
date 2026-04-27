param(
    [switch]$KeepDockerMLService
)

$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = (Resolve-Path (Join-Path $scriptDir "..")).Path
$runDir = Join-Path $repoRoot ".run"
$pidsFile = Join-Path $runDir "dev-up-lite.pids.json"
$dockerComposeFile = Join-Path $repoRoot "infra\compose\docker-compose.yml"
$dockerConfigDir = Join-Path $repoRoot ".docker-config"

if (-not (Test-Path $pidsFile)) {
    Write-Host "[info] no lightweight session metadata was found"
    exit 0
}

$state = Get-Content -Path $pidsFile -Raw | ConvertFrom-Json

foreach ($propertyName in @("frontendPid", "backendPid")) {
    $pidValue = $state.$propertyName
    if (-not $pidValue) {
        continue
    }

    try {
        Stop-Process -Id $pidValue -Force -ErrorAction Stop
        Write-Host "[ok] stopped process $pidValue ($propertyName)"
    } catch {
        Write-Warning "Process $pidValue ($propertyName) is already stopped or inaccessible."
    }
}

if ((-not $KeepDockerMLService) -and $state.startedDockerMlService) {
    if (Get-Command docker -ErrorAction SilentlyContinue) {
        $env:DOCKER_CONFIG = $dockerConfigDir
        & docker compose -f $dockerComposeFile stop ml-service
        if ($LASTEXITCODE -eq 0) {
            Write-Host "[ok] stopped docker ml-service"
        } else {
            Write-Warning "docker compose stop ml-service exited with code $LASTEXITCODE"
        }
    } else {
        Write-Warning "docker was not found, so ml-service was not stopped."
    }
}

Remove-Item -Path $pidsFile -Force
