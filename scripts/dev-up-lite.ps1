param(
    [string]$BackendHost = "127.0.0.1",
    [int]$BackendPort = 8081,
    [string]$FrontendHost = "127.0.0.1",
    [int]$FrontendPort = 3000,
    [string]$MLHost = "127.0.0.1",
    [int]$MLPort = 8090,
    [switch]$SkipFrontend,
    [switch]$UseLocalMLService,
    [ValidateSet("browser", "auto", "http")]
    [string]$FetchMode = "browser",
    [int]$BrowserBudgetMs = 3500,
    [string]$BrowserPath = "",
    [string]$ApiKey = "dev-api-key",
    [string]$MlApiKey = "ml-internal-dev-key"
)

$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = (Resolve-Path (Join-Path $scriptDir "..")).Path
$runDir = Join-Path $repoRoot ".run"
$logDir = Join-Path $runDir "logs"
$pidsFile = Join-Path $runDir "dev-up-lite.pids.json"
$backendDir = Join-Path $repoRoot "backend"
$backendExe = Join-Path $backendDir "api.exe"
$frontendDir = Join-Path $repoRoot "frontend"
$frontendNodeModules = Join-Path $frontendDir "node_modules"
$seedPath = Join-Path $repoRoot "seed\market_listings.csv"
$dockerComposeFile = Join-Path $repoRoot "infra\compose\docker-compose.yml"
$dockerConfigDir = Join-Path $repoRoot ".docker-config"
$nodeExe = Join-Path $env:ProgramFiles "nodejs\node.exe"
$npmCli = Join-Path $env:ProgramFiles "nodejs\node_modules\npm\bin\npm-cli.js"

function Test-PortInUse {
    param(
        [string]$HostName,
        [int]$Port
    )

    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $async = $client.BeginConnect($HostName, $Port, $null, $null)
        if (-not $async.AsyncWaitHandle.WaitOne(500)) {
            return $false
        }

        $client.EndConnect($async)
        return $true
    } catch {
        return $false
    } finally {
        $client.Dispose()
    }
}

function Wait-Http {
    param(
        [string]$Name,
        [string]$Url,
        [int]$Attempts = 40
    )

    for ($attempt = 1; $attempt -le $Attempts; $attempt++) {
        try {
            $response = Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 2
            if ($response.StatusCode -ge 200 -and $response.StatusCode -lt 300) {
                Write-Host "[ok] $Name is ready: $Url"
                return $true
            }
        } catch {
        }

        Start-Sleep -Seconds 1
    }

    return $false
}

function Resolve-BrowserBinary {
    param([string]$ConfiguredPath)

    if ($ConfiguredPath -and (Test-Path $ConfiguredPath)) {
        return $ConfiguredPath
    }

    $candidates = @(
        "C:\Program Files\Google\Chrome\Application\chrome.exe",
        "C:\Program Files (x86)\Google\Chrome\Application\chrome.exe",
        "C:\Program Files\Microsoft\Edge\Application\msedge.exe",
        "C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
    )

    foreach ($candidate in $candidates) {
        if (Test-Path $candidate) {
            return $candidate
        }
    }

    return ""
}

function Start-LoggedProcess {
    param(
        [string]$Name,
        [string]$FilePath,
        [string[]]$Arguments,
        [string]$WorkingDirectory,
        [string]$StdOutPath,
        [string]$StdErrPath
    )

    if (-not (Test-Path $FilePath)) {
        throw "$Name executable was not found: $FilePath"
    }

    Write-Host "[info] starting $Name"
    $startProcessParams = @{
        FilePath               = $FilePath
        WorkingDirectory       = $WorkingDirectory
        RedirectStandardOutput = $StdOutPath
        RedirectStandardError  = $StdErrPath
        WindowStyle            = "Hidden"
        PassThru               = $true
    }
    if ($Arguments -and $Arguments.Count -gt 0) {
        $startProcessParams.ArgumentList = $Arguments
    }

    return Start-Process @startProcessParams
}

if (Test-Path $pidsFile) {
    throw "Found an existing lite session file at $pidsFile. Run scripts/dev-down-lite.ps1 first."
}

New-Item -ItemType Directory -Force -Path $runDir | Out-Null
New-Item -ItemType Directory -Force -Path $logDir | Out-Null

if (-not (Test-Path $backendExe)) {
    throw "backend/api.exe was not found. This lightweight mode depends on the prebuilt Windows binary."
}
if (-not (Test-Path $seedPath)) {
    throw "Seed dataset was not found: $seedPath"
}

if (Test-PortInUse -HostName $BackendHost -Port $BackendPort) {
    throw "Backend port is already in use: $BackendHost`:$BackendPort"
}
if ((-not $SkipFrontend) -and (Test-PortInUse -HostName $FrontendHost -Port $FrontendPort)) {
    throw "Frontend port is already in use: $FrontendHost`:$FrontendPort"
}

$browserBinary = Resolve-BrowserBinary -ConfiguredPath $BrowserPath
if ($FetchMode -eq "browser" -and -not $browserBinary) {
    throw "No Chrome or Edge binary was found for browser fetch mode."
}
if (-not $browserBinary) {
    Write-Warning "No local browser binary was detected. Real Avito/Cian URLs may still return 403 in auto/http mode."
}

$env:APP_ENV = "dev"
$env:HTTP_ADDR = "$BackendHost`:$BackendPort"
$env:ML_SERVICE_BASE_URL = "http://$MLHost`:$MLPort"
$env:ML_SERVICE_API_KEY = $MlApiKey
$env:API_KEY = $ApiKey
$env:PUBLIC_AUTH_ENABLED = "false"
$env:POSTGRES_DSN = ""
$env:SEED_DATASET_PATH = $seedPath
$env:SEED_IMPORT_ENABLED = "true"
$env:ASYNC_IN_PROCESS = "true"
$env:LISTING_HTML_FETCH_MODE = $FetchMode
$env:LISTING_HTML_BROWSER_BUDGET_MS = "$BrowserBudgetMs"
$env:NEXT_PUBLIC_API_BASE_URL = "http://$BackendHost`:$BackendPort"
$env:NEXT_PUBLIC_API_KEY = $ApiKey
$env:DOCKER_CONFIG = $dockerConfigDir

if ($browserBinary) {
    $env:LISTING_HTML_BROWSER_PATH = $browserBinary
}

$startedDockerMlService = $false
if (-not (Wait-Http -Name "ml-service" -Url "http://$MLHost`:$MLPort/healthz" -Attempts 2)) {
    if ($UseLocalMLService) {
        throw "ml-service is not reachable on http://$MLHost`:$MLPort/healthz. Start it locally first or omit -UseLocalMLService."
    }

    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw "docker was not found and ml-service is not already running."
    }

    New-Item -ItemType Directory -Force -Path $dockerConfigDir | Out-Null
    Write-Host "[info] starting ml-service via docker compose"
    & docker compose -f $dockerComposeFile up -d ml-service
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to start ml-service via docker compose."
    }
    $startedDockerMlService = $true

    if (-not (Wait-Http -Name "ml-service" -Url "http://$MLHost`:$MLPort/healthz" -Attempts 60)) {
        throw "ml-service did not become ready on http://$MLHost`:$MLPort/healthz"
    }
}

$backendStdOut = Join-Path $logDir "backend-lite.out.log"
$backendStdErr = Join-Path $logDir "backend-lite.err.log"
$frontendStdOut = Join-Path $logDir "frontend-lite.out.log"
$frontendStdErr = Join-Path $logDir "frontend-lite.err.log"

$backendProcess = Start-LoggedProcess `
    -Name "backend" `
    -FilePath $backendExe `
    -Arguments @() `
    -WorkingDirectory $backendDir `
    -StdOutPath $backendStdOut `
    -StdErrPath $backendStdErr

if (-not (Wait-Http -Name "backend" -Url "http://$BackendHost`:$BackendPort/healthz" -Attempts 30)) {
    try {
        Stop-Process -Id $backendProcess.Id -Force -ErrorAction Stop
    } catch {
    }
    throw "backend did not become ready. See $backendStdOut and $backendStdErr"
}

$frontendProcess = $null
if (-not $SkipFrontend) {
    if (-not (Test-Path $frontendNodeModules)) {
        Write-Warning "frontend/node_modules is missing. Frontend was skipped."
    } elseif ((-not (Test-Path $nodeExe)) -or (-not (Test-Path $npmCli))) {
        Write-Warning "Node.js or npm-cli.js was not found under Program Files. Frontend was skipped."
    } else {
        $frontendProcess = Start-LoggedProcess `
            -Name "frontend" `
            -FilePath $nodeExe `
            -Arguments @($npmCli, "run", "dev", "--", "--hostname", $FrontendHost, "--port", "$FrontendPort") `
            -WorkingDirectory $frontendDir `
            -StdOutPath $frontendStdOut `
            -StdErrPath $frontendStdErr

        if (-not (Wait-Http -Name "frontend" -Url "http://$FrontendHost`:$FrontendPort" -Attempts 45)) {
            Write-Warning "Frontend did not become ready in time. Check $frontendStdOut and $frontendStdErr"
        }
    }
}

@{
    backendPid = $backendProcess.Id
    frontendPid = if ($frontendProcess) { $frontendProcess.Id } else { $null }
    backendUrl = "http://$BackendHost`:$BackendPort"
    frontendUrl = if ($frontendProcess) { "http://$FrontendHost`:$FrontendPort" } else { $null }
    mlServiceUrl = "http://$MLHost`:$MLPort"
    startedDockerMlService = $startedDockerMlService
} | ConvertTo-Json | Set-Content -Path $pidsFile

Write-Host ""
Write-Host "[ready] lightweight local environment is up"
Write-Host "  backend:   http://$BackendHost`:$BackendPort"
Write-Host "  ml-service:http://$MLHost`:$MLPort"
if ($frontendProcess) {
    Write-Host "  frontend:  http://$FrontendHost`:$FrontendPort"
}
Write-Host ""
Write-Host "[info] this mode uses in-memory jobs and valuations inside backend/api.exe"
Write-Host "[info] use LISTING_HTML_FETCH_MODE=$FetchMode and browser fallback from the local machine"
Write-Host "[info] stop with: powershell -ExecutionPolicy Bypass -File scripts/dev-down-lite.ps1"
