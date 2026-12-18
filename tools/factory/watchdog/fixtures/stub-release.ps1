# TEST STAND-IN for tools/release/Release.ps1 (used only by test-release-resume.mjs; never installed, never run by the watchdog
# unless WATCHDOG_TEST_MODE=1 and WATCHDOG_TEST_RELEASE_SCRIPT name it). It copies the parts of the real script the resume
# depends on: the same parameters, run.lock and release.lock held with FileShare.None for the life of the process (the OS drops them
# on a kill), lock-info.json, state.json written after each finished stage, a run log, and "continue after the last finished stage".
# It records every start in <data>\stub-args.log. It does nothing else: no git, no gh, no keys, no network.
param(
    [string]$Channel,
    [string]$Version,
    [switch]$Yes
)
$ErrorActionPreference = 'Stop'
$data = $env:UNRAVIS_RELEASE_DATA
if (-not $data) { throw 'UNRAVIS_RELEASE_DATA is not set' }
New-Item -ItemType Directory -Force -Path $data, (Join-Path $data 'logs') | Out-Null
$order = 'Preflight', 'Tag', 'Wait', 'Sign', 'Publish', 'Feed', 'Verify'
$stateFile = Join-Path $data 'state.json'
$state = $null
if (Test-Path -LiteralPath $stateFile) { try { $state = Get-Content -Raw -LiteralPath $stateFile | ConvertFrom-Json } catch { $state = $null } }
$from = 'Preflight'
if ($state -and $state.version -eq $Version -and $state.status -eq 'running' -and $order.IndexOf([string]$state.stage) -ge 0) {
    $i = $order.IndexOf([string]$state.stage)
    $from = if ($i + 1 -lt $order.Count) { $order[$i + 1] } else { '' }
}
$requester = if ($env:UNRAVIS_RELEASE_REQUESTER) { $env:UNRAVIS_RELEASE_REQUESTER } else { 'unnamed' }
Add-Content -LiteralPath (Join-Path $data 'stub-args.log') -Value ("args: -Channel $Channel -Version $Version -Yes:$([bool]$Yes) from=$from requester=$requester pid=$PID")
$open = [System.IO.FileMode]::OpenOrCreate; $rw = [System.IO.FileAccess]::ReadWrite; $none = [System.IO.FileShare]::None
$run = [System.IO.File]::Open((Join-Path $data 'run.lock'), $open, $rw, $none)
$release = [System.IO.File]::Open((Join-Path $data 'release.lock'), $open, $rw, $none)
[System.IO.File]::WriteAllText((Join-Path $data 'lock-info.json'), (@{ pid = $PID; requester = $requester; version = $Version; stage = $from; started = [DateTime]::UtcNow.ToString('o') } | ConvertTo-Json))
$log = Join-Path $data 'logs\run-stub.log'
function Save-State([string]$stage, [string]$status) {
    $s = [ordered]@{ version = $Version; stage = $stage; status = $status; reason = ''; updated = [DateTime]::UtcNow.ToString('o'); passref = 'pass://Vault/Item/password' }
    $tmp = Join-Path $data 'state.json.tmp'
    [System.IO.File]::WriteAllText($tmp, ($s | ConvertTo-Json), [System.Text.UTF8Encoding]::new($false))
    Move-Item -LiteralPath $tmp -Destination $stateFile -Force
}
$seconds = if ($env:STUB_STAGE_SECONDS) { [double]$env:STUB_STAGE_SECONDS } else { 1 }
try {
    if ($env:STUB_FAIL_BEFORE_ANY_STAGE) { throw 'stub: failing before the first stage (like gh not signed in)' }
    if ($from) {
        for ($i = $order.IndexOf($from); $i -lt $order.Count; $i++) {
            Add-Content -LiteralPath $log -Value "$([DateTime]::UtcNow.ToString('o')) stage $($order[$i]) started"
            Start-Sleep -Milliseconds ([int]($seconds * 1000))
            if ($i -lt $order.Count - 1) { Save-State $order[$i] 'running' }
            Add-Content -LiteralPath $log -Value "$([DateTime]::UtcNow.ToString('o')) stage $($order[$i]) finished"
        }
    }
    Save-State 'Verify' 'done'
} finally {
    Remove-Item -LiteralPath (Join-Path $data 'lock-info.json') -Force -ErrorAction SilentlyContinue
    $release.Dispose(); $run.Dispose()
}
