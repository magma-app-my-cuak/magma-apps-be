#Requires -Version 7.2
[CmdletBinding()]
param(
    [ValidateRange(1024, 65535)]
    [int]$Port = 18080,
    [switch]$KeepStack
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Assert-Result([bool]$Condition, [string]$Message) {
    if (-not $Condition) { throw $Message }
}

function Invoke-Compose {
    & docker @composeArgs @args
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose operation failed ($($args[0]), exit $LASTEXITCODE)." }
}

function Invoke-API {
    param(
        [string]$Route,
        [string]$Method = 'GET',
        [int]$Expected = 200,
        [hashtable]$Headers = @{},
        [hashtable]$Body,
        [switch]$Operator,
        [switch]$StartOperatorSession
    )
    $request = @{
        Uri = "$baseURL$Route"; Method = $Method; Headers = $Headers; NoProxy = $true
        SkipHttpErrorCheck = $true; TimeoutSec = 8
    }
    if ($StartOperatorSession) {
        $request.SessionVariable = 'operatorLoginSession'
    } elseif ($Operator) {
        $request.WebSession = $operatorSession
    }
    if ($Method -eq 'POST') { $Headers.Origin = $baseURL }
    if ($null -ne $Body) {
        $request.ContentType = 'application/json'
        $request.Body = ConvertTo-Json -InputObject $Body -Depth 8 -Compress
    }
    $response = Invoke-WebRequest @request
    $envelope = ConvertFrom-Json -InputObject $response.Content -AsHashtable -Depth 12
    Assert-Result ($response.StatusCode -eq $Expected) "$Method $Route returned $($response.StatusCode), expected $Expected (request $($envelope.request_id))."
    Assert-Result ($envelope.Contains('payload') -and -not [string]::IsNullOrWhiteSpace($envelope.request_id)) "$Method $Route returned an invalid envelope."
    if ($Expected -ge 400) { Assert-Result ($envelope.payload.error.code -eq $Expected) "$Route returned a different error code." }
    if ($StartOperatorSession) { $script:operatorSession = $operatorLoginSession }
    return $envelope.payload
}

function Invoke-FixtureSQL([string]$Query) {
    $Query | & docker @composeArgs exec -T db psql -Xq -v ON_ERROR_STOP=1 -U cuak_rehearsal -d cuak_rehearsal
    if ($LASTEXITCODE -ne 0) { throw 'SQL fixture operation failed in the isolated rehearsal database.' }
}

function New-Preview {
    Invoke-API -Route '/api/v1/operator/broadcasts/preview' -Method POST -Expected 201 -Operator -Body @{
        category = 'check_in_request'; message = 'Silakan lakukan check-in.'
        filter = @{ district_id = 'demo-a' }
    }
}

function Send-Confirmation([string]$PreviewID, [string]$Key, [int]$Expected = 202) {
    $headers = @{ 'Idempotency-Key' = $Key }
    Invoke-API -Route '/api/v1/operator/broadcasts' -Method POST -Expected $Expected -Operator -Headers $headers -Body @{ preview_id = $PreviewID }
}

function Send-ConcurrentConfirmations([string]$PreviewID, [string]$Key) {
    $route = "$baseURL/api/v1/operator/broadcasts"
    $cookie = $operatorSession.Cookies.GetCookieHeader([Uri]$route)
    $json = ConvertTo-Json -InputObject @{ preview_id = $PreviewID } -Compress
    $keys = @($Key, [Guid]::NewGuid().ToString())
    $keys | ForEach-Object -ThrottleLimit 2 -Parallel {
        $request = @{
            Uri = $using:route; Method = 'POST'; ContentType = 'application/json'
            Body = $using:json; NoProxy = $true; TimeoutSec = 8; SkipHttpErrorCheck = $true
            Headers = @{ Cookie = $using:cookie; Origin = $using:baseURL; 'Idempotency-Key' = $_ }
        }
        $response = Invoke-WebRequest @request
        if ($response.StatusCode -ne 202) {
            throw "Concurrent confirmation returned HTTP $($response.StatusCode)."
        }
        (ConvertFrom-Json -InputObject $response.Content -AsHashtable).payload
    }
}

function Get-FinishedBatch([string]$BatchID, [string]$ExpectedBatch, [string]$ExpectedRecipient) {
    $timer = [Diagnostics.Stopwatch]::StartNew()
    do {
        $batch = Invoke-API -Route "/api/v1/operator/broadcasts/$BatchID" -Operator
        if ($batch.status -ne 'queued') {
            Assert-Result ($batch.status -eq $ExpectedBatch -and $batch.mode -eq 'simulation' -and
                @($batch.recipients).Count -eq 1 -and $batch.recipients[0].status -eq $ExpectedRecipient) 'Unexpected broadcast result.'
            Write-Host "PASS worker outcome $ExpectedBatch ($($timer.ElapsedMilliseconds) ms polling)"
            return
        }
        Start-Sleep -Seconds 1
    } while ($timer.Elapsed.TotalSeconds -lt 60)
    throw "Batch $BatchID stayed queued."
}

function Set-MockOutcome([string]$Outcome) {
    $config = Get-Content -LiteralPath $envFile -Raw
    $config = $config -replace '(?m)^BROADCAST_MOCK_OUTCOME=[^\r\n]+', "BROADCAST_MOCK_OUTCOME=$Outcome"
    Set-Content -LiteralPath $envFile -Value $config -NoNewline -Encoding utf8
    $null = Invoke-Compose up -d --no-deps --force-recreate worker
}

$null = & docker info --format '{{.ServerVersion}}'
if ($LASTEXITCODE -ne 0) { throw 'Docker Engine is unavailable. Rehearsal did not start.' }
$project = 'cuak-rehearsal-' + [Guid]::NewGuid().ToString('N').Substring(0, 12)
$baseURL = "http://127.0.0.1:$Port"
$envFile = Join-Path ([IO.Path]::GetTempPath()) "$project.env"
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$appImage = "cuak-app:$project"
$composeArgs = @('compose','--project-directory',$root,'--file',(Join-Path $root 'compose.yaml'),
    '--project-name',$project,'--env-file',$envFile)
$operatorPassword = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24))
$demoToken = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$jwtSecret = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$dbPassword = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24))
$operatorSession = $null
$familyID = '00000000-0000-4000-8000-000000000101'
$mobileID = '00000000-0000-4000-8000-000000000001'
$applied = $false
$priorEnv = @{}
$isolatedEnv = @{
    CUAK_HTTP_PORT = [string]$Port; CUAK_ENV_FILE = $envFile; CUAK_APP_IMAGE = $appImage
    DB_USER = 'cuak_rehearsal'; DB_NAME = 'cuak_rehearsal'; DB_PASS = $dbPassword
}

try {
    @(
        "CUAK_HTTP_PORT=$Port"
        "CUAK_ENV_FILE='$($envFile.Replace('\','/'))'"
        "CUAK_APP_IMAGE=$appImage"
        "DB_USER=$($isolatedEnv.DB_USER)"
        "DB_NAME=$($isolatedEnv.DB_NAME)"
        "DB_PASS=$dbPassword"
        'APP_ENV=development'
        'DEMO_MODE=true'
        "DEMO_MOBILE_TOKEN=$demoToken"
        "MOBILE_JWT_SECRET=$jwtSecret"
        'OPERATOR_USERNAME=operator-rehearsal'
        "OPERATOR_PASSWORD=$operatorPassword"
        'OPERATOR_REGION_ID=demo-a'
        "OPERATOR_WEB_ORIGIN=$baseURL"
        'BROADCAST_MOCK_OUTCOME=success'
    ) | Set-Content -LiteralPath $envFile -Encoding utf8
    foreach ($key in $isolatedEnv.Keys) {
        $priorEnv[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $isolatedEnv[$key])
    }

    $applied = $true
    $null = Invoke-Compose up --build -d
    $null = Invoke-Compose stop app worker
    $null = Invoke-Compose run --rm --no-deps migrate /app/migrate down-one
    $null = Invoke-Compose run --rm --no-deps migrate /app/migrate up
    $null = Invoke-Compose run --rm --no-deps seed
    $null = Invoke-Compose run --rm --no-deps seed
    $null = Invoke-Compose run --rm --no-deps migrate /app/migrate provision-operator
    $null = Invoke-Compose start app worker
    Write-Host 'PASS migration up/down/up and idempotent seed'

    $readyTimer = [Diagnostics.Stopwatch]::StartNew()
    while ($true) {
        try {
            $ready = Invoke-API -Route '/readyz'
            if ($ready.status -eq 'ready') { break }
        } catch {
            if ($readyTimer.Elapsed.TotalSeconds -gt 35) { throw }
        }
        if ($readyTimer.Elapsed.TotalSeconds -gt 35) { throw 'API did not become ready.' }
        Start-Sleep -Milliseconds 500
    }
    $null = Invoke-API -Route '/healthz'
    $mobile = Invoke-API -Route '/api/v1/auth/login' -Method POST -Body @{ demo_token = $demoToken }
    $mobileHeaders = @{ Authorization = "Bearer $($mobile.access_token)" }
    $null = Invoke-API -Route '/api/v1/operator/auth/login' -Method POST -StartOperatorSession -Body @{
        username = 'operator-rehearsal'; password = $operatorPassword
    }
    $null = Invoke-API -Route '/api/v1/operator/dashboard' -Headers $mobileHeaders -Expected 401
    $null = Invoke-API -Route '/api/v1/operator/dashboard?district_id=demo-b' -Operator -Expected 403
    $null = Invoke-API -Route '/api/v1/families' -Operator -Expected 401
    $baseline = Invoke-API -Route '/api/v1/operator/dashboard?district_id=demo-a' -Operator
    Assert-Result ($baseline.kpi.users -eq 3 -and $baseline.kpi.safe -eq 0 -and $baseline.kpi.sos -eq 1) 'Unexpected dashboard baseline.'
    $source = @($baseline.hazard_sources | Where-Object { $_.feed -eq 'volcanoes' })[0]
    Assert-Result ($source.data_mode -eq 'simulation') 'Expected fixture mode before any upstream snapshot.'

    $eventID = [Guid]::NewGuid().ToString()
    $point = @{ client_event_id = $eventID; lat = -8.11; lng = 112.90; accuracy_m = 15; recorded_at = [DateTime]::UtcNow.ToString('o') }
    $location = Invoke-API -Route '/api/v1/locations' -Method POST -Headers $mobileHeaders -Body $point
    Assert-Result ($location.results[0].status -eq 'accepted' -and $location.latest.client_event_id -eq $eventID) 'New location was not accepted.'
    $point.client_event_id = [Guid]::NewGuid().ToString()
    $point.recorded_at = [DateTime]::UtcNow.AddMinutes(-15).ToString('o')
    $older = Invoke-API -Route '/api/v1/locations' -Method POST -Headers $mobileHeaders -Body $point
    Assert-Result ($older.latest.client_event_id -eq $eventID) 'Older GPS replaced the latest point.'

    $mobileHeaders['Idempotency-Key'] = [Guid]::NewGuid().ToString()
    $refreshTimer = [Diagnostics.Stopwatch]::StartNew()
    $null = Invoke-API -Route "/api/v1/families/$familyID/checkins" -Method POST -Headers $mobileHeaders -Expected 201 -Body @{ message = 'Saya aman' }
    $dashboard = Invoke-API -Route '/api/v1/operator/dashboard?district_id=demo-a' -Operator
    $refreshTimer.Stop()
    Assert-Result ($dashboard.kpi.users -eq 3 -and $dashboard.kpi.families -eq 2 -and $dashboard.kpi.safe -eq 1 -and
        $dashboard.kpi.sos -eq 1 -and $dashboard.kpi.unconfirmed -eq 1 -and $dashboard.kpi.gps_stale -eq 1) 'Unexpected KPI after mobile check-in.'
    $family = Invoke-API -Route "/api/v1/operator/families/$familyID" -Operator
    Assert-Result (@($family.members).Count -eq 2 -and 'B1' -notin @($family.members.display_name)) 'Operator detail leaked an out-of-scope member.'
    $map = Invoke-API -Route '/api/v1/operator/map?district_id=demo-a&center_lat=-8.11&center_lng=112.90&radius_m=300&zoom=12' -Operator
    Assert-Result ($map.kpi.users -eq 1 -and @($map.members.features).Count -eq 1 -and
        $map.members.features[0].properties.user_id -eq $mobileID) 'Map radius and KPI selected different members.'
    Write-Host "PASS scope, GPS ordering and mobile-to-dashboard API ($($refreshTimer.ElapsedMilliseconds) ms)"

    $preview = New-Preview
    Assert-Result ($preview.mode -eq 'simulation' -and $preview.fresh_users -eq 2 -and $preview.unique_numbers -eq 1 -and
        $preview.exclusions.duplicate_phone -eq 1 -and $preview.exclusions.stale_gps -eq 1 -and
        $preview.message.StartsWith('[SIMULASI CUAK]') -and $preview.masked_numbers[0] -match '[*]') 'Unexpected broadcast preview.'
    $null = Invoke-FixtureSQL "UPDATE user_consents SET allow_sms = false WHERE user_id = '00000000-0000-4000-8000-000000000002';"
    $conflict = Send-Confirmation $preview.preview_id ([Guid]::NewGuid().ToString()) 409
    Assert-Result ($conflict.error.message -match 'expired or recipients changed') 'Preview conflicts must tell the operator to review again.'
    $null = Invoke-FixtureSQL "UPDATE user_consents SET allow_sms = true WHERE user_id = '00000000-0000-4000-8000-000000000002';"
    Write-Host 'PASS recipient deduplication and consent change conflict'

    $null = Invoke-FixtureSQL @"
INSERT INTO hazard_snapshots (feed, data_mode, items, raw, fetched_at)
SELECT feed, 'live', items, raw, now() - interval '1 hour' FROM hazard_snapshots
WHERE feed = 'volcanoes' AND data_mode = 'simulation';
"@
    $dashboard = Invoke-API -Route '/api/v1/operator/dashboard?district_id=demo-a' -Operator
    $magma = @($dashboard.hazard_sources | Where-Object { $_.feed -eq 'volcanoes' })[0]
    Assert-Result ($magma.status -eq 'stale' -and $magma.stale -and $magma.data_mode -eq 'live' -and $dashboard.kpi.safe -eq 1) 'Dashboard failed to keep the old MAGMA snapshot.'
    $staleMap = Invoke-API -Route '/api/v1/operator/map?district_id=demo-a&zoom=12' -Operator
    Assert-Result ((@($staleMap.hazard_feeds | Where-Object { $_.feed -eq 'volcanoes' })[0]).items[0].id -eq 'demo-volcano') 'Stale MAGMA overlay lost its last marker.'

    $preview = New-Preview
    $null = Invoke-Compose stop worker redis
    $key = [Guid]::NewGuid().ToString()
    $concurrent = @(Send-ConcurrentConfirmations $preview.preview_id $key)
    Assert-Result ($concurrent.Count -eq 2) 'Expected both concurrent confirmations to complete.'
    $batch = $concurrent[0]
    $repeat = Send-Confirmation $preview.preview_id $key
    Assert-Result ($batch.status -eq 'queued' -and $batch.batch_id -eq $repeat.batch_id -and
        $batch.batch_id -eq $concurrent[1].batch_id) 'Confirmation did not persist a single batch while Redis was down.'
    $otherPreview = New-Preview
    $null = Send-Confirmation $otherPreview.preview_id $key 409
    $null = Invoke-Compose up -d redis
    $null = Invoke-Compose up -d worker
    Get-FinishedBatch $batch.batch_id 'completed' 'simulated'
    $null = Invoke-Compose restart worker
    Get-FinishedBatch $batch.batch_id 'completed' 'simulated'
    Write-Host 'PASS stale MAGMA fallback and broadcast recovery after Redis/worker restart'

    foreach ($scenario in @(
        @{ Outcome = 'failure'; Batch = 'failed'; Recipient = 'failed' },
        @{ Outcome = 'timeout'; Batch = 'unknown'; Recipient = 'unknown' }
    )) {
        Set-MockOutcome $scenario.Outcome
        $preview = New-Preview
        $batch = Send-Confirmation $preview.preview_id ([Guid]::NewGuid().ToString())
        Get-FinishedBatch $batch.batch_id $scenario.Batch $scenario.Recipient
    }
    $observedMetrics = $false
    for ($attempt = 0; $attempt -lt 5; $attempt++) {
        $metrics = Invoke-Compose exec -T worker wget -qO- http://127.0.0.1:9091/metrics | Out-String
        $observedMetrics = $metrics -match 'cuak_worker_queue_stats_up\{queue="default"\} 1' -and
            $metrics -match 'cuak_worker_job_duration_seconds_count\{result="success",task_type="broadcast:send_batch"\} [1-9]'
        if ($observedMetrics) { break }
        Start-Sleep -Seconds 1
    }
    Assert-Result $observedMetrics 'Worker metrics did not show the broadcast attempt and queue status.'
    if ($KeepStack) { Set-MockOutcome 'success' }
    Write-Host 'PASS Sprint 5 Compose rehearsal'
} finally {
    try {
        if ($applied -and -not $KeepStack) {
            $null = Invoke-Compose down --volumes --rmi local
        }
    } finally {
        foreach ($key in $priorEnv.Keys) { [Environment]::SetEnvironmentVariable($key, $priorEnv[$key]) }
        if (-not $KeepStack -and (Test-Path -LiteralPath $envFile)) { Remove-Item -LiteralPath $envFile }
        if ($KeepStack) { Write-Host "Rehearsal project: $project. Env file: $envFile. URL: $baseURL." }
    }
}
