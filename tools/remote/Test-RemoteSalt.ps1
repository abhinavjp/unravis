<#
.SYNOPSIS
  Offline tests for tools/remote (the read-only gate, quoting, redaction, permissions, dry runs). No server needed.
  Windows PowerShell 5.1 or PowerShell 7:  powershell -NoProfile -File tools\remote\Test-RemoteSalt.ps1
  Every secret below is an obvious fake.
#>
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'RemoteSalt.Lib.ps1')
$script:pass = 0; $script:fail = 0
function Check([string]$Name, [bool]$Cond) { if ($Cond) { $script:pass++ } else { $script:fail++; Write-Host "FAIL: $Name" } }
function Throws([scriptblock]$B) { try { & $B | Out-Null; return $false } catch { return $true } }
function Get-EmbeddedScript([string]$Command) {
    $b64 = [regex]::Match($Command, '^\$t=\[Text\.Encoding\]::UTF8\.GetString\(\[Convert\]::FromBase64String\(''([A-Za-z0-9+/]+={0,2})''\)\);& \(\[scriptblock\]::Create\(\$t\)\)\z').Groups[1].Value
    return [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($b64))
}
# What Windows sees after Salt re-wraps a shell=powershell command as UTF-16 base64 -EncodedCommand.
function Get-SaltWrappedLength([string]$Command) { return [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($Command)).Length + 80 }

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("remote-salt-test-" + [guid]::NewGuid().ToString('N'))
$originalRemoteHome = $env:UNRAVIS_REMOTE_HOME
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    $fakeKey = Join-Path $tmp 'id_fake'; Set-Content -LiteralPath $fakeKey -Value 'not a real key'
    $logs = 'C:\ProgramData\Unravis', '/var/log/unravis'
    $cfg = [pscustomobject]@{ Host = '192.0.2.10'; Port = 22; User = 'ops'; Password = ''; KeyPath = $fakeKey; Fingerprint = ''; Targets = @('web01', 'web02'); LogPaths = $logs; UseSudo = $true; Mode = 'readonly' }
    $wcfg = $cfg.PSObject.Copy(); $wcfg.Mode = 'write'

    # ---- .env parsing
    $envf = Join-Path $tmp 'a.env'
    Set-Content -LiteralPath $envf -Value @('# comment', '', 'SALT_MASTER_HOST = 192.0.2.10', 'ssh_user="ops"', "SSH_PASSWORD='fake pass#1&2'", 'SSH_PORT=2222')
    $m = Read-EnvFile $envf
    Check 'env host' ($m['SALT_MASTER_HOST'] -eq '192.0.2.10')
    Check 'env key upper-cased, quotes stripped' ($m['SSH_USER'] -eq 'ops')
    Check 'env keeps # and & inside value' ($m['SSH_PASSWORD'] -eq 'fake pass#1&2')
    Set-Content -LiteralPath $envf -Value 'no equals here'
    Check 'env bad line throws' (Throws { Read-EnvFile $envf })

    # ---- config validation
    $base = @{ SALT_MASTER_HOST = '192.0.2.10'; SSH_USER = 'ops'; SSH_PASSWORD = 'fake-pass'; SSH_PORT = '22' }
    function Cfg([hashtable]$over) { $x = $base.Clone(); foreach ($k in $over.Keys) { $x[$k] = $over[$k] }; return $x }
    Check 'config ok' ((Get-RemoteConfig (Cfg @{})).Host -eq '192.0.2.10')
    Check 'config default readonly + sudo' ((Get-RemoteConfig (Cfg @{})).Mode -eq 'readonly' -and (Get-RemoteConfig (Cfg @{})).UseSudo)
    Check 'config empty host' (Throws { Get-RemoteConfig (Cfg @{ SALT_MASTER_HOST = '' }) })
    Check 'config host option injection' (Throws { Get-RemoteConfig (Cfg @{ SALT_MASTER_HOST = '-oProxyCommand=calc' }) })
    Check 'config host with space' (Throws { Get-RemoteConfig (Cfg @{ SALT_MASTER_HOST = 'a b' }) })
    Check 'config user option injection' (Throws { Get-RemoteConfig (Cfg @{ SSH_USER = '-oProxyCommand=x' }) })
    Check 'config bad port' (Throws { Get-RemoteConfig (Cfg @{ SSH_PORT = '99999' }) })
    Check 'config both auth' (Throws { Get-RemoteConfig (Cfg @{ SSH_KEY_PATH = $fakeKey }) })
    Check 'config no auth' (Throws { Get-RemoteConfig (Cfg @{ SSH_PASSWORD = '' }) })
    Check 'config key missing' (Throws { Get-RemoteConfig (Cfg @{ SSH_PASSWORD = ''; SSH_KEY_PATH = (Join-Path $tmp 'nope') }) })
    $ppk = Join-Path $tmp 'k.ppk'; Set-Content -LiteralPath $ppk -Value 'x'
    Check 'config ppk refused' (Throws { Get-RemoteConfig (Cfg @{ SSH_PASSWORD = ''; SSH_KEY_PATH = $ppk }) })
    Check 'config bad fingerprint' (Throws { Get-RemoteConfig (Cfg @{ SSH_HOST_KEY_FINGERPRINT = 'SHA256:short' }) })
    Check 'config wildcard target' (Throws { Get-RemoteConfig (Cfg @{ SALT_MINION_TARGETS = 'web*' }) })
    Check 'config compound target' (Throws { Get-RemoteConfig (Cfg @{ SALT_MINION_TARGETS = 'G@os:Windows' }) })
    Check 'config log path dotdot' (Throws { Get-RemoteConfig (Cfg @{ REMOTE_LOG_PATHS = 'C:\logs\..\x' }) })
    Check 'config bad mode' (Throws { Get-RemoteConfig (Cfg @{ REMOTE_MODE = 'yolo' }) })

    # ---- targets
    Check 'target ok' ($null -eq (Test-SaltTarget 'web01' $cfg))
    Check 'target not listed' ($null -ne (Test-SaltTarget 'db01' $cfg))
    Check 'target glob' ($null -ne (Test-SaltTarget '*' $cfg))
    Check 'target list' ($null -ne (Test-SaltTarget 'web01,web02' $cfg))
    $empty = $cfg.PSObject.Copy(); $empty.Targets = @()
    Check 'target none configured' ($null -ne (Test-SaltTarget 'web01' $empty))

    # ---- salt function gate
    Check 'ping allowed' ($null -eq (Test-SaltReadCall 'test.ping' @() $cfg))
    Check 'grains.item allowed' ($null -eq (Test-SaltReadCall 'grains.item' @('os', 'kernel') $cfg))
    Check 'service.status allowed' ($null -eq (Test-SaltReadCall 'service.status' @('Unravis') $cfg))
    Check 'file.read inside logs' ($null -eq (Test-SaltReadCall 'file.read' @('C:\ProgramData\Unravis\x.log') $cfg))
    Check 'file.read outside logs' ($null -ne (Test-SaltReadCall 'file.read' @('C:\Windows\System32\config\SAM') $cfg))
    Check 'file.read prefix trap' ($null -ne (Test-SaltReadCall 'file.read' @('C:\ProgramData\UnravisEvil\x.log') $cfg))
    Check 'file.read dotdot' ($null -ne (Test-SaltReadCall 'file.read' @('C:\ProgramData\Unravis\..\x') $cfg))
    foreach ($bad in 'state.apply', 'state.highstate', 'cmd.run', 'cmd.script', 'pkg.install', 'file.remove', 'file.write', 'service.restart', 'system.reboot', 'cp.push', 'saltutil.refresh_pillar', 'pillar.items', 'sys.doc', 'test.arg', 'grains.setval') {
        Check "salt fn refused: $bad" ($null -ne (Test-SaltReadCall $bad @('x') $cfg))
    }
    Check 'service name with semicolon' ($null -ne (Test-SaltReadCall 'service.status' @('x;reboot') $cfg))
    Check 'yaml dict arg refused' ($null -ne (Test-SaltReadCall 'grains.item' @('a: b') $cfg))
    Check 'yaml comment arg refused' ($null -ne (Test-SaltReadCall 'grains.item' @('os #x') $cfg))
    Check 'too many args' ($null -ne (Test-SaltReadCall 'test.ping' @('x') $cfg))
    Check 'salt-run allowed' ($null -eq (Test-SaltRunCall 'manage.up'))
    Check 'salt-run refused' ($null -ne (Test-SaltRunCall 'state.orchestrate'))

    # ---- SWP-1126-5: a colon is only the initial Windows drive separator, never a file stream
    $streamPaths = @('C:\ProgramData\Unravis\a.log:metadata', 'C:/ProgramData/Unravis/a.log:metadata',
        'C:\ProgramData\Unravis\folder:metadata\a.log', 'C:\ProgramData\Unravis\a.log::metadata',
        '/var/log/unravis/a.log:metadata', 'relative.log:metadata', ':metadata', '1:\logs\a.log')
    foreach ($streamPath in $streamPaths) {
        Check "strict charset rejects stream $streamPath" (-not (Test-PathCharset $streamPath))
        Check "wild charset rejects stream $streamPath" (-not (Test-PathCharsetWild $streamPath))
        Check "allowed path rejects stream $streamPath" (-not (Test-PathAllowed $streamPath $logs))
    }
    foreach ($wildStream in @('C:\ProgramData\Unravis\*.log:metadata', '/var/log/unravis/*.log:metadata')) {
        Check "wildcard stream rejected $wildStream" (-not (Test-PathCharsetWild $wildStream))
        Check "allowed wildcard stream rejected $wildStream" (-not (Test-PathAllowed $wildStream $logs))
    }
    Check 'configured root with stream rejected' (Throws { Get-RemoteConfig (Cfg @{ REMOTE_LOG_PATHS = 'C:\logs:metadata' }) })
    Check 'Salt file.read stream rejected' ($null -ne (Test-SaltReadCall 'file.read' @('C:\ProgramData\Unravis\a.log:metadata') $cfg))
    Check 'Windows content command stream rejected' ($null -ne (Test-ReadOnlyCommand 'Get-Content C:\ProgramData\Unravis\a.log:metadata' $cfg))
    Check 'Linux content command colon rejected' ($null -ne (Test-ReadOnlyCommand 'cat /var/log/unravis/a.log:metadata' $cfg))
    Check 'normal drive path charset unchanged' (Test-PathCharset 'C:\ProgramData\Unravis\a.log')
    Check 'normal Linux path charset unchanged' (Test-PathCharset '/var/log/unravis/a.log')
    Check 'normal wildcard charset unchanged' (Test-PathCharsetWild 'C:\ProgramData\Unravis\*.log')
    Check 'path charset permits 260 characters' (Test-PathCharset ('C:\' + ('a' * 257)))
    Check 'path charset refuses 261 characters' (-not (Test-PathCharset ('C:\' + ('a' * 258))))
    Check 'wild charset refuses 261 characters' (-not (Test-PathCharsetWild ('C:\' + ('a' * 258))))
    # A drive letter without a separator is not a folder: C:logs is resolved against whatever directory the minion happens to be in.
    foreach ($driveRelative in @('C:logs', 'C:', 'C:a.log', 'a:metadata', 'C:ProgramData\Unravis\a.log', 'c:logs/x.log')) {
        Check "strict charset rejects drive-relative $driveRelative" (-not (Test-PathCharset $driveRelative))
        Check "wild charset rejects drive-relative $driveRelative" (-not (Test-PathCharsetWild $driveRelative))
        Check "allowed path rejects drive-relative $driveRelative" (-not (Test-PathAllowed $driveRelative $logs))
    }
    Check 'configured drive-relative root rejected' (Throws { Get-RemoteConfig (Cfg @{ REMOTE_LOG_PATHS = 'C:logs' }) })
    Check 'normal drive path with forward slashes unchanged' (Test-PathCharset 'C:/ProgramData/Unravis/a.log')
    Check 'normal lowercase drive path unchanged' (Test-PathCharset 'c:\programdata\unravis\a.log')

    # ---- free-form cmd.run gate
    $ok = @('tail -n 200 C:\ProgramData\Unravis\a.log', 'Get-Content C:\ProgramData\Unravis\a.log -Tail 50', 'cat /var/log/unravis/a.log', 'ls -la /var/log/unravis', 'Get-ChildItem C:\ProgramData\Unravis\*.log', 'tail -n 20 c:\programdata\unravis\a.log')
    foreach ($c in $ok) { Check "cmd allowed: $c" ($null -eq (Test-ReadOnlyCommand $c $cfg)) }
    $bad = @('rm -rf /var/log/unravis', 'tail -f /var/log/unravis/a.log', 'tail -F /var/log/unravis/a.log', 'cat /etc/shadow', 'cat /var/log/unravis/a.log; whoami', 'cat /var/log/unravis/a.log | sh',
        'cat /var/log/unravis/a.log && reboot', 'cat /var/log/unravis/a.log > /etc/x', 'cat $(whoami)', 'cat `id`', 'cat %COMSPEC%', 'cat /var/log/unravis/../../shadow', 'Get-Content -Path:C:\Windows\x', 'tail -fn 5 /var/log/unravis/a.log', 'tail --follow /var/log/unravis/a.log', 'Get-Content -Wai C:\ProgramData\Unravis\a.log', 'tail -n x /var/log/unravis/a.log', "cat \'/var/log/unravis/a.log", 'cat /var/log/unravis/a\x.log',
        'Get-Content -Wait C:\ProgramData\Unravis\a.log', 'cat secrets.txt', 'type id_rsa', 'cat', 'echo hi', 'Remove-Item C:\ProgramData\Unravis\a.log', 'Set-Content C:\ProgramData\Unravis\a.log x',
        "cat '/var/log/unravis/a.log", 'cat "/var/log/unravis/a.log"', 'cat /var/log/unravis/a.log: x', 'cat /var/log/unravis/a.log #x', "cat /var/log/unravis/a`nwhoami", 'grep -r pw /var/log/unravis',
        'cat --file=/etc/shadow', 'cat /var/log/unravisx/a.log', 'powershell -c whoami', 'curl http://x', 'Get-Content C:\ProgramData\Unravis\a.log -Encoding utf8 -Delete')
    foreach ($c in $bad) { Check "cmd refused: $c" ($null -ne (Test-ReadOnlyCommand $c $cfg)) }
    $nopath = $cfg.PSObject.Copy(); $nopath.LogPaths = @()
    Check 'cmd refused when REMOTE_LOG_PATHS empty' ($null -ne (Test-ReadOnlyCommand 'cat /var/log/unravis/a.log' $nopath))

    # ---- write gate
    Check 'write refused in readonly' ($null -ne (Test-WriteCall 'service.restart' 'Unravis' $cfg))
    Check 'write restart allowed in write mode' ($null -eq (Test-WriteCall 'service.restart' 'Unravis' $wcfg))
    Check 'write state.apply never' ($null -ne (Test-WriteCall 'state.apply' 'x' $wcfg))
    Check 'write protected sshd' ($null -ne (Test-WriteCall 'service.stop' 'sshd' $wcfg))
    Check 'write protected salt-minion' ($null -ne (Test-WriteCall 'service.restart' 'salt-minion' $wcfg))
    Check 'write bad service name' ($null -ne (Test-WriteCall 'service.restart' 'a;b' $wcfg))

    # ---- fixed Windows updates
    $tag = 'v0.1.0-rc.68'
    $updateTarget = 'BG-SRV-UK-01'
    $updateRoot = 'D:\UnravisUpdate'
    $appInstall = 'C:\Users\btlsupport1\AppData\Local\Programs\Unravis'
    $updatePaths = @('D:\UnravisBlackbox', $updateRoot, $appInstall)
    foreach ($valid in @($tag, 'v0.1.0', 'v12.34.56-rc.789')) {
        Check "valid release tag $valid" (Test-UpdateTag $valid)
    }
    foreach ($invalid in @('v0.1.0-rc.1;calc', '..\', '', ' ', " $tag", "$tag ", "$tag`n", 'v0.1.0-rc.1000', 'v123.1.0', 'V0.1.0-rc.1', 'v0.1.0-RC.1')) {
        Check "invalid release tag '$invalid'" ($null -ne (Test-WriteCall 'update.fetch' $invalid $wcfg))
        Check "no script for invalid tag '$invalid'" (Throws { New-UpdateCommand 'update.fetch' $invalid })
    }
    Check 'unknown update verb refused' ($null -ne (Test-WriteCall 'update.unknown' $tag $wcfg))
    $deletions = @{
        'update.fetch' = @('$marker', '$stage'); 'update.app' = @('$work'); 'update.blackbox' = @('$runCopy', '$runCopy', '$newCopy', '$newCopy', '$old', '$installedItem.FullName')
        'update.rollback' = @('$work'); 'update.cleanup' = @('$stage')
    }
    foreach ($verb in @('update.fetch', 'update.blackbox', 'update.app', 'update.app-start', 'update.rollback', 'update.cleanup')) {
        Check "$verb requires write mode" ((Test-WriteCall $verb $tag $cfg) -match 'REMOTE_MODE is readonly')
        Check "$verb allowed with tag in write mode" ($null -eq (Test-WriteCall $verb $tag $wcfg))
        Check "$verb refused by Salt read gate" ($null -ne (Test-SaltReadCall $verb @($tag) $wcfg))
        $recipe = New-UpdateCommand $verb $tag
        $remote = New-SaltRemoteCommand 'salt' (@($updateTarget, 'cmd.run', $recipe.Cmd) + $recipe.Kwargs) $wcfg 170
        Check "$verb has one quoted YAML-safe Windows command" (
            $recipe.Cmd -cmatch '^\$t=\[Text\.Encoding\]::UTF8\.GetString\(\[Convert\]::FromBase64String\(''[A-Za-z0-9+/]+={0,2}''\)\);& \(\[scriptblock\]::Create\(\$t\)\)\z' -and
            $recipe.Cmd -notmatch "`n" -and
            (Test-YamlSafe $recipe.Cmd) -and
            $remote -ceq "sudo -n salt --out=json --no-color --static -t 170 '$updateTarget' 'cmd.run' '$($recipe.Cmd.Replace("'", "'\''"))' 'shell=powershell'"
        )
        $sent = if ($recipe.Chunks.Count) { @($recipe.Chunks) + $recipe.Run } else { @($recipe.Cmd) }
        Check "$verb every sent command fits the length that is known to work after Salt re-encodes it" (@($sent | Where-Object { (Get-SaltWrappedLength $_) -gt 17600 }).Count -eq 0)
        Check "$verb every sent command is one YAML-safe line" (@($sent | Where-Object { $_ -match "`n" -or -not (Test-YamlSafe $_) }).Count -eq 0)
        if ($recipe.Chunks.Count) {
            $joined = -join ($recipe.Chunks | ForEach-Object { [regex]::Match($_, "-Value '([A-Za-z0-9+/=]*)' -NoNewline").Groups[1].Value })
            $fromChunks = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($joined))
            Check "$verb pieces rebuild the full script" ($fromChunks -ceq (Get-EmbeddedScript $recipe.Cmd))
            $hex = ([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::ASCII.GetBytes($joined)) | ForEach-Object { $_.ToString('x2') }) -join ''
            Check "$verb final line checks the SHA-256 of the pieces" ($recipe.Run.Contains("'$hex'") -and $recipe.Chunks[0].Contains('Set-Content') -and ($recipe.Chunks.Count -lt 2 -or $recipe.Chunks[1].Contains('Add-Content')))
            Check "$verb pieces stay inside the private tag staging folder" (@($recipe.Chunks + $recipe.Run | Where-Object { -not $_.Contains("'$updateRoot\$tag\.run-") }).Count -eq 0)
        }
        $source = Get-EmbeddedScript $recipe.Cmd
        $tokens = $null; $errors = $null
        $ast = [System.Management.Automation.Language.Parser]::ParseInput($source, [ref]$tokens, [ref]$errors)
        Check "$verb embedded Windows PowerShell parses" ($errors.Count -eq 0)
        Check "$verb tag is a single-quoted literal" ($tokens[2].Text -ceq "'$tag'" -and [regex]::Matches($source, [regex]::Escape($tag)).Count -eq 1)
        Check "$verb has no expression evaluator" ($source -notmatch '\b(?:Invoke-Expression|iex)\b')
        $actualDeletes = @($ast.FindAll({
            param($node)
            $node -is [System.Management.Automation.Language.CommandAst] -and $node.GetCommandName() -eq 'Remove-Item'
        }, $true) | ForEach-Object {
            if ($_.CommandElements[1].Extent.Text -ne '-LiteralPath') { 'nonliteral path' }
            $_.CommandElements[2].Extent.Text
        })
        Check "$verb removes only tag staging or its own .old transaction directory" (($actualDeletes -join ',') -ceq ($deletions[$verb] -join ','))
        if ($actualDeletes -contains '$stage') {
            Check "$verb stages only under the tagged update directory" (
                $source.Contains('$stage = Join-Path $updateRoot $tag') -and $source.Contains("'$updateRoot'") -and
                $source.Contains('$marker = Join-Path $stage ''.verified''')
            )
        }
        if ($actualDeletes -contains '$work') {
            Check "$verb scratch removal is scoped to one .old in the app install" (
                $source.Contains("'$appInstall'") -and
                $source.Contains('$work = Join-Path $install (''.update-'' + [guid]::NewGuid().ToString(''N'') + ''.old'')')
            )
        }
    }
    $statusConfig = $cfg.PSObject.Copy()
    foreach ($missing in $updatePaths) {
        $statusConfig.LogPaths = @($updatePaths | Where-Object { $_ -ne $missing })
        Check "status requires an allowlist for $missing" (Throws { New-UpdateStatusCommand $statusConfig })
    }
    $statusConfig.LogPaths = $updatePaths
    $statusScript = Get-EmbeddedScript (New-UpdateStatusCommand $statusConfig).Cmd
    $tokens = $null; $errors = $null
    $null = [System.Management.Automation.Language.Parser]::ParseInput($statusScript, [ref]$tokens, [ref]$errors)
    Check 'status embedded script parses and filters versions and backups' (
        $errors.Count -eq 0 -and $statusScript -match 'blackboxManifestVersion' -and
        $statusScript -match 'appSetupStateVersion' -and $statusScript -match "Filter '\*\.old'" -and
        $statusScript -notmatch 'Remove-Item|Set-Content|Invoke-Expression|\biex\b'
    )

    # Exercise the embedded scripts with local ZIPs, a fake downloader, and a disposable install.
    $assetDirectory = Join-Path $tmp 'assets'
    $fakeStage = Join-Path $tmp 'staging'
    $fakeInstall = Join-Path $tmp 'installed'
    $fakeManifest = Join-Path $tmp 'manifest.json'
    $appInput = Join-Path $tmp 'app-input'
    $recorderInput = Join-Path $tmp 'recorder-input'
    $null = New-Item -ItemType Directory -Path @($assetDirectory, $fakeInstall, $appInput, $recorderInput)
    Set-Content -LiteralPath (Join-Path $appInput 'unravis.exe') -Value 'new app'
    Set-Content -LiteralPath (Join-Path $appInput 'unravis-setup.exe') -Value 'new setup'
    Set-Content -LiteralPath (Join-Path $recorderInput 'unravis-blackbox.exe') -Value 'new recorder'
    $appAsset = "unravis-$tag-windows-x64.zip"
    $recorderAsset = "unravis-blackbox-$tag-windows-x64.zip"
    Compress-Archive -Path (Join-Path $appInput '*') -DestinationPath (Join-Path $assetDirectory $appAsset)
    Compress-Archive -Path (Join-Path $recorderInput '*') -DestinationPath (Join-Path $assetDirectory $recorderAsset)
    $checksums = foreach ($asset in @($appAsset, $recorderAsset)) {
        '{0}  {1}' -f (Get-FileHash -LiteralPath (Join-Path $assetDirectory $asset)).Hash.ToLowerInvariant(), $asset
    }
    Set-Content -LiteralPath (Join-Path $assetDirectory 'SHA256SUMS.txt') -Value $checksums
    Set-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe') -Value 'old app'
    Set-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe.old') -Value 'earlier app'
    Set-Content -LiteralPath (Join-Path $fakeInstall 'unravis-setup.exe') -Value 'old setup'
    Set-Content -LiteralPath (Join-Path $fakeInstall 'unravis-blackbox.exe') -Value 'installed recorder'
    Set-Content -LiteralPath (Join-Path $fakeInstall 'setup-state.json') -Value '{"version":"0.1.0-rc.67"}'
    Set-Content -LiteralPath $fakeManifest -Value '{"version":"0.1.0-rc.66"}'
    $bin = New-Item -ItemType Directory -Path (Join-Path $fakeInstall 'bin')
    Set-Content -LiteralPath (Join-Path $bin.FullName 'keep.exe') -Value 'keep bin'

    function Run-EmbeddedFixture([string]$Source, [switch]$FailInstall, [switch]$ActiveSession) {
        $Source = $Source.Replace($updateRoot, $fakeStage.Replace("'", "''"))
        $Source = $Source.Replace($appInstall, $fakeInstall.Replace("'", "''"))
        $Source = $Source.Replace('D:\UnravisBlackbox\manifest.json', $fakeManifest.Replace("'", "''"))
        $Source = $Source.Replace("'Global\UnravisRemoteUpdate'", "'Local\UnravisUpdateFixture-$PID'")
        $fixture = Join-Path $tmp 'UpdateFixture.ps1'
        $setup = @'
param([string]$Assets, [switch]$FailInstall, [switch]$ActiveSession)
function Invoke-WebRequest([switch]$UseBasicParsing, [string]$Uri, [string]$OutFile) {
    if ($Uri -notmatch '^https://github\.com/abhinavjp/unravis/releases/download/v0\.1\.0-rc\.68/([^/]+)\z') {
        throw "Unexpected URL: $Uri"
    }
    Copy-Item -LiteralPath (Join-Path $Assets $Matches[1]) -Destination $OutFile
}
function Get-Process { }
function Get-Service { }
function quser.exe {
    $global:LASTEXITCODE = 0
    ' USERNAME              SESSIONNAME        ID  STATE   IDLE TIME  LOGON TIME'
    if ($ActiveSession) { '>btlsupport1           rdp-tcp#1            2  Active          .  11/27/2026 5:00 PM' }
    else {
        ' btlsupport1                                2  Disc            .  11/27/2026 5:00 PM'
        '>otheruser             console             1  Active          .  11/27/2026 5:00 PM'
    }
}
function New-ScheduledTaskAction([string]$Execute, [string]$WorkingDirectory) {
    if (-not $ActiveSession -or $Execute -ne (Join-Path $WorkingDirectory 'unravis.exe')) { throw 'Unexpected scheduled executable.' }
    return $Execute
}
function New-ScheduledTaskPrincipal([string]$UserId, [string]$LogonType) {
    if ($UserId -ne 'btlsupport1' -or $LogonType -ne 'Interactive') { throw 'Unexpected task principal.' }
    return $UserId
}
function Register-ScheduledTask([string]$TaskName, [string]$Action, [string]$Principal) {
    $script:registeredTask = $TaskName
    $script:taskStartTime = [datetime]::MinValue
}
function Start-ScheduledTask([string]$TaskName) {
    if ($TaskName -ne $script:registeredTask) { throw 'Wrong task started.' }
    $script:taskStartTime = [datetime]::Now
}
function Get-ScheduledTaskInfo([string]$TaskName) {
    if ($TaskName -ne $script:registeredTask) { throw 'Wrong task checked.' }
    return @{ LastRunTime = $script:taskStartTime; LastTaskResult = 267009 }
}
function Unregister-ScheduledTask([string]$TaskName, [switch]$Confirm) {
    if ($TaskName -ne $script:registeredTask -or $Confirm) { throw 'Wrong task deletion.' }
    Write-Output 'Fake task removed.'
}
if ($FailInstall) {
    function Move-Item([string]$LiteralPath, [string]$Destination, [string]$ErrorAction) {
        if ($LiteralPath -match '\.old\\unravis-setup\.exe\z') { throw 'Simulated replacement failure.' }
        Microsoft.PowerShell.Management\Move-Item -LiteralPath $LiteralPath -Destination $Destination -ErrorAction $ErrorAction
    }
}
'@
        Set-Content -LiteralPath $fixture -Value ($setup + "`n" + $Source)
        $params = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $fixture, '-Assets', $assetDirectory)
        if ($FailInstall) { $params += '-FailInstall' }
        if ($ActiveSession) { $params += '-ActiveSession' }
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        try {
            $output = & (Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe') @params 2>&1 |
                ForEach-Object { "$_" } | Out-String
            return @{ Code = $LASTEXITCODE; Out = $output }
        } finally { $ErrorActionPreference = $prev }
    }
    $fetchSource = Get-EmbeddedScript (New-UpdateCommand 'update.fetch' $tag).Cmd
    $appSource = Get-EmbeddedScript (New-UpdateCommand 'update.app' $tag).Cmd
    $rollbackSource = Get-EmbeddedScript (New-UpdateCommand 'update.rollback' $tag).Cmd
    $stageTag = Join-Path $fakeStage $tag
    $verified = Join-Path $stageTag '.verified'
    $r = Run-EmbeddedFixture $appSource
    Check 'app runtime refuses a missing marker' ($r.Code -ne 0 -and $r.Out -match 'Run update.fetch')
    $r = Run-EmbeddedFixture $fetchSource
    Check "staging verifies and extracts two fake release ZIPs ($($r.Out.Trim()))" (
        $r.Code -eq 0 -and (Test-Path -LiteralPath $verified) -and
        (Test-Path -LiteralPath (Join-Path $stageTag 'app\unravis.exe')) -and
        (Test-Path -LiteralPath (Join-Path $stageTag 'blackbox\unravis-blackbox.exe'))
    )
    $r = Run-EmbeddedFixture (Get-EmbeddedScript (New-UpdateCommand 'update.blackbox' $tag).Cmd)
    Check 'recorder update refuses a missing service' ($r.Code -ne 0 -and $r.Out -match 'service is not installed')
    $r = Run-EmbeddedFixture $appSource -FailInstall
    Check "app restores live files and prior backups on failed rename ($($r.Out.Trim()))" (
        $r.Code -ne 0 -and $r.Out -match 'Simulated replacement failure' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe')) -eq 'old app' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe.old')) -eq 'earlier app'
    )
    $r = Run-EmbeddedFixture $appSource
    $receiptPath = Join-Path $fakeInstall "update-$tag.txt"
    Check "app runtime installs releases and preserves local state ($($r.Out.Trim()))" (
        $r.Code -eq 0 -and (Test-Path -LiteralPath $receiptPath) -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe')) -eq 'new app' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe.old')) -eq 'old app' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis-blackbox.exe')) -eq 'installed recorder' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'setup-state.json')) -eq '{"version":"0.1.0-rc.67"}' -and
        (Test-Path -LiteralPath (Join-Path $bin.FullName 'keep.exe'))
    )
    $r = Run-EmbeddedFixture $appSource
    Check 'identical app update keeps the prior backup' ($r.Code -eq 0 -and $r.Out -match 'backups are retained')
    $appStartSource = Get-EmbeddedScript (New-UpdateCommand 'update.app-start' $tag).Cmd
    $r = Run-EmbeddedFixture $appStartSource
    Check 'app start skips a disconnected user even when another user is active' ($r.Code -eq 0 -and $r.Out -match 'No active btlsupport1 session')
    $r = Run-EmbeddedFixture $appStartSource -ActiveSession
    Check 'app start uses an interactive principal and removes its one-shot task' ($r.Code -eq 0 -and $r.Out -match 'Started Unravis' -and $r.Out -match 'Fake task removed')
    $r = Run-EmbeddedFixture $statusScript
    $readStatus = $r.Out | ConvertFrom-Json
    Check 'status reports recorded versions and current backups' (
        $r.Code -eq 0 -and $readStatus.blackboxManifestVersion -eq '0.1.0-rc.66' -and
        $readStatus.appSetupStateVersion -eq '0.1.0-rc.67' -and $readStatus.updateDirectoryExists -and
        $readStatus.appBackups -contains 'unravis.exe.old'
    )
    $r = Run-EmbeddedFixture $rollbackSource
    Check "app restores backups and prints manual recorder step ($($r.Out.Trim()))" (
        $r.Code -eq 0 -and $r.Out -match 'unravis-blackbox.exe.old' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis.exe')) -eq 'old app' -and
        (Get-Content -LiteralPath (Join-Path $fakeInstall 'unravis-setup.exe')) -eq 'old setup' -and
        -not (Test-Path -LiteralPath (Join-Path $fakeInstall 'unravis.exe.old'))
    )
    Add-Content -LiteralPath (Join-Path $assetDirectory $recorderAsset) -Value 'corruption'
    $r = Run-EmbeddedFixture $fetchSource
    Check "checksum mismatch invalidates an earlier fetch ($($r.Out.Trim()))" (
        $r.Code -ne 0 -and $r.Out -match 'mismatched SHA-256' -and -not (Test-Path -LiteralPath $verified)
    )
    $neighbor = New-Item -ItemType Directory -Path (Join-Path $fakeStage 'v0.1.0-rc.69')
    $r = Run-EmbeddedFixture (Get-EmbeddedScript (New-UpdateCommand 'update.cleanup' $tag).Cmd)
    Check 'cleanup deletes exactly the selected tag' ($r.Code -eq 0 -and -not (Test-Path -LiteralPath $stageTag) -and (Test-Path -LiteralPath $neighbor.FullName))

    # ---- Blackbox verbs (B6)
    $bbcfg = $wcfg.PSObject.Copy(); $bbcfg.LogPaths = @('C:\ProgramData\Unravis Blackbox')
    Check 'bb write refused in readonly' ($null -ne (Test-BlackboxWrite 'blackbox.collector' 'redis.info' @('on') $cfg))
    Check 'bb collector on' ($null -eq (Test-BlackboxWrite 'blackbox.collector' 'redis.info' @('on') $wcfg))
    Check 'bb collector off every' ($null -eq (Test-BlackboxWrite 'blackbox.collector' 'host.tcp' @('off', 'every=60') $wcfg))
    foreach ($bad in @(@('redis.info; calc', @('on')), @('Redis', @('on')), @('', @('on')), @('a', @('on')), @('redis.info', @()), @('redis.info', @('maybe')), @('redis.info', @('on', 'every=x')), @('redis.info', @('on', 'every=60', 'extra')), @('redis.info', @('on', 'every=1234567')), @('redis.info', @('on', 'every=99999')), @('Redis.info', @('on')), @('redis.info', @('ON')), @('redis.info', @('on', 'EVERY=60')), @('redis.info', @('on', ('every=' + [string][char]0x0666 + [char]0x0660))))) {
        Check ("bb collector refused: " + ($bad[0]) + ' ' + ($bad[1] -join ' ')) ($null -ne (Test-BlackboxWrite 'blackbox.collector' $bad[0] $bad[1] $wcfg))
    }
    Check 'bb counter add ok' ($null -eq (Test-BlackboxWrite 'blackbox.counter.add' '\Processor(_Total)\% Processor Time' @() $wcfg))
    Check 'bb counter add no instance ok' ($null -eq (Test-BlackboxWrite 'blackbox.counter.add' '\Memory\Available MBytes' @() $wcfg))
    Check 'bb counter remove ok' ($null -eq (Test-BlackboxWrite 'blackbox.counter.remove' '\Memory\Available MBytes' @() $wcfg))
    foreach ($bad in @("\Memory\x'; calc; '", '\Memory\x" & calc', '\Memory\a & b', '\Memory\a^b', '\Memory\$env', 'Memory\x', '\Memory\a`b', '\Memory\%a%b', '\Net(*)\x', '\Memory\a: b', '\Memory\a #b', '')) {
        Check "bb counter refused: $bad" ($null -ne (Test-BlackboxWrite 'blackbox.counter.add' $bad @() $wcfg))
    }
    Check 'bb counter takes no args' ($null -ne (Test-BlackboxWrite 'blackbox.counter.add' '\Memory\Available MBytes' @('x') $wcfg))
    Check 'bb keep days ok' ($null -eq (Test-BlackboxWrite 'blackbox.keep' 'days' @('30') $wcfg))
    Check 'bb keep days bounds ok' (($null -eq (Test-BlackboxWrite 'blackbox.keep' 'days' @('1') $wcfg)) -and ($null -eq (Test-BlackboxWrite 'blackbox.keep' 'days' @('365') $wcfg)))
    Check 'bb keep maxGB ok' (($null -eq (Test-BlackboxWrite 'blackbox.keep' 'maxGB' @('3') $wcfg)) -and ($null -eq (Test-BlackboxWrite 'blackbox.keep' 'maxGB' @('3.5') $wcfg)))
    Check 'bb keep maxGB bounds ok' (($null -eq (Test-BlackboxWrite 'blackbox.keep' 'maxGB' @('0.1') $wcfg)) -and ($null -eq (Test-BlackboxWrite 'blackbox.keep' 'maxGB' @('10000') $wcfg)))
    Check 'bb keep refused in readonly' ($null -ne (Test-BlackboxWrite 'blackbox.keep' 'days' @('30') $cfg))
    foreach ($bad in @(@('days', @('0')), @('days', @('366')), @('days', @('-1')), @('days', @('abc')), @('days', @('3.5')), @('days', @('030')), @('days', @('30; calc')), @('days', @()), @('days', @('30', '31')), @('days', @('')), @('days', @('1e2')),
            @('maxGB', @('0')), @('maxGB', @('0.0')), @('maxGB', @('0.05')), @('maxGB', @('-1')), @('maxGB', @('NaN')), @('maxGB', @('Infinity')), @('maxGB', @('1e9')), @('maxGB', @('10001')), @('maxGB', @('3.')), @('maxGB', @('.5')), @('maxGB', @('1.2.3')), @('maxGB', @('3,5')), @('maxGB', @('3 GB')), @('maxGB', @("3'; calc; '")), @('maxGB', @()), @('maxGB', @('3', '4')),
            @('Days', @('30')), @('MAXGB', @('3')), @('maxgb', @('3')), @('keepDays', @('30')), @('', @('30')), @('days; calc', @('30')), @('collector', @('3')))) {
        Check ('bb keep refused: ' + $bad[0] + ' ' + ($bad[1] -join ' ')) ($null -ne (Test-BlackboxWrite 'blackbox.keep' $bad[0] $bad[1] $wcfg))
    }
    $c = New-BlackboxCommand -Fn 'blackbox.keep' -Name 'days' -WriteArgs @('30')
    Check 'bb keep days command' ($c.Cmd -eq "`$pf=`$env:ProgramW6432;if(!`$pf){`$pf=`$env:ProgramFiles};`$x=Join-Path `$pf 'Unravis Blackbox\unravis-blackbox.exe'; & `$x config set keep.days '30' --json; exit `$LASTEXITCODE" -and $c.Kwargs -contains 'shell=powershell' -and $c.Cmd.StartsWith('$'))
    $c = New-BlackboxCommand -Fn 'blackbox.keep' -Name 'maxGB' -WriteArgs @('3.5')
    Check 'bb keep maxGB command' ($c.Cmd.EndsWith("config set keep.maxGB '3.5' --json; exit `$LASTEXITCODE") -and (Test-YamlSafe $c.Cmd))
    Check 'bb keep unknown name throws' (Throws { New-BlackboxCommand -Fn 'blackbox.keep' -Name 'x' -WriteArgs @('3') })
    Check 'bb keep hash covers the args' ((Get-WriteHash 'web01' 'blackbox.keep' 'days' '30' 'c') -ne (Get-WriteHash 'web01' 'blackbox.keep' 'days' '31' 'c'))
    Check 'bb keep hash covers the name' ((Get-WriteHash 'web01' 'blackbox.keep' 'days' '3' 'c') -ne (Get-WriteHash 'web01' 'blackbox.keep' 'maxGB' '3' 'c'))
    Check 'bb rollback ok' ($null -eq (Test-BlackboxWrite 'blackbox.rollback' 'last' @() $wcfg))
    Check 'bb rollback only lowercase last' ($null -ne (Test-BlackboxWrite 'blackbox.rollback' 'LAST' @() $wcfg))
    Check 'bb null args are no args' ($null -eq (Test-BlackboxWrite 'blackbox.rollback' 'last' $null $wcfg))
    Check 'bb rollback only last' ($null -ne (Test-BlackboxWrite 'blackbox.rollback' 'x' @() $wcfg))
    Check 'bb unknown verb refused' ($null -ne (Test-BlackboxWrite 'blackbox.apply' 'x' @() $wcfg))
    Check 'bb is not a service write' ($null -ne (Test-WriteCall 'blackbox.collector' 'redis.info' $wcfg))
    $c = New-BlackboxCommand -Fn 'blackbox.collector' -Name 'redis.info' -WriteArgs @('on', 'every=60')
    Check 'bb collector command' ($c.Cmd -eq "`$pf=`$env:ProgramW6432;if(!`$pf){`$pf=`$env:ProgramFiles};`$x=Join-Path `$pf 'Unravis Blackbox\unravis-blackbox.exe'; & `$x config set 'redis.info' on --every 60 --json; exit `$LASTEXITCODE" -and $c.Kwargs -contains 'shell=powershell')
    $c = New-BlackboxCommand -Fn 'blackbox.counter.add' -Name '\Memory\Available MBytes'
    Check 'bb counter command' ($c.Cmd.EndsWith("config set counters.extra add '\Memory\Available MBytes' --json; exit `$LASTEXITCODE"))
    Check 'bb commands are YAML safe' ((@('blackbox.show', 'blackbox.history', 'blackbox.status', 'blackbox.rollback') | ForEach-Object { Test-YamlSafe (New-BlackboxCommand -Fn $_).Cmd }) -notcontains $false)
    Check 'bb command does not start with an anchor' (-not (New-BlackboxCommand -Fn 'blackbox.show').Cmd.StartsWith('&'))
    Check 'bb unknown verb throws' (Throws { New-BlackboxCommand -Fn 'blackbox.apply' })
    Check 'write hash keeps the old shape without args' ((Get-WriteHash 'web01' 'service.restart' 'Unravis' '' '2026-11-26T10:00:00.0000000Z') -ne (Get-WriteHash 'web01' 'service.restart' 'Unravis' 'x' '2026-11-26T10:00:00.0000000Z'))
    $shaT = [System.Security.Cryptography.SHA256]::Create()
    $oldHash = -join ($shaT.ComputeHash([System.Text.Encoding]::UTF8.GetBytes('t|f|n|c')) | Select-Object -First 6 | ForEach-Object { $_.ToString('x2') })
    Check 'write hash without args is the old formula' ((Get-WriteHash 't' 'f' 'n' '' 'c') -eq $oldHash)
    Check 'write hash covers the args' ((Get-WriteHash 'web01' 'blackbox.collector' 'redis.info' 'on' 'c') -ne (Get-WriteHash 'web01' 'blackbox.collector' 'redis.info' 'off' 'c'))
    Check 'write hash is 12 hex' ((Get-WriteHash 'a' 'b' 'c' '' 'd') -match '^[0-9a-f]{12}$')

    # ---- pulling a bundle (B6)
    Check 'pull ok zip' ($null -eq (Test-PullPath 'C:\ProgramData\Unravis Blackbox\snapshots\case-1.zip' $bbcfg))
    Check 'pull ok manifest' ($null -eq (Test-PullPath 'C:\ProgramData\Unravis Blackbox\snapshots\case-1-2.manifest.json' $bbcfg))
    foreach ($bad in @('C:\ProgramData\Unravis Blackbox\bb-20261126-11.ndjson', 'C:\ProgramData\Unravis Blackbox\snapshots\snap-000001.json', 'C:\ProgramData\Unravis Blackbox\snapshots\a\b.zip', 'C:\ProgramData\Unravis Blackbox\snapshots\*.zip', 'C:\ProgramData\Unravis Blackbox\snapshots\..\x.zip', 'C:\Windows\snapshots\a.zip', '/var/log/snapshots/a.zip', 'C:\ProgramData\Unravis Blackbox\snapshots\.zip', 'C:\ProgramData\Unravis Blackbox\snapshots\a b.zip', "C:\ProgramData\Unravis Blackbox\snapshots\a'b.zip")) {
        Check "pull refused: $bad" ($null -ne (Test-PullPath $bad $bbcfg))
    }
    Check 'pull refused: snapshots folder below the allowed one' ($null -ne (Test-PullPath 'C:\ProgramData\Unravis Blackbox\deeper\snapshots\a.zip' $bbcfg))
    Check 'pull refused: device name' ($null -ne (Test-PullPath 'C:\ProgramData\Unravis Blackbox\snapshots\nul.zip' $bbcfg))
    Check 'pull refused: COM1 manifest' ($null -ne (Test-PullPath 'C:\ProgramData\Unravis Blackbox\snapshots\com1.manifest.json' $bbcfg))
    Check 'pull refused with no log paths' ($null -ne (Test-PullPath 'C:\ProgramData\Unravis Blackbox\snapshots\a.zip' $nopath))
    Check 'pull refused: alternate stream' ($null -ne (Test-PullPath 'C:\ProgramData\Unravis Blackbox\snapshots\case-1.zip:metadata' $bbcfg))
    $pc = New-PullChunkCommand 'C:\ProgramData\Unravis Blackbox\snapshots\a.zip' 196608 196608 $true
    Check 'pull chunk text' ($pc.Contains("Open('C:\ProgramData\Unravis Blackbox\snapshots\a.zip'") -and $pc.Contains('Seek(196608') -and $pc.Contains('Get-FileHash') -and -not $pc.Contains('__'))
    Check 'pull chunk without hash' ((New-PullChunkCommand 'C:\ProgramData\Unravis Blackbox\snapshots\a.zip' 0 1024 $false) -notmatch 'Get-FileHash')
    Check 'pull chunk is YAML safe' (Test-YamlSafe $pc)
    Check 'pull chunk checks for links and hides progress' ($pc.Contains('ReparsePoint') -and $pc.Contains("ProgressPreference='SilentlyContinue'"))
    $sum = ('ab' * 32)
    $good = "1000|$sum|0|" + [Convert]::ToBase64String([byte[]](1, 2, 3))
    $pp = ConvertFrom-PullPiece $good 0 $true
    Check 'pull piece parsed' ($pp.Size -eq 1000 -and $pp.Hash -eq $sum -and $pp.Data.Length -eq 3)
    $noise = "#< CLIXML`r`nPreparing modules for first use.`r`n$good`r`n"
    Check 'pull piece ignores noise before the data line' ((ConvertFrom-PullPiece $noise 0 $true).Size -eq 1000)
    Check 'pull piece refuses a wrong offset' (Throws { ConvertFrom-PullPiece $good 5 $true })
    Check 'pull piece refuses no hash on the first piece' (Throws { ConvertFrom-PullPiece '1000|-|0|AQID' 0 $true })
    Check 'pull piece accepts a dash after the first' ((ConvertFrom-PullPiece '1000|-|10|AQID' 10 $false).Data.Length -eq 3)
    Check 'pull piece refuses garbage' (Throws { ConvertFrom-PullPiece 'Get-FileHash : file not found' 0 $true })
    Check 'pull piece refuses data after the base64' (Throws { ConvertFrom-PullPiece "1000|$sum|0|AQID extra" 0 $true })
    Check 'pull piece refuses text after the data line' (Throws { ConvertFrom-PullPiece "$good`r`nWARNING: x" 0 $true })
    Check 'pull piece refuses a short hash' (Throws { ConvertFrom-PullPiece '1000|abcd|0|AQID' 0 $true })
    Check 'retcode flag is added' ((New-SaltRemoteCommand 'salt' @('web01', 'test.ping') $cfg 30 -Retcode).Contains('--retcode-passthrough'))
    Check 'retcode flag is off by default' (-not (New-SaltRemoteCommand 'salt' @('web01', 'test.ping') $cfg 30).Contains('--retcode-passthrough'))

    # ---- path checks
    Check 'path exact folder' (Test-PathAllowed 'C:\ProgramData\Unravis' $logs)
    Check 'path prefix trap' (-not (Test-PathAllowed 'C:\ProgramData\UnravisEvil' $logs))
    Check 'path wildcard last segment' (Test-PathAllowed 'C:\ProgramData\Unravis\*.log' $logs)
    Check 'path wildcard dir refused' (-not (Test-PathAllowed 'C:\ProgramData\*\a.log' $logs))
    Check 'path linux case sensitive' (-not (Test-PathAllowed '/VAR/log/unravis/a' $logs))

    # ---- quoting of the remote command
    $r = New-SaltRemoteCommand 'salt' @('web01', 'cmd.run', "tail -n 5 'a b'") $cfg 30
    Check 'sudo prefix' ($r.StartsWith('sudo -n salt --out=json --no-color --static -t 30 '))
    Check 'quote escaping' ($r.Contains("'tail -n 5 '\''a b'\'''"))
    Check 'no sudo when off' ((New-SaltRemoteCommand 'salt-key' @('-L') ($cfg.PSObject.Copy() | ForEach-Object { $_.UseSudo = $false; $_ }) 30) -eq "salt-key --out=json --no-color '-L'")
    Check 'ShQuote hostile' ((ConvertTo-ShSingleQuoted "a'; reboot; '") -eq "'a'\''; reboot; '\'''")

    # ---- recipes
    $t = New-ReadRecipe -Recipe 'LogTail' -Os 'windows' -Path 'C:\ProgramData\Unravis\a.log' -Lines 100 -Config $cfg
    Check 'recipe win tail' ($t.Cmd -eq "Get-Content -LiteralPath 'C:\ProgramData\Unravis\a.log' -Tail 100" -and $t.Kwargs -contains 'shell=powershell')
    $t = New-ReadRecipe -Recipe 'LogTail' -Os 'linux' -Path '/var/log/unravis/a.log' -Lines 10 -Config $cfg
    Check 'recipe linux tail' ($t.Cmd -eq "tail -n 10 '/var/log/unravis/a.log'" -and $t.Kwargs -contains 'python_shell=False')
    Check 'recipe tail outside' (Throws { New-ReadRecipe -Recipe 'LogTail' -Os 'linux' -Path '/etc/shadow' -Config $cfg })
    Check 'recipe tail stream refused' (Throws { New-ReadRecipe -Recipe 'LogTail' -Os 'windows' -Path 'C:\ProgramData\Unravis\a.log:metadata' -Config $cfg })
    Check 'recipe grep stream refused' (Throws { New-ReadRecipe -Recipe 'LogGrep' -Os 'linux' -Path '/var/log/unravis/a.log:metadata' -Pattern 'x' -Config $cfg })
    Check 'recipe list stream refused' (Throws { New-ReadRecipe -Recipe 'LogList' -Os 'windows' -Path 'C:\ProgramData\Unravis\folder:metadata' -Config $cfg })
    Check 'recipe tail drive-relative refused' (Throws { New-ReadRecipe -Recipe 'LogTail' -Os 'windows' -Path 'C:a.log' -Config $cfg })
    Check 'recipe tail wildcard' (Throws { New-ReadRecipe -Recipe 'LogTail' -Os 'linux' -Path '/var/log/unravis/*.log' -Config $cfg })
    Check 'recipe grep pattern injection' (Throws { New-ReadRecipe -Recipe 'LogGrep' -Os 'linux' -Path '/var/log/unravis/a.log' -Pattern "x'; reboot; '" -Config $cfg })
    Check 'recipe grep pattern yaml' (Throws { New-ReadRecipe -Recipe 'LogGrep' -Os 'linux' -Path '/var/log/unravis/a.log' -Pattern 'Error: x' -Config $cfg })
    Check 'recipe lines too big' (Throws { New-ReadRecipe -Recipe 'LogTail' -Os 'linux' -Path '/var/log/unravis/a.log' -Lines 99999 -Config $cfg })
    Check 'recipe eventlog linux refused' (Throws { New-ReadRecipe -Recipe 'EventLog' -Os 'linux' -LogName 'Application' -Config $cfg })
    Check 'recipe eventlog name injection' (Throws { New-ReadRecipe -Recipe 'EventLog' -Os 'windows' -LogName "x'; calc; '" -Config $cfg })
    $t = New-ReadRecipe -Recipe 'EventLog' -Os 'windows' -LogName 'Application' -Lines 20 -Config $cfg
    Check 'recipe eventlog' ($t.Cmd.StartsWith("Get-WinEvent -LogName 'Application' -MaxEvents 20") -and $t.Cmd.Contains('Out-String'))

    # ---- ssh argument list: no secret, host verified, own known_hosts
    $pwCfg = $cfg.PSObject.Copy(); $pwCfg.KeyPath = ''; $pwCfg.Password = 'FAKE-PASSWORD-123'
    $a = (New-SshArgs $pwCfg 'echo hi') -join ' '
    Check 'ssh args hide password' (-not $a.Contains('FAKE-PASSWORD-123'))
    Check 'ssh args strict host key' ($a.Contains('StrictHostKeyChecking=yes') -and $a.Contains('-F NUL') -and $a.Contains('ClearAllForwardings=yes'))
    Check 'ssh args password mode' ($a.Contains('PubkeyAuthentication=no') -and -not $a.Contains('BatchMode'))
    Check 'ssh args host after --' ($a.Contains('-- 192.0.2.10 echo hi'))
    $a = (New-SshArgs $cfg 'echo hi') -join ' '
    Check 'ssh args key mode' ($a.Contains('BatchMode=yes') -and $a.Contains('PasswordAuthentication=no') -and $a.Contains('IdentitiesOnly=yes'))
    Check 'winarg plain' ((ConvertTo-WinArg 'abc') -eq 'abc')
    Check 'winarg spaces' ((ConvertTo-WinArg 'a b') -eq '"a b"')
    Check 'winarg trailing backslash' ((ConvertTo-WinArg 'C:\x y\') -eq '"C:\x y\\"')

    # ---- redaction
    Check 'redact exact secret' ((Protect-Text 'login with FAKE-PASSWORD-123 ok' @('FAKE-PASSWORD-123')) -eq 'login with [REDACTED] ok')
    Check 'redact password=' ((Protect-Text 'cfg password=hunter2, next' @()) -notmatch 'hunter2')
    Check 'redact bearer' ((Protect-Text 'authorization: Bearer abc.def.ghi' @()) -notmatch 'abc\.def')

    # ---- permissions and location
    $priv = Join-Path $tmp 'priv'; New-Item -ItemType Directory -Path $priv | Out-Null
    $pf = Join-Path $priv 'x.env'; Set-Content -LiteralPath $pf -Value 'k=v'
    Set-PrivateAcl $priv; Set-PrivateAcl $pf
    Check 'acl private after Set-PrivateAcl' ((Get-AclProblems $priv).Count -eq 0 -and (Get-AclProblems $pf).Count -eq 0)
    & icacls.exe $pf /grant '*S-1-5-32-545:R' | Out-Null
    Check 'acl detects Users group' ((Get-AclProblems $pf).Count -ge 1)
    Check 'location detects OneDrive' ((Get-LocationProblems 'C:\Users\x\OneDrive\x\.env').Count -ge 1)
    $repoRoot = (& git -C $PSScriptRoot rev-parse --show-toplevel 2>$null)
    if ($repoRoot) { Check 'location detects git repo' ((Get-LocationProblems (Join-Path $repoRoot 'tools\remote\.env')).Count -ge 1) }
    Check 'location ok for plain folder' ((Get-LocationProblems $pf).Count -eq 0)

    # ---- audit log: written, capped, no secret
    $env:UNRAVIS_REMOTE_HOME = $priv
    Write-Audit -Action 'Salt' -Decision 'ran' -Target 'web01' -Command 'salt web01 test.ping password=FAKE-PASSWORD-123' -Secrets @('FAKE-PASSWORD-123')
    $al = Get-Content -LiteralPath (Join-Path $priv 'audit.log') -Raw
    Check 'audit written' ($al -match 'test.ping')
    Check 'audit has no secret' ($al -notmatch 'FAKE-PASSWORD-123')
    [System.IO.File]::WriteAllText((Join-Path $priv 'audit.log'), ('x' * 270000))
    Write-Audit -Action 'Salt' -Decision 'ran'
    Check 'audit rotates over 256 KB' ((Test-Path (Join-Path $priv 'audit.log.1')) -and (Get-Item (Join-Path $priv 'audit.log')).Length -lt 2000)

    # ---- the script end to end, dry run (no connection). Password mode: the fake password must never show up.
    $ps = (Get-Process -Id $PID).Path
    $script1 = Join-Path $PSScriptRoot 'Invoke-RemoteSalt.ps1'
    $envFile = Join-Path $priv '.env'
    $testSettings = @('SALT_MASTER_HOST=192.0.2.10', 'SSH_USER=ops', 'SSH_PASSWORD=FAKE-PASSWORD-123',
        "SALT_MINION_TARGETS=web01,$updateTarget", ('REMOTE_LOG_PATHS=C:\ProgramData\Unravis,/var/log/unravis,' + ($updatePaths -join ',')))
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write')
    Set-PrivateAcl (Join-Path $priv '.env')
    Remove-Item (Join-Path $priv 'audit.log*') -Force
    function Run([string[]]$a) {
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'   # Windows PowerShell 5.1 turns child stderr into a terminating error under 'Stop'
        try { $o = & $ps -NoProfile -ExecutionPolicy Bypass -File $script1 @a -DryRun 2>&1 | ForEach-Object { "$_" } | Out-String; $code = $LASTEXITCODE }
        finally { $ErrorActionPreference = $prev }
        return @{ Code = $code; Out = $o }
    }
    function RunLive([string[]]$a) {
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        try { $o = & $ps -NoProfile -ExecutionPolicy Bypass -File $script1 @a 2>&1 | ForEach-Object { "$_" } | Out-String; $code = $LASTEXITCODE }
        finally { $ErrorActionPreference = $prev }
        return @{ Code = $code; Out = $o }
    }
    $r = Run @('-Action', 'Salt', '-Target', 'web01', '-Fn', 'test.ping')
    Check 'dry run ping' ($r.Code -eq 0 -and $r.Out.Contains("sudo -n salt --out=json --no-color --static -t 45 'web01' 'test.ping'") -and $r.Out.Contains('nothing was sent'))
    Check 'dry run never shows password' (-not $r.Out.Contains('FAKE-PASSWORD-123'))
    $r = Run @('-Action', 'Salt', '-Target', 'web01', '-Fn', 'state.apply')
    Check 'script refuses state.apply' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = Run @('-Action', 'Salt', '-Target', 'web*', '-Fn', 'test.ping')
    Check 'script refuses glob target' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = Run @('-Action', 'Run', '-Target', 'web01', '-Cmd', 'rm -rf /')
    Check 'script refuses rm' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = Run @('-Action', 'LogTail', '-Target', 'web01', '-Path', 'C:\ProgramData\Unravis\a.log', '-Os', 'windows')
    Check 'dry run logtail' ($r.Code -eq 0 -and $r.Out.Contains('Get-Content -LiteralPath') -and $r.Out.Contains('shell=powershell'))
    $r = Run @('-Action', 'LogTail', '-Target', 'web01', '-Path', 'C:\Windows\win.ini', '-Os', 'windows')
    Check 'script refuses path outside' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'service.restart', '-Name', 'Unravis')
    Check 'write request dry run saves nothing' ($r.Code -eq 0 -and $r.Out.Contains('nothing saved'))
    $r = RunLive @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'service.restart', '-Name', 'Unravis')
    Check 'write request is not run' ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN'))
    $hash = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $r = Run @('-Action', 'WriteApprove', '-Hash', $hash)
    Check 'write approve needs approval note' ($r.Code -ne 0 -and $r.Out.Contains('ApprovalNote is required'))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $hash, '-ApprovalNote', 'test go')
    Check 'write approve dry run' ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER'))
    $pf = Join-Path (Join-Path $priv 'pending') "$hash.json"
    $orig = Get-Content -LiteralPath $pf -Raw
    [System.IO.File]::WriteAllText($pf, $orig.Replace('Unravis', 'Other'))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $hash, '-ApprovalNote', 'test go')
    Check 'write approve refuses an edited request' ($r.Code -ne 0 -and $r.Out.Contains('does not match'))
    Check 'edited request is removed' (-not (Test-Path -LiteralPath $pf))
    $r = Run @('-Action', 'BlackboxShow', '-Target', 'web01')
    Check 'dry run blackbox show' ($r.Code -eq 0 -and $r.Out.Contains('config show --json') -and $r.Out.Contains('shell=powershell') -and $r.Out.Contains('nothing was sent'))
    $r = Run @('-Action', 'BlackboxShow', '-Target', 'web99')
    Check 'blackbox show refuses a target not listed' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = RunLive @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.collector', '-Name', 'redis.info', '-FnArgs', 'on,every=60')
    Check 'blackbox write request is not run' ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN') -and $r.Out.Contains("config set 'redis.info' on --every 60"))
    $bhash = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $r = Run @('-Action', 'WriteApprove', '-Hash', $bhash, '-ApprovalNote', 'test go')
    Check 'blackbox write approve dry run' ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER') -and $r.Out.Contains('config set') -and $r.Out.Contains('-t 170'))
    $bpf = Join-Path (Join-Path $priv 'pending') "$bhash.json"
    $borig = Get-Content -LiteralPath $bpf -Raw
    [System.IO.File]::WriteAllText($bpf, $borig.Replace('"on"', '"off"'))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $bhash, '-ApprovalNote', 'test go')
    Check 'blackbox approve refuses edited args' ($r.Code -ne 0 -and $r.Out.Contains('does not match'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.collector', '-Name', 'redis.info; calc', '-FnArgs', 'on')
    Check 'blackbox write refuses a bad id' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.keep', '-Name', 'days', '-FnArgs', '366')
    Check 'blackbox keep refuses days over 365' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.keep', '-Name', 'other', '-FnArgs', '3')
    Check 'blackbox keep refuses any other name' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    foreach ($case in @(@('blackbox.counter.add', '\Memory\Available MBytes', 'config set counters.extra add'), @('blackbox.counter.remove', '\Memory\Available MBytes', 'config set counters.extra remove'), @('blackbox.rollback', 'last', 'config rollback'))) {
        $r = RunLive @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', $case[0], '-Name', $case[1])
        Check ("blackbox request " + $case[0]) ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN') -and $r.Out.Contains($case[2]))
        $ch = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
        $r = Run @('-Action', 'WriteApprove', '-Hash', $ch, '-ApprovalNote', 'test go')
        Check ("blackbox approve dry run " + $case[0]) ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER') -and $r.Out.Contains('--retcode-passthrough'))
    }
    # A request saved before the Blackbox verbs (no args field) still verifies.
    $oldCreated = (Get-Date).ToUniversalTime().ToString('o')
    $oldH = Get-WriteHash 'web01' 'service.restart' 'Unravis' '' $oldCreated
    $oldJson = '{ "target": "web01", "fn": "service.restart", "name": "Unravis", "created": "' + $oldCreated + '" }'
    [System.IO.File]::WriteAllText((Join-Path (Join-Path $priv 'pending') "$oldH.json"), $oldJson)
    $r = Run @('-Action', 'WriteApprove', '-Hash', $oldH, '-ApprovalNote', 'test go')
    Check 'an old request without args still approves' ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER'))
    $r = Run @('-Action', 'LogPull', '-Target', 'web01', '-Path', 'C:\ProgramData\Unravis\snapshots\case-1.zip')
    Check 'dry run pull' ($r.Code -eq 0 -and $r.Out.Contains('Would copy') -and $r.Out.Contains('nothing was sent'))
    $r = Run @('-Action', 'LogPull', '-Target', 'web01', '-Path', 'C:\ProgramData\Unravis\bb-20261126-11.ndjson')
    Check 'pull refuses a recording' ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))

    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=readonly')
    $r = Run @('-Action', 'UpdateStatus', '-Target', $updateTarget)
    Check 'update status dry run in readonly' ($r.Code -eq 0 -and $r.Out.Contains('READ-ONLY') -and $r.Out.Contains('nothing was sent'))
    $r = Run @('-Action', 'WriteRequest', '-Target', $updateTarget, '-Fn', 'update.fetch', '-Name', $tag)
    Check 'readonly refuses update requests' ($r.Code -ne 0 -and $r.Out.Contains('REMOTE_MODE is readonly'))
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write')
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'update.fetch', '-Name', $tag)
    Check 'update request refuses another allowlisted minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    $r = Run @('-Action', 'WriteRequest', '-Target', $updateTarget, '-Fn', 'update.fetch', '-Name', $tag, '-FnArgs', 'extra')
    Check 'update request refuses extra arguments' ($r.Code -ne 0 -and $r.Out.Contains('no -FnArgs'))
    $updateRequest = @('-Action', 'WriteRequest', '-Target', $updateTarget, '-Fn', 'update.fetch', '-Name', $tag)
    $r = RunLive $updateRequest
    $updateHash = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    Check 'update request saves an approval hash without SSH' ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN') -and [bool]$updateHash)
    $updatePending = Join-Path $priv "pending\$updateHash.json"
    $updateRaw = Get-Content -LiteralPath $updatePending -Raw
    $updateCreated = [regex]::Match($updateRaw, '"created"\s*:\s*"([^"]+)"').Groups[1].Value
    Check 'update hash binds target verb and tag' (
        $updateHash -eq (Get-WriteHash $updateTarget 'update.fetch' $tag '' $updateCreated) -and
        $updateHash -ne (Get-WriteHash 'web01' 'update.fetch' $tag '' $updateCreated) -and
        $updateHash -ne (Get-WriteHash $updateTarget 'update.cleanup' $tag '' $updateCreated) -and
        $updateHash -ne (Get-WriteHash $updateTarget 'update.fetch' 'v0.1.0-rc.69' '' $updateCreated)
    )
    $approve = @('-Action', 'WriteApprove', '-Hash', $updateHash, '-ApprovalNote', 'test go FAKE-PASSWORD-123')
    $r = Run $approve
    Check 'update approval previews the fixed command and hides the password' (
        $r.Code -eq 0 -and $r.Out.Contains("update.fetch '$tag'") -and $r.Out.Contains("'cmd.run' '`$t=") -and
        -not $r.Out.Contains('FAKE-PASSWORD-123')
    )
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=readonly')
    $r = Run $approve
    Check 'approval rechecks write mode' ($r.Code -ne 0 -and $r.Out.Contains('REMOTE_MODE is readonly'))
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write')
    [IO.File]::WriteAllText($updatePending, $updateRaw.Replace($tag, 'v0.1.0-rc.69'))
    $r = Run $approve
    Check 'approval rejects an edited update tag' ($r.Code -ne 0 -and $r.Out.Contains('does not match'))

    $expired = (Get-Date).ToUniversalTime().AddMinutes(-61).ToString('o')
    $expiredHash = Get-WriteHash $updateTarget 'update.fetch' $tag '' $expired
    [IO.File]::WriteAllText((Join-Path $priv "pending\$expiredHash.json"),
        (@{ target = $updateTarget; fn = 'update.fetch'; name = $tag; created = $expired } | ConvertTo-Json))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $expiredHash, '-ApprovalNote', 'test go')
    Check 'update approval expires after 60 minutes' ($r.Code -ne 0 -and $r.Out.Contains('older than 60 minutes'))

    # Copy the entry point into the disposable fixture and replace only its SSH boundary.
    $r = RunLive $updateRequest
    $updateHash = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $testEntry = Join-Path $tmp 'TestEntry.ps1'
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'RemoteSalt.Lib.ps1') -Destination $tmp
    $entry = Get-Content -LiteralPath $script1 -Raw
    $dotSource = '. (Join-Path $PSScriptRoot ''RemoteSalt.Lib.ps1'')'
    if (-not $entry.Contains($dotSource)) { throw 'Cannot install the fake SSH boundary.' }
    $fakeSsh = @'
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) {
    $latest = Get-Content -LiteralPath (Join-Path (Get-RemoteHome) 'audit.log') -Tail 1 | ConvertFrom-Json
    if ($latest.decision -ne 'starting' -or $latest.command -notlike 'update.fetch*') { throw 'Missing update start audit.' }
    if ($RemoteCommand -notmatch "'cmd\.run' '\`$t=" -or $TimeoutSec -lt 630) { throw 'Unexpected fake update call.' }
    if (Test-Path -LiteralPath (Join-Path (Get-RemoteHome) "pending\$Hash.json")) { throw 'Approval was not consumed before running.' }
    return @{ Exit = 0; TimedOut = $false; Out = '{"BG-SRV-UK-01":"fake update ran UPDATE-OK"}'; Err = '' }
}
'@
    Set-Content -LiteralPath $testEntry -Value ($entry.Replace($dotSource, $dotSource + "`n" + $fakeSsh))
    Set-Content -LiteralPath (Join-Path $priv 'known_hosts') -Value 'offline fixture'
    $actualEntry = $script1
    $script1 = $testEntry
    $approve = @('-Action', 'WriteApprove', '-Hash', $updateHash, '-ApprovalNote', 'test go')
    try {
        $r = RunLive $approve
        Check 'approved update runs once through fake SSH' ($r.Code -eq 0 -and $r.Out.Contains('fake update ran'))
        $r = RunLive $approve
        Check 'used update approval cannot run again' ($r.Code -ne 0 -and $r.Out.Contains('no pending request'))
    } finally { $script1 = $actualEntry }
    $updateAudit = @(Get-Content -LiteralPath (Join-Path $priv 'audit.log') | ForEach-Object { $_ | ConvertFrom-Json } |
        Where-Object { $_.action -eq 'WriteApprove' -and $_.command -eq "update.fetch '$tag'" })
    Check 'update approval audits start and outcome in order' (($updateAudit.decision -join ',') -eq 'starting,ran' -and $updateAudit[1].exit -eq 0)

    # ---- SQL sampler service verbs: sqlstatus (read) and installsql / grantsql / enablesql / revokesql (writes)
    # grantsql and revokesql are the owner-authorised change to rule C14 (2026-11-28): off unless SQL_GRANT_ALLOWED is true.
    $sqlOn = $wcfg.PSObject.Copy(); $sqlOn | Add-Member -NotePropertyName SqlGrantAllowed -NotePropertyValue $true
    $sqlOff = $wcfg.PSObject.Copy(); $sqlOff | Add-Member -NotePropertyName SqlGrantAllowed -NotePropertyValue $false
    $sqlRo = $cfg.PSObject.Copy(); $sqlRo | Add-Member -NotePropertyName SqlGrantAllowed -NotePropertyValue $true
    Check 'sql flag defaults to off' (-not (Get-RemoteConfig (Cfg @{})).SqlGrantAllowed)
    Check 'sql flag true' ((Get-RemoteConfig (Cfg @{ SQL_GRANT_ALLOWED = 'true' })).SqlGrantAllowed)
    Check 'sql flag false' (-not (Get-RemoteConfig (Cfg @{ SQL_GRANT_ALLOWED = 'false' })).SqlGrantAllowed)
    Check 'rollback step: service.stop of UnravisBlackboxSql passes the service gate' ($null -eq (Test-WriteCall 'service.stop' 'UnravisBlackboxSql' $wcfg))
    Check 'sql flag junk throws' (Throws { Get-RemoteConfig (Cfg @{ SQL_GRANT_ALLOWED = 'maybe' }) })
    Check 'sqlstatus is a read, not a write' (($script:BlackboxReads -contains 'blackbox.sqlstatus') -and ($script:BlackboxWrites -notcontains 'blackbox.sqlstatus') -and $null -ne (Test-BlackboxWrite 'blackbox.sqlstatus' '' @() $sqlOn))
    $c = New-BlackboxCommand -Fn 'blackbox.sqlstatus'
    Check 'sqlstatus command text' ($c.Cmd.EndsWith(' & $x sql-status --json; exit $LASTEXITCODE') -and $c.Text -eq 'unravis-blackbox sql-status --json' -and $c.Kwargs -contains 'shell=powershell')
    $c = New-BlackboxCommand -Fn 'blackbox.installsql'
    Check 'installsql command text' ($c.Cmd.EndsWith(' & $x install-sql --json; exit $LASTEXITCODE') -and $c.Text -eq 'unravis-blackbox install-sql --json')
    $c = New-BlackboxCommand -Fn 'blackbox.enablesql'
    Check 'enablesql command text' ($c.Cmd.EndsWith(' & $x enable-sql --json; exit $LASTEXITCODE') -and $c.Text -eq 'unravis-blackbox enable-sql --json')
    foreach ($v in 'blackbox.installsql', 'blackbox.grantsql', 'blackbox.enablesql', 'blackbox.revokesql') {
        Check "sql write refused in readonly: $v" ($null -ne (Test-BlackboxWrite $v '' @() $sqlRo))
        Check "sql write refuses a name: $v" ($null -ne (Test-BlackboxWrite $v 'x' @() $sqlOn))
        Check "sql write refuses an argument: $v" ($null -ne (Test-BlackboxWrite $v '' @('x') $sqlOn))
        Check "sql write refuses a SQL-looking argument: $v" ($null -ne (Test-BlackboxWrite $v '' @('GRANT CONTROL SERVER TO x') $sqlOn))
        Check "sql write allowed with the flag on: $v" ($null -eq (Test-BlackboxWrite $v '' @() $sqlOn))
        Check "sql write is not a service write: $v" ($null -ne (Test-WriteCall $v '' $wcfg))
    }
    foreach ($v in 'blackbox.grantsql', 'blackbox.revokesql') {
        Check "grant/revoke refused when the flag is false: $v" ($null -ne (Test-BlackboxWrite $v '' @() $sqlOff))
        Check "grant/revoke refused when the flag is missing: $v" ($null -ne (Test-BlackboxWrite $v '' @() $wcfg))
    }
    foreach ($v in 'blackbox.installsql', 'blackbox.enablesql') {
        Check "install/enable do not need the flag: $v" ($null -eq (Test-BlackboxWrite $v '' @() $sqlOff))
    }
    # ---- BL-811: sqlfetchcert (fixed, no arguments, no flag) and sqlprobeset (closed key set, strict values), plus the reason read
    Check 'sqlfetchcert and sqlprobeset are SQL writes' (($script:SqlWrites -contains 'blackbox.sqlfetchcert') -and ($script:SqlWrites -contains 'blackbox.sqlprobeset') -and ($script:BlackboxWrites -contains 'blackbox.sqlfetchcert') -and ($script:BlackboxWrites -contains 'blackbox.sqlprobeset'))
    Check 'sqlfetchcert and sqlprobeset are not flag-gated and not reads' (($script:SqlFlagWrites -notcontains 'blackbox.sqlfetchcert') -and ($script:SqlFlagWrites -notcontains 'blackbox.sqlprobeset') -and ($script:BlackboxReads -notcontains 'blackbox.sqlfetchcert') -and ($script:BlackboxReads -notcontains 'blackbox.sqlprobeset'))
    Check 'sqlfetchcert allowed without the flag' ($null -eq (Test-BlackboxWrite 'blackbox.sqlfetchcert' '' @() $sqlOff) -and $null -eq (Test-BlackboxWrite 'blackbox.sqlfetchcert' '' @() $wcfg))
    Check 'sqlfetchcert refused in readonly' ($null -ne (Test-BlackboxWrite 'blackbox.sqlfetchcert' '' @() $sqlRo))
    Check 'sqlfetchcert takes no name and no argument' (($null -ne (Test-BlackboxWrite 'blackbox.sqlfetchcert' 'x' @() $sqlOn)) -and ($null -ne (Test-BlackboxWrite 'blackbox.sqlfetchcert' '' @('C:\x.der') $sqlOn)) -and ($null -ne (Test-BlackboxWrite 'blackbox.sqlfetchcert' '' @('127.0.0.1:1433') $sqlOn)))
    $c = New-BlackboxCommand -Fn 'blackbox.sqlfetchcert'
    Check 'sqlfetchcert command text' ($c.Cmd.EndsWith(' & $x sql-fetch-cert --json; exit $LASTEXITCODE') -and $c.Text -eq 'unravis-blackbox sql-fetch-cert --json' -and $c.Kwargs -contains 'shell=powershell' -and (Test-YamlSafe $c.Cmd) -and -not $c.Cmd.StartsWith('&'))
    foreach ($case in @(@('port', '1655', "config set probe.port '1655' --json"), @('port', '1', "config set probe.port '1' --json"), @('port', '65535', "config set probe.port '65535' --json"), @('port', 'clear', "config set probe.port 'clear' --json"),
            @('instance', 'SQL2022', "config set probe.instance 'SQL2022' --json"), @('instance', '_a', "config set probe.instance '_a' --json"), @('instance', 'abcdefghijklmnop', "config set probe.instance 'abcdefghijklmnop' --json"), @('instance', 'clear', "config set probe.instance 'clear' --json"),
            @('certificate', 'fetched', "config set probe.serverCertificate 'fetched' --json"), @('certificate', 'off', "config set probe.serverCertificate 'off' --json"))) {
        Check ("sqlprobeset allowed: $($case[0]) $($case[1])") ($null -eq (Test-BlackboxWrite 'blackbox.sqlprobeset' $case[0] @($case[1]) $sqlOff))
        $c = New-BlackboxCommand -Fn 'blackbox.sqlprobeset' -Name $case[0] -WriteArgs @($case[1])
        Check ("sqlprobeset command: $($case[0]) $($case[1])") ($c.Cmd.EndsWith(' & $x ' + $case[2] + '; exit $LASTEXITCODE') -and $c.Text -eq ('unravis-blackbox ' + $case[2]) -and (Test-YamlSafe $c.Cmd))
    }
    Check 'sqlprobeset refused in readonly' ($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' 'port' @('1655') $sqlRo))
    foreach ($bad in @(@('port', '0'), @('port', '65536'), @('port', '99999'), @('port', '100000'), @('port', '-1'), @('port', '01655'), @('port', '1655.0'), @('port', ' 1655'), @('port', '1655; calc'), @('port', 'abc'), @('port', ''), @('port', 'Clear'),
            @('instance', 'default'), @('instance', 'DEFAULT'), @('instance', 'MSSQLSERVER'), @('instance', 'a/b'), @('instance', 'a\b'), @('instance', 'host\inst'), @('instance', 'a b'), @('instance', 'a;b'), @('instance', "a'b"), @('instance', '1abc'), @('instance', 'abcdefghijklmnopq'), @('instance', 'a$'), @('instance', ''), @('instance', 'a-b'), @('instance', 'a.b'),
            @('certificate', 'C:\x.der'), @('certificate', '/etc/x.pem'), @('certificate', 'on'), @('certificate', 'Fetched'), @('certificate', 'clear'), @('certificate', ''),
            @('host', 'other-server'), @('server', 'x'), @('password', 'x'), @('user', 'x'), @('enabled', 'true'), @('Port', '1655'), @('probe.port', '1655'), @('', '1655'))) {
        Check ("sqlprobeset refused: $($bad[0]) '$($bad[1])'") ($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' $bad[0] @($bad[1]) $sqlOn))
    }
    Check 'sqlprobeset needs exactly one value' (($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' 'port' @() $sqlOn)) -and ($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' 'port' @('1655', '1656') $sqlOn)) -and ($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' 'port' $null $sqlOn)))
    Check 'sqlprobeset refuses --every style extras' ($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' 'port' @('1655', 'every=60') $sqlOn))
    Check 'sqlprobeset command refuses an unknown key' (Throws { New-BlackboxCommand -Fn 'blackbox.sqlprobeset' -Name 'host' -WriteArgs @('x') })
    Check 'sqlprobeset is not a service write and not an arbitrary config set' (($null -ne (Test-WriteCall 'blackbox.sqlprobeset' 'port' $wcfg)) -and ($null -ne (Test-BlackboxWrite 'blackbox.sqlprobeset' 'redis.info' @('on') $sqlOn)))
    Check 'sqlprobeset hash covers the value' ((Get-WriteHash 't' 'blackbox.sqlprobeset' 'port' '1655' 'c') -ne (Get-WriteHash 't' 'blackbox.sqlprobeset' 'port' '1656' 'c'))

    # BL-808: fixed SQL config keys and values.
    Check 'sqlprofileset is a SQL write' (('blackbox.sqlprofileset' -in $script:SqlWrites) -and ('blackbox.sqlprofileset' -in $script:BlackboxWrites))
    foreach ($case in @(@('profile', 'standard'), @('profile', 'everything'), @('profile', 'deep'), @('queryText', 'on'), @('queryText', 'off'))) {
        Check ("sqlprofileset allowed: $($case[0]) $($case[1])") ($null -eq (Test-BlackboxWrite 'blackbox.sqlprofileset' $case[0] @($case[1]) $sqlOff))
        $c = New-BlackboxCommand -Fn 'blackbox.sqlprofileset' -Name $case[0] -WriteArgs @($case[1])
        $tail = "config set sql.$($case[0]) '$($case[1])' --json"
        Check ("sqlprofileset command: $($case[0]) $($case[1])") ($c.Cmd.EndsWith(' & $x ' + $tail + '; exit $LASTEXITCODE') -and $c.Text -ceq "unravis-blackbox $tail" -and (Test-YamlSafe $c.Cmd))
    }
    Check 'sqlprofileset refused in readonly' ($null -ne (Test-BlackboxWrite 'blackbox.sqlprofileset' 'profile' @('deep') $sqlRo))
    foreach ($bad in @(@('extras', 'deep'), @('Profile', 'deep'), @('profile', 'minimal'), @('profile', 'Deep'), @('profile', 'deep; calc'), @('queryText', 'true'), @('queryText', 'on''; calc'), @('queryText', 'on&calc'))) {
        Check ("sqlprofileset refused: $($bad[0]) '$($bad[1])'") ($null -ne (Test-BlackboxWrite 'blackbox.sqlprofileset' $bad[0] @($bad[1]) $sqlOn))
    }
    Check 'sqlprofileset refuses a missing value' ($null -ne (Test-BlackboxWrite 'blackbox.sqlprofileset' 'profile' @() $sqlOn))
    Check 'sqlprofileset refuses extra arguments' ($null -ne (Test-BlackboxWrite 'blackbox.sqlprofileset' 'profile' @('deep', 'on') $sqlOn))
    Check 'sqlprofileset command refuses an unknown key' (Throws { New-BlackboxCommand -Fn 'blackbox.sqlprofileset' -Name 'extras' -WriteArgs @('deep') })
    # The reason code comes back through the existing read verb: sql-status --json already carries sql.reason.
    $c = New-BlackboxCommand -Fn 'blackbox.sqlstatus'
    Check 'sqlstatus (the reason read) is still one fixed read command' ($c.Cmd.EndsWith(' & $x sql-status --json; exit $LASTEXITCODE') -and ($script:BlackboxReads -contains 'blackbox.sqlstatus'))
    function Get-SqlOutcomeW([string]$Fn, [string]$Text) { Get-SqlOutcome $Fn ((@{ 'BG-SRV-UK-01' = $Text } | ConvertTo-Json -Compress)) }
    $fp = ('ab' * 32)
    $fOk = '{"file":"server.der","notAfter":"2027-01-01T00:00:00Z","expired":false,"ok":true,"saved":true,"sha256":"' + $fp + '","subject":"CN=BG-SRV-UK-01"}'
    $o = Get-SqlOutcomeW 'blackbox.sqlfetchcert' $fOk
    Check 'outcome: sqlfetchcert ok carries sha256 subject and expiry' ($o.Outcome -eq 'ok' -and $o.Rights -like "sha256=$fp subject=CN=BG-SRV-UK-01 notAfter=2027-01-01T00:00:00Z*" -and $o.Rights -notlike '*EXPIRED*')
    Check 'outcome: sqlfetchcert ok inside the salt json' ((Get-SqlOutcome 'blackbox.sqlfetchcert' ((@{ 'BG-SRV-UK-01' = "$fOk`r`n" } | ConvertTo-Json -Compress))).Outcome -eq 'ok')
    Check 'outcome: sqlfetchcert expired is still ok but says so' ((Get-SqlOutcomeW 'blackbox.sqlfetchcert' $fOk.Replace('"expired":false', '"expired":true')).Rights -like '*EXPIRED')
    Check 'outcome: sqlfetchcert refusal carries only the fixed reason' ((Get-SqlOutcomeW 'blackbox.sqlfetchcert' '{"ok":false,"reason":"timeout","message":"x"}').Detail -eq 'recorder refused: reason=timeout' -and (Get-SqlOutcomeW 'blackbox.sqlfetchcert' '{"ok":false,"reason":"timeout","message":"x"}').Outcome -eq 'failed')
    Check 'outcome: sqlfetchcert refusal with odd reason text is just other' ((Get-SqlOutcomeW 'blackbox.sqlfetchcert' '{"ok":false,"reason":"Login failed for user sa at 10.1.2.3"}').Detail -eq 'recorder refused: reason=other')
    foreach ($badOut in @('', 'ok', '{"ok":true}', '{"ok":true,"saved":false,"file":"server.der","sha256":"' + $fp + '"}', '{"ok":true,"saved":true,"file":"other.der","sha256":"' + $fp + '"}', '{"ok":true,"saved":true,"file":"server.der","sha256":"xyz"}', '{"ok":true,"saved":true,"file":"server.der","sha256":"' + ('AB' * 32) + '"}', "$fOk`n$fOk", '{"BG-SRV-UK-01":false}')) {
        Check "outcome: sqlfetchcert not success for '$badOut'" ((Get-SqlOutcomeW 'blackbox.sqlfetchcert' $badOut).Outcome -eq 'unrecognised')
    }
    $pOk = '{"change":{"seq":3,"detail":"probe.port 1655"},"ok":true,"restarted":true,"sqlRestarted":true,"sqlNote":"The SQL service was restarted."}'
    $o = Get-SqlOutcomeW 'blackbox.sqlprobeset' $pOk
    Check 'outcome: sqlprobeset ok says whether SQL was restarted' ($o.Outcome -eq 'ok' -and $o.Rights -like '*SQL service restarted*')
    Check 'outcome: sqlprobeset ok with a stopped SQL service' ((Get-SqlOutcomeW 'blackbox.sqlprobeset' '{"change":{"seq":3},"ok":true,"restarted":true,"sqlRestarted":false}').Rights -like '*SQL service not restarted*')
    $o = Get-SqlOutcomeW 'blackbox.sqlprofileset' '{"change":{"seq":3},"ok":true,"restarted":true,"sqlRestarted":true}'
    Check 'outcome: sqlprofileset reports a SQL restart' ($o.Outcome -eq 'ok' -and $o.Rights -like '*SQL service restarted*')
    $o = Get-SqlOutcomeW 'blackbox.sqlprofileset' '{"change":{"seq":3},"ok":true,"restarted":true,"sqlRestarted":false}'
    Check 'outcome: sqlprofileset reports when SQL stays stopped' ($o.Outcome -eq 'ok' -and $o.Rights -like '*SQL service not restarted*')
    $o = Get-SqlOutcomeW 'blackbox.sqlprofileset' '{"ok":false,"reason":"change-refused","message":"Query text requires deep."}'
    Check 'outcome: sqlprofileset reports a refusal' ($o.Outcome -eq 'failed' -and $o.Detail -eq 'recorder refused: reason=change-refused')
    Check 'outcome: sqlprobeset refusal is failed with the fixed reason' ((Get-SqlOutcomeW 'blackbox.sqlprobeset' '{"ok":false,"reason":"invalid-config","message":"nope"}').Outcome -eq 'failed' -and (Get-SqlOutcomeW 'blackbox.sqlprobeset' '{"ok":false,"reason":"invalid-config","message":"nope"}').Detail -eq 'recorder refused: reason=invalid-config')
    foreach ($badOut in @('', 'ok', '{"ok":true}', '{"ok":true,"restarted":true}', '{"change":{},"ok":true}', "$pOk`n$pOk", '{"BG-SRV-UK-01":false}')) {
        Check "outcome: sqlprobeset not success for '$badOut'" ((Get-SqlOutcomeW 'blackbox.sqlprobeset' $badOut).Outcome -eq 'unrecognised')
    }
    Check 'outcome: sqlfetchcert and sqlprobeset outputs do not satisfy each other' ((Get-SqlOutcomeW 'blackbox.sqlprobeset' $fOk).Outcome -eq 'unrecognised' -and (Get-SqlOutcomeW 'blackbox.sqlfetchcert' $pOk).Outcome -eq 'unrecognised')
    # The fixed SQL text: a snapshot of what the recorder prints (cmd/unravis-blackbox/grant.go), compared with the file itself.
    $repoTop = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    $grantGo = Join-Path $repoTop 'cmd\unravis-blackbox\grant.go'
    $svcGo = Join-Path $repoTop 'internal\blackbox\sqlservice.go'
    Check 'grant.go is found next to the tool' (Test-Path -LiteralPath $grantGo)
    if (Test-Path -LiteralPath $grantGo) {
        $go = Get-Content -LiteralPath $grantGo -Raw
        $gText = [regex]::Match($go, '(?s)const grantScript = `(.*?)`').Groups[1].Value
        # The plain part of the grant lives in internal/blackbox/sqlgrant_text.go (grant.go joins it with the rest), so read both.
        $plainGo = Join-Path $repoTop 'internal\blackbox\sqlgrant_text.go'
        if ((Test-Path -LiteralPath $plainGo) -and ($go -match '(?:const|var) grantScript = blackbox\.SQLGrantScript \+')) {
            $gText = [regex]::Match((Get-Content -LiteralPath $plainGo -Raw), '(?s)const SQLGrantScript = `(.*?)`').Groups[1].Value + $gText
        }
        $rText = [regex]::Match($go, '(?s)const revokeScript = `(.*?)`').Groups[1].Value
        $stmts = { param($t) @($t -split "`r?`n" | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' -and -not $_.StartsWith('--') -and $_ -notmatch '^(IF (NOT )?EXISTS \(SELECT 1 FROM sys\.server_principals|BEGIN$|END;$)' }) }
        # The recorder's text is guarded so a second run is safe (BBSC-1: IF [NOT] EXISTS on sys.server_principals, BEGIN and END); the recipe does the same look in
        # PowerShell ($have), so the guard lines are skipped here and the statements they wrap are what is compared.
        Check 'snapshot: grant statements equal what the recorder prints (2022 form)' (((& $stmts $gText) -join '|') -eq ($script:SqlGrant2022 -join '|') -and $gText.Length -gt 100)
        Check 'snapshot: revoke statements equal what the recorder prints (2022 form)' (((& $stmts $rText) -join '|') -eq ($script:SqlRevoke2022 -join '|') -and $rText.Length -gt 100)
        Check 'snapshot: the recorder names the 2019-and-older right' ($gText.Contains('SQL Server 2019 and older: use VIEW SERVER STATE') -and $rText.Contains('-- REVOKE VIEW SERVER STATE FROM [NT SERVICE\UnravisBlackboxSql];') -and $script:SqlRevoke2019[1] -eq 'REVOKE VIEW SERVER STATE FROM [NT SERVICE\UnravisBlackboxSql];' -and $script:SqlGrant2019[1] -eq 'GRANT VIEW SERVER STATE TO [NT SERVICE\UnravisBlackboxSql];')
    }
    if (Test-Path -LiteralPath $svcGo) {
        $svcText = Get-Content -LiteralPath $svcGo -Raw
        $svcName = [regex]::Match($svcText, 'SQLServiceName\s*=\s*"([^"]+)"').Groups[1].Value
        $acct = 'NT SERVICE\' + $svcName
        Check 'snapshot: the Go account is NT SERVICE plus the service name' ($svcText -match 'SQLServiceAccount\s*=\s*`NT SERVICE\\` \+ SQLServiceName')
        Check 'snapshot: the login is the account the installer creates' ($acct -eq $script:SqlLogin -and $acct -eq 'NT SERVICE\UnravisBlackboxSql')
    } else { Check 'sqlservice.go is found next to the tool' $false }
    $allowedSql = @($script:SqlGrant2022 + $script:SqlGrant2019 + $script:SqlRevoke2022 + $script:SqlRevoke2019)
    Check 'sql constants hold only the allowed statements' (@($allowedSql | Where-Object { $_ -notmatch '^(CREATE LOGIN \[NT SERVICE\\UnravisBlackboxSql\] FROM WINDOWS WITH DEFAULT_DATABASE=master;|GRANT VIEW (SERVER PERFORMANCE STATE|SERVER STATE|ANY DATABASE) TO \[NT SERVICE\\UnravisBlackboxSql\];|REVOKE VIEW (SERVER PERFORMANCE STATE|SERVER STATE|ANY DATABASE) FROM \[NT SERVICE\\UnravisBlackboxSql\];|DROP LOGIN \[NT SERVICE\\UnravisBlackboxSql\];)\z' }).Count -eq 0)
    Check 'sql grant has no sysadmin, db_owner, CONTROL, ALTER or password' (($allowedSql -join ' ') -notmatch '(?i)sysadmin|db_owner|\bCONTROL\b|\bALTER\b|PASSWORD|IMPERSONATE|ADMINISTER|SECURITYADMIN')
    foreach ($mode in 'grant', 'revoke') {
        $rec = New-SqlGrantCommand $mode
        $src = Get-EmbeddedScript $rec.Cmd
        $tokens = $null; $perrs = $null; [void][System.Management.Automation.Language.Parser]::ParseInput($src, [ref]$tokens, [ref]$perrs)
        Check "sql $mode recipe parses" ($perrs.Count -eq 0)
        Check "sql $mode recipe is the decompressed fixed source" ((Compress-UpdateSource (Get-SqlRecipeSource $mode)) -eq $src)
        Check "sql $mode recipe is one Salt call" ((Get-SaltWrappedLength $rec.Cmd) -lt $script:UpdateSingleCallLimit -and $rec.Kwargs -contains 'shell=powershell' -and -not $rec.ContainsKey('Chunks'))
        Check "sql $mode recipe is YAML safe and starts with a variable" ((Test-YamlSafe $rec.Cmd) -and $rec.Cmd.StartsWith('$t='))
        Check "sql $mode recipe uses Windows authentication only" ($src.Contains('Integrated Security=SSPI') -and $src -notmatch '(?i)password|pwd=|user id|uid=|sysadmin|db_owner|\bCONTROL\b|\bALTER\b|xp_cmdshell|\bEXEC\b|sp_')
        $send = if ($mode -eq 'grant') { @($script:SqlGrant2022 + $script:SqlGrant2019) } else { @($script:SqlRevoke2022 + $script:SqlRevoke2019) }
        $missing = @($send | Where-Object { -not $src.Contains('"' + $_ + '"') })
        Check "sql $mode recipe holds every fixed statement" ($missing.Count -eq 0)
        $inSource = @([regex]::Matches($src, '"((?:CREATE LOGIN|GRANT|REVOKE|DROP LOGIN)[^"]*)"') | ForEach-Object { $_.Groups[1].Value })
        Check "sql $mode recipe holds no other statement" (@($inSource | Where-Object { $_ -notin $allowedSql }).Count -eq 0 -and ($inSource | Where-Object { $_ -in $send }).Count -eq $send.Count)
        Check "sql $mode recipe does not depend on the caller" ((New-SqlGrantCommand $mode).Sha256 -eq $rec.Sha256 -and $rec.Sha256 -match '^[0-9a-f]{16}\z')
    }
    Check 'sql grant and revoke recipes differ' ((New-SqlGrantCommand 'grant').Sha256 -ne (New-SqlGrantCommand 'revoke').Sha256)
    Check 'sql revoke refuses while the service runs; grant has no such check' ((Get-SqlRecipeSource 'revoke').Contains('Stop it first') -and -not (Get-SqlRecipeSource 'grant').Contains('Get-Service'))
    Check 'sql recipe mode is not free text' (Throws { Get-SqlRecipeSource 'grant; DROP DATABASE x' })
    # Outcome from the output text alone (fails closed); the marker must belong to the verb that ran.
    $gOk = 'GRANT-OK as=NT AUTHORITY\SYSTEM major=16 rights=CONNECT SQL:G,VIEW ANY DATABASE:G,VIEW SERVER PERFORMANCE STATE:G'
    $rOk = 'REVOKE-OK as=NT AUTHORITY\SYSTEM major=16 login-was-present=True'
    Check 'outcome: grant ok' ((Get-SqlOutcome 'blackbox.grantsql' $gOk).Outcome -eq 'ok' -and (Get-SqlOutcome 'blackbox.grantsql' $gOk).Rights -like 'GRANT-OK as=*rights=CONNECT SQL:G*')
    Check 'outcome: grant ok inside the salt json' ((Get-SqlOutcome 'blackbox.grantsql' ((@{ m = "$gOk`r`n" } | ConvertTo-Json -Compress).Replace('"m"', '"BG-SRV-UK-01"'))).Outcome -eq 'ok')
    Check 'outcome: revoke ok' ((Get-SqlOutcome 'blackbox.revokesql' $rOk).Outcome -eq 'ok')
    Check 'outcome: GRANT-OK does not satisfy revokesql' ((Get-SqlOutcome 'blackbox.revokesql' $gOk).Outcome -eq 'unrecognised')
    Check 'outcome: REVOKE-OK does not satisfy grantsql' ((Get-SqlOutcome 'blackbox.grantsql' $rOk).Outcome -eq 'unrecognised')
    Check 'outcome: both markers is not success' ((Get-SqlOutcome 'blackbox.grantsql' "$gOk`n$rOk").Outcome -eq 'unrecognised')
    Check 'outcome: any -FAILED text is a failure even beside an OK line' ((Get-SqlOutcome 'blackbox.grantsql' "$gOk`nGRANT-FAILED as=x: boom").Outcome -eq 'failed' -and (Get-SqlOutcome 'blackbox.revokesql' "REVOKE-FAILED as=x: boom`n$rOk").Outcome -eq 'failed')
    Check 'outcome: empty or odd output is unrecognised' ((Get-SqlOutcome 'blackbox.grantsql' '').Outcome -eq 'unrecognised' -and (Get-SqlOutcome 'blackbox.installsql' '{"BG-SRV-UK-01":false}').Outcome -eq 'unrecognised' -and (Get-SqlOutcome 'blackbox.enablesql' 'ok').Outcome -eq 'unrecognised')
    $cg = New-BlackboxCommand -Fn 'blackbox.grantsql'
    Check 'grantsql verb carries the fixed recipe and its sha' ($cg.Cmd -eq (New-SqlGrantCommand 'grant').Cmd -and $cg.Text -like 'blackbox.grantsql (fixed SQL grant text, recipe sha256 *)')
    $cr = New-BlackboxCommand -Fn 'blackbox.revokesql'
    Check 'revokesql verb carries the fixed recipe and its sha' ($cr.Cmd -eq (New-SqlGrantCommand 'revoke').Cmd -and $cr.Text -like 'blackbox.revokesql (fixed SQL revoke text, recipe sha256 *)')
    # Run the real recipe logic against a fake connection (no SQL Server is contacted), in a child process.
    $harness = Join-Path $tmp 'SqlHarness.ps1'
    $harnessText = @'
param([string]$RecipePath, [string]$Major, [int]$Have, [switch]$FailOpen, [string]$Perms = 'auto', [string]$Roles = 'none', [string]$Service = 'none')
$ErrorActionPreference = 'Stop'
# The revoke recipe reads the recorder service. Never read this PC's real one: the result would depend on what is installed here.
$global:ServiceV = $Service
function Get-Service { param($Name, $ErrorAction) if ($global:ServiceV -ne 'none') { New-Object psobject -Property @{ Status = $global:ServiceV } } }
$global:Log = New-Object System.Collections.ArrayList
$global:MajorV = $Major; $global:HaveV = $Have; $global:FailV = [bool]$FailOpen
# What the fake server says the login holds: right:state pairs, and server roles. 'auto' = exactly the allowed set for that version.
$global:PermRows = New-Object System.Collections.ArrayList
$global:RoleRows = New-Object System.Collections.ArrayList
$permList = if ($Perms -eq 'auto') { if ($Major -match '^\d+$' -and [int]$Major -ge 16) { @('CONNECT SQL:G', 'VIEW ANY DATABASE:G', 'VIEW SERVER PERFORMANCE STATE:G') } else { @('CONNECT SQL:G', 'VIEW ANY DATABASE:G', 'VIEW SERVER STATE:G') } } elseif ($Perms -eq 'none') { @() } else { @($Perms -split ';') }
foreach ($x in $permList) { $i = $x.LastIndexOf(':'); [void]$global:PermRows.Add(@($x.Substring(0, $i), $x.Substring($i + 1))) }
if ($Roles -ne 'none') { foreach ($x in @($Roles -split ';')) { [void]$global:RoleRows.Add(@($x)) } }
$global:CmdMaker = {
    $c = New-Object psobject -Property @{ CommandText = ''; CommandTimeout = 0 }
    $c | Add-Member ScriptMethod ExecuteScalar { if ($this.CommandText -match 'SERVERPROPERTY') { $global:MajorV } else { $global:HaveV } }
    $c | Add-Member ScriptMethod ExecuteNonQuery { [void]$global:Log.Add($this.CommandText); 1 }
    $c | Add-Member ScriptMethod ExecuteReader {
        $rows = if ($this.CommandText -match 'server_role_members') { $global:RoleRows } else { $global:PermRows }
        $r = New-Object psobject -Property @{ I = -1; Rows = $rows }
        $r | Add-Member ScriptMethod Read { $this.I++; $this.I -lt $this.Rows.Count }
        $r | Add-Member ScriptMethod GetString { param($n) $row = $this.Rows[$this.I]; if ($row -is [string]) { $row } else { [string]$row[$n] } }
        $r | Add-Member ScriptMethod Close { }
        $r
    }
    $c
}
$global:FakeCn = New-Object psobject
$global:FakeCn | Add-Member ScriptMethod CreateCommand { & $global:CmdMaker }
$global:FakeCn | Add-Member ScriptMethod Open { if ($global:FailV) { throw 'fake open failed' } }
$global:FakeCn | Add-Member ScriptMethod Close { }
$lines = Get-Content -LiteralPath $RecipePath | ForEach-Object { if ($_ -match '^\$cn=New-Object ') { '$cn=$global:FakeCn' } else { $_ } }
$out = & ([scriptblock]::Create(($lines -join "`n")))
"OUT: $out"
"LOG: " + ($global:Log -join ' || ')
'@
    Set-Content -LiteralPath $harness -Value $harnessText -Encoding ASCII
    function Invoke-SqlHarness([string]$Mode, [string]$Major, [int]$Have, [switch]$FailOpen, [string]$Perms = 'auto', [string]$Roles = 'none', [string]$Service = 'none') {
        $rp = Join-Path $tmp "recipe-$Mode.ps1"; Set-Content -LiteralPath $rp -Value (Get-EmbeddedScript (New-SqlGrantCommand $Mode).Cmd) -Encoding ASCII
        $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        try {
            $ha = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $harness, '-RecipePath', $rp, '-Major', $Major, '-Have', [string]$Have, '-Perms', $Perms, '-Roles', $Roles, '-Service', $Service)
            if ($FailOpen) { $ha += '-FailOpen' }
            $o = & $ps @ha 2>&1 | ForEach-Object { "$_" } | Out-String; $code = $LASTEXITCODE
        } finally { $ErrorActionPreference = $prev }
        return @{ Code = $code; Out = $o; Log = [regex]::Match($o, '(?m)^LOG: (.*)$').Groups[1].Value.Trim() }
    }
    $h = Invoke-SqlHarness 'grant' '16' 0
    Check "recipe grant on SQL 2022 runs the 2022 text ($($h.Log))" ($h.Code -eq 0 -and $h.Log -eq ($script:SqlGrant2022 -join ' || ') -and $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'grant' '15' 0
    Check 'recipe grant on SQL 2019 uses VIEW SERVER STATE' ($h.Code -eq 0 -and $h.Log -eq ($script:SqlGrant2019 -join ' || ') -and -not $h.Log.Contains('PERFORMANCE'))
    $h = Invoke-SqlHarness 'grant' '16' 1
    Check 'recipe grant skips CREATE LOGIN when the login exists' ($h.Code -eq 0 -and $h.Log -eq (@($script:SqlGrant2022 | Select-Object -Skip 1) -join ' || '))
    $h = Invoke-SqlHarness 'grant' '16' 0 -FailOpen
    Check 'recipe grant failure is loud and exits 1' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and $h.Log -eq '' -and -not $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'grant' 'notanumber' 0
    Check 'recipe grant refuses an unknown SQL version' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and $h.Log -eq '')
    # The read-back: only the exact allowed set passes (no extra right, no grant option, no denied or missing right, no server role).
    $h = Invoke-SqlHarness 'grant' '16' 0
    Check 'recipe grant reports the exact rights it found' ($h.Code -eq 0 -and $h.Out.Contains('rights=CONNECT SQL:G,VIEW ANY DATABASE:G,VIEW SERVER PERFORMANCE STATE:G'))
    $h = Invoke-SqlHarness 'grant' '16' 0 -Perms 'CONNECT SQL:G;VIEW ANY DATABASE:G;VIEW SERVER PERFORMANCE STATE:G;CONTROL SERVER:G'
    Check 'recipe grant fails on an extra right' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and $h.Out.Contains('unexpected rights') -and $h.Out.Contains('CONTROL SERVER:G') -and -not $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'grant' '16' 0 -Perms 'CONNECT SQL:G;VIEW ANY DATABASE:W;VIEW SERVER PERFORMANCE STATE:G'
    Check 'recipe grant fails when a right carries the grant option (state W)' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and $h.Out.Contains('VIEW ANY DATABASE:W') -and -not $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'grant' '16' 0 -Perms 'CONNECT SQL:G;VIEW ANY DATABASE:G;VIEW SERVER PERFORMANCE STATE:D'
    Check 'recipe grant fails on a denied right' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and -not $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'grant' '16' 0 -Perms 'CONNECT SQL:G;VIEW ANY DATABASE:G'
    Check 'recipe grant fails on a missing right' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and $h.Out.Contains('missing=[VIEW SERVER PERFORMANCE STATE:G]'))
    $h = Invoke-SqlHarness 'grant' '16' 0 -Roles 'sysadmin'
    Check 'recipe grant fails on a server role membership' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and $h.Out.Contains('roles=[sysadmin]') -and -not $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'grant' '15' 0 -Perms 'CONNECT SQL:G;VIEW ANY DATABASE:G;VIEW SERVER PERFORMANCE STATE:G'
    Check 'recipe grant on SQL 2019 does not accept the 2022 right' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED'))
    $h = Invoke-SqlHarness 'grant' '16' 0 -Perms 'none'
    Check 'recipe grant fails when the login holds nothing' ($h.Code -eq 1 -and $h.Out.Contains('GRANT-FAILED') -and -not $h.Out.Contains('GRANT-OK'))
    $h = Invoke-SqlHarness 'revoke' '16' 1
    Check 'recipe revoke on SQL 2022 runs the revoke text' ($h.Code -eq 0 -and $h.Log -eq ($script:SqlRevoke2022 -join ' || ') -and $h.Out.Contains('REVOKE-OK'))
    $h = Invoke-SqlHarness 'revoke' '15' 1
    Check 'recipe revoke on SQL 2019 uses VIEW SERVER STATE' ($h.Code -eq 0 -and $h.Log -eq ($script:SqlRevoke2019 -join ' || '))
    $h = Invoke-SqlHarness 'revoke' '16' 0
    Check 'recipe revoke with no login does nothing' ($h.Code -eq 0 -and $h.Log -eq '' -and $h.Out.Contains('login-was-present=False'))
    $h = Invoke-SqlHarness 'revoke' '16' 1 -Service 'Running'
    Check 'recipe revoke refuses while the service runs and sends no SQL' ($h.Code -eq 1 -and $h.Out.Contains('REVOKE-FAILED') -and $h.Out.Contains('not stopped') -and $h.Log -eq '')

    # End to end through the script (dry run and a fake SSH boundary). The settings file is rewritten per case.
    $sqlTarget = $updateTarget
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=readonly', 'SQL_GRANT_ALLOWED=true')
    $r = Run @('-Action', 'BlackboxSqlStatus', '-Target', $sqlTarget)
    Check 'sqlstatus dry run works in readonly mode' ($r.Code -eq 0 -and $r.Out.Contains('sql-status --json') -and $r.Out.Contains('nothing was sent') -and -not $r.Out.Contains('FAKE-PASSWORD-123'))
    $r = Run @('-Action', 'BlackboxSqlStatus', '-Target', 'web01')
    Check 'sqlstatus refuses another minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    foreach ($v in 'blackbox.installsql', 'blackbox.grantsql', 'blackbox.enablesql', 'blackbox.revokesql') {
        $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', $v)
        Check "readonly refuses $v even with the flag on" ($r.Code -ne 0 -and $r.Out.Contains('REMOTE_MODE is readonly'))
    }
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write')
    foreach ($v in 'blackbox.grantsql', 'blackbox.revokesql') {
        $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', $v)
        Check "$v refused when SQL_GRANT_ALLOWED is not set" ($r.Code -ne 0 -and $r.Out.Contains('SQL_GRANT_ALLOWED'))
    }
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.installsql')
    Check 'installsql refuses another allowlisted minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    foreach ($case in @(@('blackbox.installsql', 'install-sql --json'), @('blackbox.enablesql', 'enable-sql --json'))) {
        $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', $case[0])
        $sh = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
        Check ("sql request is not run: " + $case[0]) ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN') -and $r.Out.Contains($case[1]) -and [bool]$sh)
        $r = Run @('-Action', 'WriteApprove', '-Hash', $sh, '-ApprovalNote', 'test go')
        Check ("sql approve dry run: " + $case[0]) ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER') -and $r.Out.Contains($case[1]) -and -not $r.Out.Contains('--retcode-passthrough') -and $r.Out.Contains('-t 170'))
    }
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.installsql', '-Name', 'x')
    Check 'installsql refuses a name' ($r.Code -ne 0 -and $r.Out.Contains('no name and no arguments'))
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.enablesql', '-FnArgs', 'foo,bar')
    Check 'enablesql refuses extra arguments' ($r.Code -ne 0 -and $r.Out.Contains('no name and no arguments'))
    # BL-811: sqlfetchcert and sqlprobeset end to end (REMOTE_MODE=write, SQL_GRANT_ALLOWED not set: neither needs it).
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.sqlfetchcert', '-Name', 'x')
    Check 'sqlfetchcert refuses a name' ($r.Code -ne 0 -and $r.Out.Contains('no name and no arguments'))
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.sqlfetchcert', '-FnArgs', 'C:\x.der')
    Check 'sqlfetchcert refuses a path argument' ($r.Code -ne 0 -and $r.Out.Contains('no name and no arguments'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.sqlfetchcert')
    Check 'sqlfetchcert refuses another allowlisted minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.sqlprobeset', '-Name', 'port', '-FnArgs', '1655')
    Check 'sqlprobeset refuses another allowlisted minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.sqlprofileset', '-Name', 'profile', '-FnArgs', 'deep')
    Check 'sqlprofileset refuses another allowlisted minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    foreach ($bad in @(@('port', '70000'), @('port', '0'), @('port', '1655; calc'), @('instance', 'default'), @('instance', 'a\b'), @('certificate', 'C:\x.der'), @('host', 'other'))) {
        $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.sqlprobeset', '-Name', $bad[0], '-FnArgs', $bad[1])
        Check ("sqlprobeset request refused: $($bad[0]) $($bad[1])") ($r.Code -ne 0 -and $r.Out.Contains('REFUSED'))
    }
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.sqlprobeset', '-Name', 'port')
    Check 'sqlprobeset request refused with no value' ($r.Code -ne 0 -and $r.Out.Contains('exactly one value'))
    foreach ($case in @(
        @('blackbox.sqlfetchcert', '', '', 'sql-fetch-cert --json'),
        @('blackbox.sqlprobeset', 'port', '1655', "config set probe.port '1655' --json"),
        @('blackbox.sqlprobeset', 'instance', 'SQL2022', "config set probe.instance 'SQL2022' --json"),
        @('blackbox.sqlprobeset', 'certificate', 'fetched', "config set probe.serverCertificate 'fetched' --json"),
        @('blackbox.sqlprofileset', 'profile', 'deep', "config set sql.profile 'deep' --json"),
        @('blackbox.sqlprofileset', 'queryText', 'on', "config set sql.queryText 'on' --json")
    )) {
        $reqArgs = @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', $case[0])
        if ($case[1]) { $reqArgs += @('-Name', $case[1], '-FnArgs', $case[2]) }
        $r = RunLive $reqArgs
        $ph = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
        Check ("SQL request is not run: " + $case[0] + ' ' + $case[1]) ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN') -and $r.Out.Contains($case[3]) -and [bool]$ph)
        $r = Run @('-Action', 'WriteApprove', '-Hash', $ph, '-ApprovalNote', 'test go')
        Check ("SQL approve dry run: " + $case[0] + ' ' + $case[1]) ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER') -and $r.Out.Contains($case[3]) -and -not $r.Out.Contains('--retcode-passthrough') -and $r.Out.Contains('-t 170'))
    }
    # An edited value is refused: the hash binds the key and the value.
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.sqlprobeset', '-Name', 'port', '-FnArgs', '1655')
    $ph2 = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $ppf = Join-Path (Join-Path $priv 'pending') "$ph2.json"
    $praw = Get-Content -LiteralPath $ppf -Raw
    [IO.File]::WriteAllText($ppf, $praw.Replace('1655', '1656'))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $ph2, '-ApprovalNote', 'test go')
    Check 'sqlprobeset approval rejects an edited value' ($r.Code -ne 0 -and $r.Out.Contains('does not match'))
    # An approved fetch runs once through a fake SSH boundary and prints the fingerprint; a refusal or an odd answer is an error.
    $fetchFp = ('cd' * 32)
    $fakeFetchOk = @'
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) {
    $latest = Get-Content -LiteralPath (Join-Path (Get-RemoteHome) 'audit.log') -Tail 1 | ConvertFrom-Json
    if ($latest.decision -ne 'starting' -or $latest.command -notlike '*sql-fetch-cert --json*') { throw 'Missing fetch start audit.' }
    if ($RemoteCommand -match 'retcode-passthrough') { throw 'A SQL write must not use --retcode-passthrough.' }
    if (Test-Path -LiteralPath (Join-Path (Get-RemoteHome) "pending\$Hash.json")) { throw 'Approval was not consumed before running.' }
    $line = '{"expired":false,"file":"server.der","notAfter":"2027-01-01T00:00:00Z","ok":true,"saved":true,"sha256":"__FP__","subject":"CN=BG-SRV-UK-01"}'
    return @{ Exit = 0; TimedOut = $false; Out = ('{"BG-SRV-UK-01":' + ($line | ConvertTo-Json) + '}'); Err = '' }
}
'@.Replace('__FP__', $fetchFp)
    $fakeFetchRefused = @'
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) {
    $line = '{"ok":false,"reason":"tls","message":"The SQL Server did not offer encryption."}'
    return @{ Exit = 1; TimedOut = $false; Out = ('{"BG-SRV-UK-01":' + ($line | ConvertTo-Json) + '}'); Err = '' }
}
'@
    $fakeProbeOk = @'
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) {
    if ($RemoteCommand -notlike "*probe.port*1655*--json*") { throw 'Unexpected probe command.' }
    $line = '{"change":{"seq":3,"detail":"probe.port 1655"},"ok":true,"restarted":true,"sqlRestarted":true}'
    return @{ Exit = 0; TimedOut = $false; Out = ('{"BG-SRV-UK-01":' + ($line | ConvertTo-Json) + '}'); Err = '' }
}
'@
    $entry3 = Get-Content -LiteralPath $actualEntry -Raw
    $dot3 = '. (Join-Path $PSScriptRoot ''RemoteSalt.Lib.ps1'')'
    function New-ReachFakeEntry([string]$Fake) {
        $p3 = Join-Path $tmp ('TestEntryReach' + [guid]::NewGuid().ToString('N').Substring(0, 6) + '.ps1')
        Set-Content -LiteralPath $p3 -Value ($entry3.Replace($dot3, $dot3 + "`n" + $Fake))
        return $p3
    }
    foreach ($fc in @(@('blackbox.sqlfetchcert', '', '', $fakeFetchOk, 0, 'sha256'), @('blackbox.sqlfetchcert', '', '', $fakeFetchRefused, 1, 'tls'), @('blackbox.sqlprobeset', 'port', '1655', $fakeProbeOk, 0, 'change'))) {
        $reqArgs = @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', $fc[0])
        if ($fc[1]) { $reqArgs += @('-Name', $fc[1], '-FnArgs', $fc[2]) }
        $r = RunLive $reqArgs
        $fh = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
        $fScript = New-ReachFakeEntry $fc[3]
        $script1 = $fScript
        try {
            $r = RunLive @('-Action', 'WriteApprove', '-Hash', $fh, '-ApprovalNote', 'test go')
            if ($fc[4] -eq 0) { Check ("approved $($fc[0]) $($fc[1]) runs once through fake SSH") ($r.Code -eq 0 -and $r.Out.Contains($fc[5])) }
            else { Check ("refused $($fc[0]) is an error with the fixed reason") ($r.Code -ne 0 -and $r.Out.Contains($fc[5])) }
        } finally { $script1 = $actualEntry; Remove-Item -LiteralPath $fScript -Force -ErrorAction SilentlyContinue }
    }
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write', 'SQL_GRANT_ALLOWED=true')
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.grantsql', '-FnArgs', 'GRANT CONTROL SERVER TO x')
    Check 'grantsql refuses extra arguments' ($r.Code -ne 0 -and $r.Out.Contains('no name and no arguments'))
    $r = Run @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.revokesql', '-Name', 'x')
    Check 'revokesql refuses a name' ($r.Code -ne 0 -and $r.Out.Contains('no name and no arguments'))
    $r = Run @('-Action', 'WriteRequest', '-Target', 'web01', '-Fn', 'blackbox.grantsql')
    Check 'grantsql refuses another allowlisted minion' ($r.Code -ne 0 -and $r.Out.Contains('only available'))
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.grantsql')
    $gh = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    Check 'grantsql request saves a hash and runs nothing' ($r.Code -eq 0 -and $r.Out.Contains('NOT RUN') -and $r.Out.Contains('fixed SQL grant text') -and [bool]$gh -and -not $r.Out.Contains('FAKE-PASSWORD-123'))
    $gPending = Join-Path $priv "pending\$gh.json"
    $gRaw = Get-Content -LiteralPath $gPending -Raw
    $gCreated = [regex]::Match($gRaw, '"created"\s*:\s*"([^"]+)"').Groups[1].Value
    $gSha = (New-SqlGrantCommand 'grant').Sha256Full
    Check 'grantsql request stores the full recipe sha256' ($gRaw -match ('"recipeSha256"\s*:\s*"' + $gSha + '"'))
    Check 'grantsql hash binds target, verb, time and the recipe sha' ($gh -eq (Get-WriteHash $sqlTarget 'blackbox.grantsql' '' '' $gCreated $gSha) -and $gh -ne (Get-WriteHash $sqlTarget 'blackbox.grantsql' '' '' $gCreated) -and $gh -ne (Get-WriteHash $sqlTarget 'blackbox.revokesql' '' '' $gCreated $gSha))
    Check 'a request without a recipe keeps the older hash text' ((Get-WriteHash 't' 'service.restart' 'x' '' 'c') -eq (Get-WriteHash 't' 'service.restart' 'x' '' 'c' ''))
    $gApprove = @('-Action', 'WriteApprove', '-Hash', $gh, '-ApprovalNote', 'test go FAKE-PASSWORD-123')
    $r = Run $gApprove
    Check 'grantsql approve dry run shows the fixed recipe and hides the password' ($r.Code -eq 0 -and $r.Out.Contains('CHANGING THE SERVER') -and $r.Out.Contains("'cmd.run' '`$t=") -and $r.Out.Contains('-t 170') -and -not $r.Out.Contains('--retcode-passthrough') -and -not $r.Out.Contains('FAKE-PASSWORD-123'))
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write')
    $r = Run $gApprove
    Check 'grantsql approval rechecks the flag' ($r.Code -ne 0 -and $r.Out.Contains('SQL_GRANT_ALLOWED'))
    Set-Content -LiteralPath $envFile -Value ($testSettings + 'REMOTE_MODE=write', 'SQL_GRANT_ALLOWED=true')
    [IO.File]::WriteAllText($gPending, $gRaw.Replace('grantsql', 'revokesql'))
    $r = Run $gApprove
    Check 'grantsql approval rejects an edited verb' ($r.Code -ne 0 -and $r.Out.Contains('does not match'))
    $gExpired = (Get-Date).ToUniversalTime().AddMinutes(-61).ToString('o')
    $gExpiredHash = Get-WriteHash $sqlTarget 'blackbox.grantsql' '' '' $gExpired $gSha
    [IO.File]::WriteAllText((Join-Path $priv "pending\$gExpiredHash.json"), (@{ target = $sqlTarget; fn = 'blackbox.grantsql'; name = ''; args = @(); created = $gExpired; recipeSha256 = $gSha } | ConvertTo-Json))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $gExpiredHash, '-ApprovalNote', 'test go')
    Check 'grantsql approval expires after 60 minutes' ($r.Code -ne 0 -and $r.Out.Contains('older than 60 minutes'))
    # A fake SSH boundary: checks the audit start line, the one-time approval, and returns what the recipe prints.
    $entry2 = Get-Content -LiteralPath $actualEntry -Raw
    $dot2 = '. (Join-Path $PSScriptRoot ''RemoteSalt.Lib.ps1'')'
    function New-SqlFakeEntry([string]$Fake) {
        $p2 = Join-Path $tmp ('TestEntrySql' + [guid]::NewGuid().ToString('N').Substring(0, 6) + '.ps1')
        Set-Content -LiteralPath $p2 -Value ($entry2.Replace($dot2, $dot2 + "`n" + $Fake))
        return $p2
    }
    $fakeOk = @'
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) {
    $latest = Get-Content -LiteralPath (Join-Path (Get-RemoteHome) 'audit.log') -Tail 1 | ConvertFrom-Json
    if ($latest.decision -ne 'starting' -or $latest.command -notlike 'blackbox.grantsql (fixed SQL grant text, recipe sha256 *') { throw 'Missing SQL start audit.' }
    if ($latest.note -notlike "*(request $Hash)*") { throw 'The start audit has no request hash.' }
    if ($RemoteCommand -notmatch "'cmd\.run' '\`$t=" -or $TimeoutSec -lt 200) { throw 'Unexpected fake SQL call.' }
    if ($RemoteCommand -match 'retcode-passthrough') { throw 'A SQL write must not use --retcode-passthrough.' }
    if (Test-Path -LiteralPath (Join-Path (Get-RemoteHome) "pending\$Hash.json")) { throw 'Approval was not consumed before running.' }
    return @{ Exit = 0; TimedOut = $false; Out = '{"BG-SRV-UK-01":"GRANT-OK as=FAKE major=16 rights=CONNECT SQL,VIEW ANY DATABASE,VIEW SERVER PERFORMANCE STATE"}'; Err = '' }
}
'@
    $fakeNoMarker = @'
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) {
    return @{ Exit = 0; TimedOut = $false; Out = '{"BG-SRV-UK-01":"something else happened"}'; Err = '' }
}
'@
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.grantsql')
    $gh2 = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $script1 = New-SqlFakeEntry $fakeOk
    try {
        $r = RunLive @('-Action', 'WriteApprove', '-Hash', $gh2, '-ApprovalNote', 'test go FAKE-PASSWORD-123')
        Check 'approved grantsql runs once through fake SSH' ($r.Code -eq 0 -and $r.Out.Contains('GRANT-OK'))
        $r = RunLive @('-Action', 'WriteApprove', '-Hash', $gh2, '-ApprovalNote', 'test go')
        Check 'used grantsql approval cannot run again' ($r.Code -ne 0 -and $r.Out.Contains('no pending request'))
    } finally { $script1 = $actualEntry }
    $gAudit = @(Get-Content -LiteralPath (Join-Path $priv 'audit.log') | ForEach-Object { $_ | ConvertFrom-Json } | Where-Object { $_.action -eq 'WriteApprove' -and $_.decision -in 'starting', 'ran' -and $_.command -like 'blackbox.grantsql*' })
    Check 'grantsql audit has start and outcome, the request hash and the recipe sha' (
        ($gAudit.decision -join ',') -eq 'starting,ran' -and $gAudit[0].note -like "*(request $gh2)*" -and $gAudit[1].note -like "*(request $gh2)*" -and
        $gAudit[0].command -match 'recipe sha256 [0-9a-f]{16}\)' -and $gAudit[1].exit -eq 0)
    Check 'grantsql ran line records the outcome and the rights found' ($gAudit[1].note -like '*outcome=ok*' -and $gAudit[1].note -like '*rights=CONNECT SQL,VIEW ANY DATABASE,VIEW SERVER PERFORMANCE STATE*' -and $gAudit[1].note -notlike '*FAKE-PASSWORD-123*')
    $reqAudit = @(Get-Content -LiteralPath (Join-Path $priv 'audit.log') | ForEach-Object { $_ | ConvertFrom-Json } | Where-Object { $_.action -eq 'WriteRequest' -and $_.command -like 'blackbox.grantsql*' -and $_.note -eq "hash $gh2" })
    Check 'grantsql request is audited with its hash' ($reqAudit.Count -eq 1)
    $denyAudit = @(Get-Content -LiteralPath (Join-Path $priv 'audit.log') | ForEach-Object { $_ | ConvertFrom-Json } | Where-Object { $_.decision -eq 'denied' -and $_.reason -like '*SQL_GRANT_ALLOWED*' })
    Check 'a refused grant is audited' ($denyAudit.Count -ge 1)
    Check 'sql audit never has the password' ((Get-Content -LiteralPath (Join-Path $priv 'audit.log') -Raw) -notmatch 'FAKE-PASSWORD-123')
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.revokesql')
    $rh = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $script1 = New-SqlFakeEntry $fakeNoMarker
    try {
        $r = RunLive @('-Action', 'WriteApprove', '-Hash', $rh, '-ApprovalNote', 'test go')
        Check 'revokesql without the success line is reported as a failure' ($r.Code -ne 0 -and $r.Out.Contains('did not report success'))
    } finally { $script1 = $actualEntry }
    $rAudit = @(Get-Content -LiteralPath (Join-Path $priv 'audit.log') | ForEach-Object { $_ | ConvertFrom-Json } | Where-Object { $_.decision -eq 'ran' -and $_.command -like 'blackbox.revokesql*' })
    Check 'a failed revoke is audited as unrecognised' ($rAudit.Count -eq 1 -and $rAudit[0].note -like '*outcome=unrecognised*')

    # The recipe is bound to the approval: tampering with the stored sha, a request with no sha, or a changed recipe is refused.
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.grantsql')
    $th = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $tf = Join-Path $priv "pending\$th.json"
    $tRaw = Get-Content -LiteralPath $tf -Raw
    [IO.File]::WriteAllText($tf, $tRaw.Replace($gSha, ('0' * 64)))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $th, '-ApprovalNote', 'test go')
    Check 'a tampered recipe sha in the saved request is refused' ($r.Code -ne 0 -and $r.Out.Contains('does not match'))
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.grantsql')
    $th = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $tf = Join-Path $priv "pending\$th.json"
    [IO.File]::WriteAllText($tf, ((Get-Content -LiteralPath $tf -Raw) -replace '(?m)^\s*"recipeSha256".*\r?\n', '' -replace ',(\s*)\}', '$1}'))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $th, '-ApprovalNote', 'test go')
    Check 'a saved request with the sha removed is refused' ($r.Code -ne 0 -and ($r.Out.Contains('does not match') -or $r.Out.Contains('no recipe fingerprint')))
    $tc = (Get-Date).ToUniversalTime().ToString('o')
    $th = Get-WriteHash $sqlTarget 'blackbox.grantsql' '' '' $tc
    [IO.File]::WriteAllText((Join-Path $priv "pending\$th.json"), (@{ target = $sqlTarget; fn = 'blackbox.grantsql'; name = ''; args = @(); created = $tc } | ConvertTo-Json))
    $r = Run @('-Action', 'WriteApprove', '-Hash', $th, '-ApprovalNote', 'test go')
    Check 'a grantsql request made without a recipe sha is refused even with a valid hash' ($r.Code -ne 0 -and $r.Out.Contains('no recipe fingerprint'))
    $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', 'blackbox.grantsql')
    $th = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
    $fakeChanged = @'
$script:SqlRights2022 = @('CONNECT SQL:G', 'VIEW ANY DATABASE:G', 'VIEW SERVER PERFORMANCE STATE:G', 'CONTROL SERVER:G')
function Invoke-RemoteSsh($Config, [string]$RemoteCommand, [int]$TimeoutSec) { throw 'The changed recipe must not reach the server.' }
'@
    $script1 = New-SqlFakeEntry $fakeChanged
    try {
        $r = RunLive @('-Action', 'WriteApprove', '-Hash', $th, '-ApprovalNote', 'test go')
        Check 'a recipe that changed between request and approval is refused' ($r.Code -ne 0 -and $r.Out.Contains('not the one this request was made for') -and -not $r.Out.Contains('must not reach'))
    } finally { $script1 = $actualEntry }
    Check 'the stale request is deleted' (-not (Test-Path -LiteralPath (Join-Path $priv "pending\$th.json")))

    # A forged pending file for another (allowed) minion, with a valid hash, is refused at approval by the target check.
    foreach ($forged in @(@('blackbox.installsql', ''), @('blackbox.enablesql', ''), @('blackbox.grantsql', $gSha), @('blackbox.revokesql', (New-SqlGrantCommand 'revoke').Sha256Full))) {
        $fc = (Get-Date).ToUniversalTime().ToString('o')
        $fh = Get-WriteHash 'web01' $forged[0] '' '' $fc $forged[1]
        $fo = @{ target = 'web01'; fn = $forged[0]; name = ''; args = @(); created = $fc }
        if ($forged[1]) { $fo.recipeSha256 = $forged[1] }
        [IO.File]::WriteAllText((Join-Path $priv "pending\$fh.json"), ($fo | ConvertTo-Json))
        $r = RunLive @('-Action', 'WriteApprove', '-Hash', $fh, '-ApprovalNote', 'test go')
        Check ("approval of a forged request for another host is refused: " + $forged[0]) ($r.Code -ne 0 -and $r.Out.Contains('only available') -and -not $r.Out.Contains('CHANGING THE SERVER'))
    }

    # installsql / enablesql: success is read from the recorder's JSON line (no exit code on this master); fail closed otherwise.
    function New-FixedOutFake([string]$Out) {
        return ("function Invoke-RemoteSsh(`$Config, [string]`$RemoteCommand, [int]`$TimeoutSec) {`n" +
            "    if (`$RemoteCommand -match 'retcode-passthrough') { throw 'A SQL write must not use --retcode-passthrough.' }`n" +
            "    return @{ Exit = 0; TimedOut = `$false; Out = '" + $Out.Replace("'", "''") + "'; Err = '' }`n}")
    }
    function Wrap-MinionOut([string]$Inner) { return (@{ 'BG-SRV-UK-01' = $Inner } | ConvertTo-Json -Compress) }
    $jInstall = '{"account":"NT SERVICE\\UnravisBlackboxSql","grantScript":"x","ok":true,"service":"UnravisBlackboxSql","started":false}' + "`n"
    $jEnable = '{"ok":true,"service":"UnravisBlackboxSql","started":true}' + "`n"
    $jRefused = '{"message":"The service is not installed here. Install the Blackbox first.","ok":false,"reason":"not-installed"}' + "`n"
    $cases = @(
        @('blackbox.installsql', (Wrap-MinionOut $jInstall), 0, 'outcome=ok'),
        @('blackbox.enablesql', (Wrap-MinionOut $jEnable), 0, 'outcome=ok'),
        @('blackbox.installsql', (Wrap-MinionOut $jEnable), 1, 'outcome=unrecognised'),
        @('blackbox.enablesql', (Wrap-MinionOut $jInstall), 1, 'outcome=unrecognised'),
        @('blackbox.enablesql', (Wrap-MinionOut $jRefused), 1, 'outcome=failed'),
        @('blackbox.installsql', (Wrap-MinionOut 'nothing useful'), 1, 'outcome=unrecognised'),
        @('blackbox.installsql', '{"BG-SRV-UK-01":false}', 1, 'outcome=unrecognised'),
        @('blackbox.installsql', '', 1, 'outcome=unrecognised'))
    foreach ($c in $cases) {
        $r = RunLive @('-Action', 'WriteRequest', '-Target', $sqlTarget, '-Fn', $c[0])
        $ih = [regex]::Match($r.Out, '-Hash ([0-9a-f]{12})').Groups[1].Value
        $script1 = New-SqlFakeEntry (New-FixedOutFake $c[1])
        try { $r = RunLive @('-Action', 'WriteApprove', '-Hash', $ih, '-ApprovalNote', 'test go') } finally { $script1 = $actualEntry }
        $ra = @(Get-Content -LiteralPath (Join-Path $priv 'audit.log') | ForEach-Object { $_ | ConvertFrom-Json } | Where-Object { $_.decision -eq 'ran' -and $_.note -like "*(request $ih)*" })
        $label = $c[0] + ' ' + $c[3] + ' for ' + $c[1].Substring(0, [Math]::Min(40, $c[1].Length))
        Check "sql write result is read from the output: $label" ((($r.Code -eq 0) -eq ($c[2] -eq 0)) -and $ra.Count -eq 1 -and $ra[0].note -like ('*' + $c[3] + '*'))
    }

    $audit = Get-Content -LiteralPath (Join-Path $priv 'audit.log') -Raw
    Check 'audit records denials and runs' ($audit -match '"decision":"denied"' -and $audit -match '"decision":"dryrun"')
    Check 'audit never has the password' ($audit -notmatch 'FAKE-PASSWORD-123')
    # settings readable by everyone are refused
    & icacls.exe (Join-Path $priv '.env') /grant '*S-1-5-32-545:R' | Out-Null
    $r = Run @('-Action', 'Check')
    Check 'script refuses an openly readable settings file' ($r.Code -ne 0 -and $r.Out.Contains('others can access'))
}
finally {
    $env:UNRAVIS_REMOTE_HOME = $originalRemoteHome
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
Write-Host ("{0} passed, {1} failed" -f $script:pass, $script:fail)
if ($script:fail -gt 0) { exit 1 }
exit 0   # a refused child run above leaves a non-zero $LASTEXITCODE, which pwsh -command would otherwise return
