# Library for tools/remote/Invoke-RemoteSalt.ps1 (docs/ops/REMOTE-SALT.md). Dot-source it; it has no side effects.
# Everything that decides "is this allowed" lives here so Test-RemoteSalt.ps1 can prove it without a server.
# Works on Windows PowerShell 5.1 and PowerShell 7. Never prints, logs or returns a secret except through Get-RemoteConfig.
Set-StrictMode -Version 2

# ---------------------------------------------------------------- locations
function Get-RemoteHome {
    if ($env:UNRAVIS_REMOTE_HOME) { return $env:UNRAVIS_REMOTE_HOME }
    return (Join-Path $env:USERPROFILE '.unravis-remote')
}
function Get-RemoteEnvPath { return (Join-Path (Get-RemoteHome) '.env') }

# ---------------------------------------------------------------- file permissions (current user only)
function Get-CurrentSid { return [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value }

function Set-PrivateAcl {
    # Removes inherited rights and grants the current user (by SID, so naming never matters) full control. Nobody else.
    param([Parameter(Mandatory)][string]$Path)
    $sid = Get-CurrentSid
    $isDir = (Get-Item -LiteralPath $Path -Force).PSIsContainer
    $grant = if ($isDir) { "*${sid}:(OI)(CI)F" } else { "*${sid}:F" }
    $out = & icacls.exe $Path /inheritance:r /grant:r $grant 2>&1
    if ($LASTEXITCODE -ne 0) { throw "icacls failed for ${Path}: $out" }
}

function Get-AclProblems {
    # Returns a list of problems: any identity other than you, SYSTEM or Administrators with access to the path.
    param([Parameter(Mandatory)][string]$Path)
    $problems = New-Object System.Collections.Generic.List[string]
    $me = Get-CurrentSid
    $okSids = @($me, 'S-1-5-18', 'S-1-5-32-544')
    $acl = Get-Acl -LiteralPath $Path
    foreach ($rule in $acl.Access) {
        if ($rule.AccessControlType -ne 'Allow') { continue }
        $sid = $null
        try { $sid = $rule.IdentityReference.Translate([System.Security.Principal.SecurityIdentifier]).Value } catch { $sid = [string]$rule.IdentityReference }
        if ($okSids -notcontains $sid) { $problems.Add("$Path is accessible to $($rule.IdentityReference)") }
    }
    return , $problems.ToArray()
}

function Get-LocationProblems {
    # The settings file must never sit inside a git repo or a synced folder.
    param([Parameter(Mandatory)][string]$Path)
    $problems = New-Object System.Collections.Generic.List[string]
    $full = [System.IO.Path]::GetFullPath($Path)
    if ($full -match '(?i)\\(OneDrive|Dropbox|Google Drive|iCloud Drive|Box Sync|Box)(\\|$| )') { $problems.Add("$full is inside a synced folder") }
    $dir = Split-Path -Parent $full
    while ($dir) {
        if (Test-Path -LiteralPath (Join-Path $dir '.git')) { $problems.Add("$full is inside the git repo at $dir"); break }
        $parent = Split-Path -Parent $dir
        if (-not $parent -or $parent -eq $dir) { break }
        $dir = $parent
    }
    return , $problems.ToArray()
}

# ---------------------------------------------------------------- .env parsing and validation
function Read-EnvFile {
    param([Parameter(Mandatory)][string]$Path)
    $map = @{}
    foreach ($raw in [System.IO.File]::ReadAllLines($Path)) {
        $line = $raw.Trim()
        if ($line -eq '' -or $line.StartsWith('#')) { continue }
        $i = $line.IndexOf('=')
        if ($i -lt 1) { throw "Bad line in the settings file (expected KEY=VALUE): a line has no '='." }
        $k = $line.Substring(0, $i).Trim().ToUpperInvariant()
        $v = $line.Substring($i + 1).Trim()
        if ($k -notmatch '^[A-Z][A-Z0-9_]*\z') { throw "Bad key name in the settings file: '$k'." }
        if ($v.Length -ge 2 -and (($v[0] -eq '"' -and $v[$v.Length - 1] -eq '"') -or ($v[0] -eq "'" -and $v[$v.Length - 1] -eq "'"))) { $v = $v.Substring(1, $v.Length - 2) }
        $map[$k] = $v
    }
    return $map
}

function ConvertTo-Bool {
    param([string]$Value, [bool]$Default)
    if ([string]::IsNullOrWhiteSpace($Value)) { return $Default }
    switch ($Value.Trim().ToLowerInvariant()) { { $_ -in 'true', 'yes', '1', 'on' } { return $true } { $_ -in 'false', 'no', '0', 'off' } { return $false } }
    throw "Expected true or false, got '$Value'."
}

function Split-List {
    param([string]$Value)
    if ([string]::IsNullOrWhiteSpace($Value)) { return , @() }
    return , @($Value.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
}

function Get-RemoteConfig {
    # Validates a parsed .env map and returns a config object. Throws one plain sentence on the first problem.
    param([Parameter(Mandatory)][hashtable]$Map)
    function V([string]$k) { if ($Map.ContainsKey($k)) { return [string]$Map[$k] } else { return '' } }
    $h = V 'SALT_MASTER_HOST'
    if ($h -eq '') { throw 'SALT_MASTER_HOST is empty. Type the server IP or name in the settings file.' }
    if ($h -notmatch '^([A-Za-z0-9]([A-Za-z0-9.\-]{0,251}[A-Za-z0-9])?|[0-9A-Fa-f:]{2,45})\z') { throw 'SALT_MASTER_HOST must be an IP address or a DNS name (letters, digits, dots, dashes).' }
    $port = 22
    if ((V 'SSH_PORT') -ne '') { if (-not [int]::TryParse((V 'SSH_PORT'), [ref]$port) -or $port -lt 1 -or $port -gt 65535) { throw 'SSH_PORT must be a number from 1 to 65535.' } }
    $user = V 'SSH_USER'
    if ($user -eq '') { throw 'SSH_USER is empty.' }
    if ($user -notmatch '^[A-Za-z0-9_][A-Za-z0-9._@\-]{0,63}\z') { throw 'SSH_USER has characters that are not allowed.' }
    $pw = V 'SSH_PASSWORD'; $key = V 'SSH_KEY_PATH'
    if ($pw -ne '' -and $key -ne '') { throw 'Set SSH_PASSWORD or SSH_KEY_PATH, not both.' }
    if ($pw -eq '' -and $key -eq '') { throw 'Set SSH_PASSWORD or SSH_KEY_PATH.' }
    if ($key -ne '') {
        if ($key.StartsWith('-')) { throw 'SSH_KEY_PATH must be a full file path.' }
        if (-not (Test-Path -LiteralPath $key -PathType Leaf)) { throw 'SSH_KEY_PATH does not point at an existing file.' }
        if ($key -match '(?i)\.ppk$') { throw 'SSH_KEY_PATH is a PuTTY .ppk key. OpenSSH cannot use it: in PuTTYgen choose Conversions > Export OpenSSH key.' }
    }
    $fp = V 'SSH_HOST_KEY_FINGERPRINT'
    if ($fp -ne '' -and $fp -notmatch '^SHA256:[A-Za-z0-9+/]{43}\z') { throw 'SSH_HOST_KEY_FINGERPRINT must look like SHA256:xxxxxxxx (43 characters after the colon).' }
    $targets = Split-List (V 'SALT_MINION_TARGETS')
    foreach ($t in $targets) { if ($t -notmatch '^[A-Za-z0-9][A-Za-z0-9._\-]{0,127}\z') { throw "SALT_MINION_TARGETS entry '$t' must be an exact minion id (no wildcards)." } }
    $logPaths = Split-List (V 'REMOTE_LOG_PATHS')
    foreach ($p in $logPaths) { if (-not (Test-PathCharset $p)) { throw "REMOTE_LOG_PATHS entry '$p' is not an allowed folder: use letters, digits, space, . \ / _ - only, and ':' only as a drive letter followed by a separator (C:\logs or C:/logs; not C:logs and not a.log:metadata)." } if ($p -match '\.\.') { throw "REMOTE_LOG_PATHS entry '$p' must not contain '..'." } }
    $mode = (V 'REMOTE_MODE').Trim().ToLowerInvariant()
    if ($mode -eq '') { $mode = 'readonly' }
    if ($mode -notin 'readonly', 'write') { throw "REMOTE_MODE must be readonly or write." }
    return [pscustomobject]@{
        Host = $h; Port = $port; User = $user; Password = $pw; KeyPath = $key; Fingerprint = $fp
        Targets = $targets; LogPaths = $logPaths; UseSudo = (ConvertTo-Bool (V 'SALT_USE_SUDO') $true); Mode = $mode
        SqlGrantAllowed = (ConvertTo-Bool (V 'SQL_GRANT_ALLOWED') $false)
    }
}

# ---------------------------------------------------------------- redaction
function Protect-Text {
    param([string]$Text, [string[]]$Secrets = @(), [switch]$ExactOnly)
    if ($null -eq $Text) { return '' }
    foreach ($s in $Secrets) {
        if ($s -and $s.Length -ge 1) {
            $Text = $Text.Replace($s, '[REDACTED]')
            $js = (ConvertTo-Json -InputObject $s -Compress); $js = $js.Substring(1, $js.Length - 2)   # also the JSON-escaped form
            if ($js -ne $s) { $Text = $Text.Replace($js, '[REDACTED]') }
        }
    }
    if ($ExactOnly) { return $Text }
    $Text = [regex]::Replace($Text, '(?i)\b(password|passwd|pwd|secret|api[_-]?key|token|authorization)(\s*[=:]\s*)(bearer\s+)?[^\s,;"'']+', '$1$2[REDACTED]')
    return $Text
}

# ---------------------------------------------------------------- audit log (capped, no secrets)
function Write-Audit {
    param([string]$Action, [string]$Decision, [string]$Reason = '', [string]$Target = '', [string]$Command = '', [string]$Note = '', [Nullable[int]]$ExitCode = $null, [int]$Bytes = 0, [string[]]$Secrets = @())
    $home1 = Get-RemoteHome
    if (-not (Test-Path -LiteralPath $home1)) { New-Item -ItemType Directory -Path $home1 -Force | Out-Null }
    $file = Join-Path $home1 'audit.log'
    if ((Test-Path -LiteralPath $file) -and (Get-Item -LiteralPath $file).Length -gt 262144) {
        Move-Item -LiteralPath $file -Destination "$file.1" -Force
    }
    $cmd = Protect-Text $Command $Secrets
    if ($cmd.Length -gt 400) { $cmd = $cmd.Substring(0, 400) + '...' }
    $entry = [ordered]@{ ts = (Get-Date).ToUniversalTime().ToString('o'); action = $Action; decision = $Decision; reason = (Protect-Text $Reason $Secrets); target = $Target; command = $cmd; note = (Protect-Text $Note $Secrets); exit = $ExitCode; bytes = $Bytes }
    Add-Content -LiteralPath $file -Value ($entry | ConvertTo-Json -Compress) -Encoding UTF8
}

# ---------------------------------------------------------------- argument safety
function Test-OnlyDriveColon {
    # A colon is the Windows drive separator only when a single letter at the very start is followed by it and by a separator
    # (C:\... or C:/...). Anywhere else a colon names an NTFS alternate data stream (a.log:metadata), which is a different file from the
    # one that was approved. A drive letter without a separator (C:logs, C:) is no folder either: it is resolved against whatever
    # directory the minion happens to be in. Both are refused. The match is case sensitive so that no look-alike letter counts as a drive.
    param([string]$Path)
    if ([string]::IsNullOrEmpty($Path)) { return $false }
    $rest = if ($Path -cmatch '^[A-Za-z]:[\\/]') { $Path.Substring(2) } else { $Path }
    return (-not $rest.Contains(':'))
}

function Test-PathCharset {
    param([string]$Path)
    if ($Path.Length -lt 1 -or $Path.Length -gt 260) { return $false }
    if ($Path -notmatch '^[A-Za-z0-9_ .:\\/\-]+\z') { return $false }
    return (Test-OnlyDriveColon $Path)
}

function Test-YamlSafe {
    # Salt reads CLI arguments as YAML: "key: value" would become a dict and " #" starts a comment.
    param([string]$Text)
    if ($Text -match ':(\s|$)') { return $false }
    if ($Text -match '(^|\s)#') { return $false }
    if ($Text -match '^[\[\]{}!&*|>%@`,?-]\s*$') { return $false }
    return $true
}

function Test-PathAllowed {
    # $Path must be under one of $Allowed folders. No '..', no odd characters. A wildcard is accepted only in the last segment.
    param([string]$Path, [string[]]$Allowed)
    if (-not $Allowed -or $Allowed.Count -eq 0) { return $false }
    if (-not (Test-PathCharsetWild $Path)) { return $false }
    if ($Path -match '\.\.') { return $false }
    # A backslash is a path separator only on Windows (drive-letter) paths; on Linux it is a literal character that must not pass as a separator.
    if ($Path -notmatch '^[A-Za-z]:' -and $Path.Contains('\')) { return $false }
    $norm = $Path.Replace('\', '/')
    $last = $norm.LastIndexOf('/')
    $dirPart = if ($last -ge 0) { $norm.Substring(0, $last) } else { '' }
    if ($dirPart -match '[*?]') { return $false }
    $isWin = $norm -match '^[A-Za-z]:'
    $cmp = if ($isWin) { [System.StringComparison]::OrdinalIgnoreCase } else { [System.StringComparison]::Ordinal }
    foreach ($a in $Allowed) {
        $an = $a.Replace('\', '/').TrimEnd('/')
        if ($an -eq '') { continue }
        if ($norm.Equals($an, $cmp)) { return $true }
        if ($norm.StartsWith($an + '/', $cmp)) { return $true }
    }
    return $false
}
function Test-PathCharsetWild {
    param([string]$Path)
    if ($Path.Length -lt 1 -or $Path.Length -gt 260) { return $false }
    if ($Path -notmatch '^[A-Za-z0-9_ .:\\/\-*?]+\z') { return $false }
    return (Test-OnlyDriveColon $Path)
}

function Test-SafeWord {
    # A single plain word: service name, grain name, log name. Letters, digits and . _ - only.
    param([string]$Text, [int]$Max = 80)
    return ($Text -match "^[A-Za-z0-9_][A-Za-z0-9_.\-]{0,$($Max - 1)}\z")
}

function Test-SafePattern {
    param([string]$Text)
    if ($Text -notmatch '^[A-Za-z0-9_ .:\\/\-=,@\[\]*+?]{1,200}\z') { return $false }
    return (Test-YamlSafe $Text)
}

function ConvertTo-ShSingleQuoted {
    # POSIX single-quote a value for the master's shell.
    param([string]$Text)
    return "'" + $Text.Replace("'", "'\''") + "'"
}

function Split-CommandWords {
    # Splits on spaces, keeping 'single quoted' text together (quotes removed). Returns $null when quotes do not balance.
    param([string]$Text)
    $words = New-Object System.Collections.Generic.List[string]
    $sb = New-Object System.Text.StringBuilder
    $inQ = $false; $has = $false
    foreach ($c in $Text.ToCharArray()) {
        if ($c -eq "'") { $inQ = -not $inQ; $has = $true; continue }
        if ($c -eq ' ' -and -not $inQ) { if ($has -or $sb.Length -gt 0) { $words.Add($sb.ToString()); [void]$sb.Clear(); $has = $false }; continue }
        [void]$sb.Append($c)
    }
    if ($inQ) { return $null }
    if ($has -or $sb.Length -gt 0) { $words.Add($sb.ToString()) }
    return , $words.ToArray()
}

# ---------------------------------------------------------------- the read-only gate
# Salt functions that only read, with how many arguments they take and how each is checked.
$script:ReadFns = @{
    'test.ping'        = @{ Min = 0; Max = 0; Kind = '' }
    'test.version'     = @{ Min = 0; Max = 0; Kind = '' }
    'grains.items'     = @{ Min = 0; Max = 0; Kind = '' }
    'grains.item'      = @{ Min = 1; Max = 8; Kind = 'word' }
    'status.uptime'    = @{ Min = 0; Max = 0; Kind = '' }
    'status.loadavg'   = @{ Min = 0; Max = 0; Kind = '' }
    'status.meminfo'   = @{ Min = 0; Max = 0; Kind = '' }
    'status.diskusage' = @{ Min = 0; Max = 0; Kind = '' }
    'service.status'   = @{ Min = 1; Max = 1; Kind = 'service' }
    'service.get_all'  = @{ Min = 0; Max = 0; Kind = '' }
    'file.file_exists' = @{ Min = 1; Max = 1; Kind = 'path' }
    'file.stats'       = @{ Min = 1; Max = 1; Kind = 'path' }
    'file.read'        = @{ Min = 1; Max = 1; Kind = 'path' }
}
$script:RunFns = @('manage.up', 'manage.down', 'manage.status', 'jobs.active', 'jobs.list_jobs')
$script:WriteFns = @('service.restart', 'service.start', 'service.stop')
$script:UpdateFns = @('update.fetch', 'update.blackbox', 'update.app', 'update.app-start', 'update.rollback', 'update.cleanup')
$script:UpdateTarget = 'BG-SRV-UK-01'
$script:UpdateRoot = 'D:\UnravisUpdate'
$script:UpdateSingleCallLimit = 17500   # wrapped length of a single call that is known to work
$script:UpdateChunkChars = 4500
$script:UpdateInstall = 'C:\Users\btlsupport1\AppData\Local\Programs\Unravis'
$script:UpdateManifest = 'D:\UnravisBlackbox\manifest.json'
# Denylist of lockout/critical services; write mode is also limited to one named service per approved request.
$script:ProtectedServices = '^(salt-.*|salt|sshd?|openssh.*|ssh-agent|cron|crond|dbus.*|networking|network.*|systemd.*|winrm|rpcss|dhcp|dnscache|eventlog|termservice|lanmanserver|netlogon|mpssvc|bfe|firewalld|ufw|nftables|iptables|xrdp|amazon-ssm-agent|w32time|samss|lsass|wuauserv)\z'

function Test-SaltTarget {
    param([string]$Target, $Config)
    if (-not $Target) { return 'no target given' }
    if ($Target -notmatch '^[A-Za-z0-9][A-Za-z0-9._\-]{0,127}\z') { return 'target must be one exact minion id (no wildcards, lists or compound matches)' }
    if ($Config.Targets.Count -eq 0) { return 'SALT_MINION_TARGETS is empty: run -Action Keys, then put the minion id in the settings file' }
    if ($Config.Targets -cnotcontains $Target) { return "target '$Target' is not in SALT_MINION_TARGETS" }
    return $null
}

function Test-SaltReadCall {
    # Returns $null when allowed, otherwise the reason it is refused.
    param([string]$Fn, [string[]]$FnArgs = @(), $Config)
    if (-not $script:ReadFns.ContainsKey($Fn)) { return "'$Fn' is not on the read-only list" }
    $spec = $script:ReadFns[$Fn]
    if ($FnArgs.Count -lt $spec.Min -or $FnArgs.Count -gt $spec.Max) { return "'$Fn' takes $($spec.Min) to $($spec.Max) argument(s)" }
    foreach ($a in $FnArgs) {
        if (-not (Test-YamlSafe $a)) { return 'argument could be read as YAML (": " or " #"); rephrase it' }
        switch ($spec.Kind) {
            'word' { if (-not (Test-SafeWord $a)) { return "argument '$a' is not a plain name" } }
            'service' { if (-not (Test-SafeWord $a)) { return "service name '$a' is not a plain name" } }
            'path' { if (-not (Test-PathAllowed $a $Config.LogPaths)) { return "path '$a' is outside REMOTE_LOG_PATHS (or REMOTE_LOG_PATHS is empty)" } if ($a -match '[*?]') { return 'wildcards are not allowed here' } }
        }
    }
    return $null
}

$script:PathCommands = @('tail', 'head', 'cat', 'type', 'get-content', 'ls', 'dir', 'get-childitem')
# Per command, the only options accepted (exact, case-insensitive). 'Num' lists the options whose next word is a number.
$script:CmdFlags = @{
    'tail'          = @{ Flags = @('-n', '-c'); Num = @('-n', '-c') }
    'head'          = @{ Flags = @('-n', '-c'); Num = @('-n', '-c') }
    'cat'           = @{ Flags = @(); Num = @() }
    'type'          = @{ Flags = @(); Num = @() }
    'get-content'   = @{ Flags = @('-tail', '-totalcount', '-raw'); Num = @('-tail', '-totalcount') }
    'ls'            = @{ Flags = @('-l', '-a', '-la', '-al', '-r'); Num = @() }
    'dir'           = @{ Flags = @('-name', '-recurse', '-file', '-force'); Num = @() }
    'get-childitem' = @{ Flags = @('-name', '-recurse', '-file', '-force'); Num = @() }
}

function Test-ReadOnlyCommand {
    # Gate for a free-form cmd.run string. Returns $null when allowed, otherwise the reason it is refused.
    # Deliberately tiny: file readers and listers, nothing that writes, chains or follows.
    param([string]$Cmd, $Config)
    if ([string]::IsNullOrWhiteSpace($Cmd)) { return 'empty command' }
    if ($Cmd.Length -gt 400) { return 'command is too long' }
    # No quotes at all: Salt may split the string like a shell (backslash-escapes, quotes) and a gate that reads it differently can be fooled.
    if ($Cmd -notmatch '^[A-Za-z0-9_ .:\\/\-=,@*?]+\z') { return 'command has characters that are not allowed (no quotes, | & ; < > $ ` % ^ ( ) { } or line breaks; paths with spaces are not supported here)' }
    if (-not (Test-YamlSafe $Cmd)) { return 'command could be read as YAML (": " or " #"); rephrase it' }
    if ($Cmd -match '\.\.') { return "'..' is not allowed" }
    $w = Split-CommandWords $Cmd
    if ($null -eq $w) { return 'single quotes do not balance' }
    if ($w.Count -eq 0) { return 'empty command' }
    $first = $w[0].ToLowerInvariant()
    if ($script:PathCommands -notcontains $first) { return "'$($w[0])' is not on the read-only command list (tail, head, cat, type, Get-Content, ls, dir, Get-ChildItem)" }
    $paths = 0
    $spec = $script:CmdFlags[$first]
    $numNext = $false
    for ($i = 1; $i -lt $w.Count; $i++) {
        $t = $w[$i]
        if ($numNext) {
            $numNext = $false
            if ($t -match '^[0-9]{1,6}\z') { continue }
            return "the word after the option must be a number, got '$t'"
        }
        if ($t.StartsWith('-')) {
            $tl = $t.ToLowerInvariant()
            if ($spec.Flags -notcontains $tl) { return "option '$t' is not allowed for '$($w[0])' (allowed: $(if ($spec.Flags.Count) { $spec.Flags -join ' ' } else { 'none' }))" }
            if ($spec.Num -contains $tl) { $numNext = $true }
            continue
        }
        if (-not (Test-PathAllowed $t $Config.LogPaths)) { return "'$t' is not a number or a path under REMOTE_LOG_PATHS (REMOTE_LOG_PATHS must be set and list the folder)" }
        $paths++
    }
    if ($paths -eq 0) { return 'give the full path of what to read' }
    return $null
}

function Test-WriteCall {
    # Write mode permits one non-critical service action or a fixed update recipe.
    param([string]$Fn, [string]$ServiceName, $Config)
    if ($Config.Mode -ne 'write') { return 'REMOTE_MODE is readonly; set REMOTE_MODE=write in the settings file to request changes' }
    if ($Fn -in $script:UpdateFns) {
        if (-not (Test-UpdateTag $ServiceName)) { return 'release tag must look like v0.1.0-rc.68 or v0.1.0' }
        return $null
    }
    if ($script:WriteFns -notcontains $Fn) { return "'$Fn' is not available even in write mode" }
    if (-not (Test-SafeWord $ServiceName)) { return 'service name is not a plain name' }
    if ($ServiceName.ToLowerInvariant() -match $script:ProtectedServices) { return "service '$ServiceName' is protected (it could cut off access); do it by hand" }
    return $null
}

function Test-UpdateTag([string]$Tag) {
    return ($Tag -cmatch '^v[0-9]{1,2}\.[0-9]{1,2}\.[0-9]{1,2}(-rc\.[0-9]{1,3})?\z')
}

# ---------------------------------------------------------------- Windows updates
function Compress-UpdateSource([string]$Source) {
    # Drops comment-only lines, leading indentation and blank lines so the script is shorter on the wire.
    # Only done when the script parses and holds no here-string or multi-line string (where indentation matters).
    $tokens = $null; $errors = $null
    [void][System.Management.Automation.Language.Parser]::ParseInput($Source, [ref]$tokens, [ref]$errors)
    if ($errors.Count -gt 0) { return $Source }
    foreach ($t in $tokens) {
        if ($t.Kind -in 'StringLiteral', 'StringExpandable', 'HereStringLiteral', 'HereStringExpandable' -and $t.Extent.Text.Contains("`n")) { return $Source }
    }
    $kept = foreach ($line in ($Source -split "`r?`n")) {
        $x = $line.Trim()
        if ($x -ne '' -and -not $x.StartsWith('#')) { $x }
    }
    return ($kept -join "`n")
}

function New-UpdatePowerShellCommand([string]$Source, [string]$Fn, [string]$Tag) {
    # Salt parses arguments as YAML and, for shell=powershell, wraps the command in its own base64
    # -EncodedCommand (UTF-16), which makes it about 2.7 times longer; the server refused a single command of
    # about 22,000 characters after that ("The command line is too long."), while one of 17,000 worked. So the
    # fixed script is minified and sent as plain-text lines made only of base64 and fixed words (no raw quotes
    # inside the data, no line breaks). A script that fits is one loader line that decodes the text and runs it
    # as a script block. A larger one is sent in pieces: each piece appends base64 to a file in the tag's private
    # staging folder, and a last short line checks the SHA-256 of the whole text, deletes the file, and runs it.
    # (Gzip would be smaller, but the server's security software blocks that loader pattern: "Access is denied".)
    $b64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes((Compress-UpdateSource $Source)))
    $q = [string][char]39
    $cmd = '$t=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String(' + $q + $b64 + $q + '));& ([scriptblock]::Create($t))'
    $result = @{ Cmd = $cmd; Kwargs = @('shell=powershell'); Chunks = @(); Run = '' }
    $wrapped = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($cmd)).Length + 80
    if ($Fn -and $Tag -and $wrapped -gt $script:UpdateSingleCallLimit) {
        $file = $script:UpdateRoot + '\' + $Tag + '\.run-' + ($Fn -replace '[^a-z0-9]', '-') + '.b64'
        $pieces = [int][Math]::Ceiling($b64.Length / $script:UpdateChunkChars)
        $chunks = for ($i = 0; $i -lt $pieces; $i++) {
            $start = $i * $script:UpdateChunkChars
            $piece = $b64.Substring($start, [Math]::Min($script:UpdateChunkChars, $b64.Length - $start))
            $verb = if ($i -eq 0) { 'Set-Content' } else { 'Add-Content' }
            ('$f=~{0}~;{1} -LiteralPath $f -Value ~{2}~ -NoNewline -Encoding ASCII;~CHUNK-OK {3}/{4}~' -f $file, $verb, $piece, ($i + 1), $pieces).Replace('~', $q)
        }
        $hex = ([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::ASCII.GetBytes($b64)) | ForEach-Object { $_.ToString('x2') }) -join ''
        $result.Chunks = @($chunks)
        $run = '$f=~@@FILE@@~;$t=(Get-Content -LiteralPath $f -Raw).Trim();$h=([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::ASCII.GetBytes($t))|ForEach-Object{$_.ToString(~x2~)}) -join ~~;if($h -cne ~@@HEX@@~){throw ~The staged script does not match what was sent.~};Remove-Item -LiteralPath $f -Force;& ([scriptblock]::Create([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($t))))'
        $result.Run = $run.Replace('@@FILE@@', $file).Replace('@@HEX@@', $hex).Replace('~', $q)
    }
    return $result
}

$script:UpdatePathChecks = @'
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
function Get-PlainItem([string]$path) {
    $parent = [IO.Path]::GetDirectoryName($path)
    if ($parent -and -not (Get-PlainItem $parent)) { return }
    try { $item = Get-Item -LiteralPath $path -Force -ErrorAction Stop }
    catch [System.Management.Automation.ItemNotFoundException] { return }
    if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "Refusing a reparse point at $path" }
    $item
}
'@

function New-UpdateCommand {
    param([string]$Fn, [string]$Tag)
    if ($Fn -notin $script:UpdateFns -or -not (Test-UpdateTag $Tag)) { throw 'Unknown update action or invalid release tag.' }
    $header = '$tag = ' + (ConvertTo-ShSingleQuoted $Tag) + "`n" + $script:UpdatePathChecks + "`n" + @'
$ProgressPreference = 'SilentlyContinue'
function Get-PlainTree($item) {
    if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "Refusing a reparse point at $($item.FullName)" }
    $item
    if ($item.PSIsContainer) {
        Get-ChildItem -LiteralPath $item.FullName -Force | ForEach-Object { Get-PlainTree $_ }
    }
}
function Get-Sha256([string]$path) {
    (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
}
'@
    $stage = @'
$updateRoot = 'D:\UnravisUpdate'
$stage = Join-Path $updateRoot $tag
$marker = Join-Path $stage '.verified'
function Assert-PrivateStage($item) {
    $trusted = @('S-1-5-18', 'S-1-5-32-544', [Security.Principal.WindowsIdentity]::GetCurrent().User.Value)
    $acl = Get-Acl -LiteralPath $item.FullName
    $writeRights = -bnot [int][Security.AccessControl.FileSystemRights]::ReadAndExecute
    $writeRights = $writeRights -band (-bnot [int][Security.AccessControl.FileSystemRights]::Synchronize)
    if ($acl.GetOwner([Security.Principal.SecurityIdentifier]).Value -notin $trusted) {
        throw "Staging must be owned by the Salt account, Administrators or SYSTEM ($($item.FullName))."
    }
    foreach ($rule in $acl.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
        if ($rule.AccessControlType -eq 'Allow' -and $rule.IdentityReference.Value -notin $trusted -and ($rule.FileSystemRights -band $writeRights)) {
            throw "Staging is writable by another account ($($item.FullName))."
        }
    }
}
function Assert-VerifiedStage {
    foreach ($path in @($updateRoot, $stage, $marker)) {
        $item = Get-PlainItem $path
        if (-not $item) { throw "Run update.fetch successfully for $tag first." }
        Assert-PrivateStage $item
    }
    if ($item.PSIsContainer -or (Get-Content -LiteralPath $marker -Raw) -cne $tag) {
        throw "Invalid fetch marker for $tag."
    }
}
'@
    $install = @'
$install = 'C:\Users\btlsupport1\AppData\Local\Programs\Unravis'
$appExe = Join-Path $install 'unravis.exe'
'@
    $appSwap = @'
$managed = @('unravis.exe', 'unravis-blackbox.exe', 'unravis-setup.exe', 'bin')
function Stop-InstalledApp {
    foreach ($process in @(Get-Process -Name unravis -ErrorAction SilentlyContinue)) {
        try {
            # Keep a handle to the same process across the path check, stop and wait.
            try { $null = $process.Handle; $path = $process.Path }
            catch { if ($process.HasExited) { continue }; throw }
            if (-not [string]::Equals($path, $appExe, [StringComparison]::OrdinalIgnoreCase)) { continue }
            try { $process.Kill() }
            catch { if (-not $process.HasExited) { throw } }
            if (-not $process.WaitForExit(30000)) { throw 'Timed out waiting for the installed Unravis app to exit.' }
        } finally { $process.Dispose() }
    }
}
function Get-PayloadHashes($item) {
    if (-not $item.PSIsContainer) { return (Get-Sha256 $item.FullName) }
    foreach ($file in @(Get-PlainTree $item | Where-Object { -not $_.PSIsContainer } | Sort-Object FullName)) {
        $relative = $file.FullName.Substring($item.FullName.Length + 1)
        '{0}  {1}' -f (Get-Sha256 $file.FullName), $relative
    }
}
function Move-UpdateItem([string]$from, [string]$to) {
    if (Get-PlainItem $to) { throw "The destination already exists ($to)." }
    Move-Item -LiteralPath $from -Destination $to -ErrorAction Stop
    $moves.Add(@{ From = $from; To = $to })
}
function Invoke-AppSwap([switch]$Rollback) {
    $installed = Get-PlainItem $install
    if (-not $installed -or -not $installed.PSIsContainer) { throw 'The per-user Unravis install folder is missing.' }
    $receiptPath = Join-Path $install "update-$tag.txt"
    $plans = foreach ($name in $managed) {
        $live = Join-Path $install $name
        $old = "$live.old"
        $backup = Get-PlainItem $old
        if ($backup) { $null = Get-PlainTree $backup }
        $source = if (-not $Rollback) { Get-PlainItem (Join-Path $appSource $name) }
        $current = if ($source -or ($Rollback -and $backup)) { Get-PlainItem $live }
        if ($current) { $null = Get-PlainTree $current }
        if ($source) {
            Get-PlainTree $source | ForEach-Object { Assert-PrivateStage $_ }
            if ($source.PSIsContainer -ne ($name -eq 'bin')) { throw "Unexpected archive item type ($name)." }
            $newHashes = @(Get-PayloadHashes $source)
            $oldHashes = if ($current) { @(Get-PayloadHashes $current) }
        } else {
            $newHashes = @()
            $oldHashes = @()
        }
        [pscustomobject]@{ Name = $name; Live = $live; Old = $old; Current = $current; Backup = $backup
            Source = $source; NewHashes = $newHashes; OldHashes = $oldHashes }
    }
    $payloads = @($plans | Where-Object Source)
    if ($Rollback) {
        if (-not @($plans | Where-Object Backup).Count) { Write-Output 'No app backups to restore.'; return }
    } else {
        if (-not $plans[0].Source) { throw 'The portable archive is missing unravis.exe.' }
        $different = @($payloads | Where-Object {
            -not $_.Current -or $_.Current.PSIsContainer -ne $_.Source.PSIsContainer -or
                ($_.NewHashes -join "`n") -cne ($_.OldHashes -join "`n")
        })
        if (-not $different.Count) { Write-Output 'App payload hashes already match. App backups are retained.'; return }
        $priorReceipt = Get-PlainItem $receiptPath
        if ($priorReceipt -and $priorReceipt.PSIsContainer) { throw "Expected a file at $receiptPath" }
    }

    $work = Join-Path $install ('.update-' + [guid]::NewGuid().ToString('N') + '.old')
    $null = New-Item -ItemType Directory -Path $work
    $moves = New-Object 'System.Collections.Generic.List[hashtable]'
    $restored = $true
    try {
        if (-not $Rollback) {
            foreach ($plan in $payloads) {
                $candidate = Join-Path $work $plan.Name
                Copy-Item -LiteralPath $plan.Source.FullName -Destination $candidate -Recurse
                if ((@(Get-PayloadHashes (Get-PlainItem $candidate)) -join "`n") -cne ($plan.NewHashes -join "`n")) {
                    throw "Copied SHA-256 differs for $($plan.Name)."
                }
            }
            $receipt = Join-Path $work 'receipt.txt'
            $lines = foreach ($plan in $payloads) {
                "[old $($plan.Name)]"
                if ($null -eq $plan.Current) { '(absent)' } else { $plan.OldHashes }
                "[new $($plan.Name)]"
                $plan.NewHashes
            }
            Set-Content -LiteralPath $receipt -Value $lines -Encoding UTF8
        }

        Stop-InstalledApp
        foreach ($plan in $plans) {
            if ($Rollback) {
                if (-not $plan.Backup) { continue }
                if ($plan.Current) { Move-UpdateItem $plan.Live (Join-Path $work "$($plan.Name).displaced") }
                Move-UpdateItem $plan.Old $plan.Live
            } else {
                if ($plan.Backup) { Move-UpdateItem $plan.Old (Join-Path $work "$($plan.Name).previous") }
                if (-not $plan.Source) { continue }
                if ($plan.Current) { Move-UpdateItem $plan.Live $plan.Old }
                Move-UpdateItem (Join-Path $work $plan.Name) $plan.Live
                if ((@(Get-PayloadHashes (Get-PlainItem $plan.Live)) -join "`n") -cne ($plan.NewHashes -join "`n")) {
                    throw "Installed SHA-256 differs for $($plan.Name)."
                }
            }
        }
        if (-not $Rollback) {
            if ($priorReceipt) { Move-UpdateItem $receiptPath (Join-Path $work 'receipt.previous') }
            Move-UpdateItem $receipt $receiptPath
        }
    } catch {
        for ($i = $moves.Count - 1; $i -ge 0; $i--) {
            try {
                if (Get-PlainItem $moves[$i].From) { throw 'Restore destination already exists.' }
                Move-Item -LiteralPath $moves[$i].To -Destination $moves[$i].From -ErrorAction Stop
            }
            catch { $restored = $false; Write-Warning "Could not restore $($moves[$i].From). Recovery files remain in $work." }
        }
        throw
    } finally {
        if ($restored) {
            # Only the unique, transaction-owned .old directory is deleted in the install tree.
            try {
                $null = Get-PlainTree (Get-PlainItem $work)
                Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction Stop
            }
            catch { Write-Warning "Could not remove the transaction backup $work." }
        }
    }
    if ($Rollback) { Write-Output 'App backups restored.' }
    else { Write-Output "App payloads installed and verified. Hashes saved in $receiptPath." }
}
'@
    $body = switch ($Fn) {
        'update.fetch' { $stage; @'
if (-not (Get-PlainItem $updateRoot)) {
    $security = New-Object Security.AccessControl.DirectorySecurity
    $security.SetAccessRuleProtection($true, $false)
    foreach ($sid in @('S-1-5-18', 'S-1-5-32-544', [Security.Principal.WindowsIdentity]::GetCurrent().User.Value) | Select-Object -Unique) {
        $identity = New-Object Security.Principal.SecurityIdentifier($sid)
        $rule = New-Object Security.AccessControl.FileSystemAccessRule($identity, 'FullControl', 'ContainerInherit,ObjectInherit', 'None', 'Allow')
        $security.AddAccessRule($rule)
    }
    $null = [IO.Directory]::CreateDirectory($updateRoot, $security)
}
Assert-PrivateStage (Get-PlainItem $updateRoot)
$existing = Get-PlainItem $stage
if ($existing) {
    Get-PlainTree $existing | ForEach-Object { Assert-PrivateStage $_ }
    if (Get-PlainItem $marker) { Remove-Item -LiteralPath $marker -Force }
    Remove-Item -LiteralPath $stage -Recurse -Force
}
$null = New-Item -ItemType Directory -Path $stage
$archives = [ordered]@{ app = "unravis-$tag-windows-x64.zip"; blackbox = "unravis-blackbox-$tag-windows-x64.zip" }
$baseUrl = "https://github.com/abhinavjp/unravis/releases/download/$tag"
$sums = Join-Path $stage 'SHA256SUMS.txt'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/SHA256SUMS.txt" -OutFile $sums
$lines = @(Get-Content -LiteralPath $sums)
foreach ($name in $archives.Values) {
    $zip = Join-Path $stage $name
    Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/$name" -OutFile $zip
    $expected = @($lines | ForEach-Object {
        if ($_ -match ('^([0-9a-f]{64})[ \t]+\*?' + [regex]::Escape($name) + '\z')) { $Matches[1] }
    })
    if ($expected.Count -ne 1 -or (Get-Sha256 $zip) -ne $expected[0]) {
        throw "Missing, ambiguous or mismatched SHA-256 for $name."
    }
}
foreach ($kind in $archives.Keys) {
    Expand-Archive -LiteralPath (Join-Path $stage $archives[$kind]) -DestinationPath (Join-Path $stage $kind)
}
Set-Content -LiteralPath $marker -Value $tag -Encoding ASCII -NoNewline
Write-Output "Verified and extracted both archives for $tag."
'@ }
        'update.blackbox' { $stage; @'
Assert-VerifiedStage
if (-not (Get-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue)) { throw 'The UnravisBlackbox service is not installed.' }
$recorder = Get-PlainItem (Join-Path $stage 'blackbox\unravis-blackbox.exe')
if (-not $recorder -or $recorder.PSIsContainer) { throw 'The verified recorder executable is missing.' }
Assert-PrivateStage (Get-PlainItem $recorder.DirectoryName)
Assert-PrivateStage $recorder
$svc = Get-CimInstance -ClassName Win32_Service -Filter "Name='UnravisBlackbox'"
$installed = if ($svc.PathName -match '^\s*"([^"]+)"') { $Matches[1] } else { ($svc.PathName -split '\s+')[0] }
$installedItem = Get-PlainItem $installed
if (-not $installedItem -or $installedItem.PSIsContainer) { throw 'Could not find the installed recorder program.' }
$runCopy = Join-Path $installedItem.DirectoryName 'unravis-blackbox-update.exe'
if (Get-PlainItem $runCopy) { Remove-Item -LiteralPath $runCopy -Force }
Copy-Item -LiteralPath $recorder.FullName -Destination $runCopy
$launched = $true
try { & $runCopy update --json }
catch {
    $launched = $false
    $why = $_.Exception.Message
    $zone = if (Get-Item -LiteralPath $recorder.FullName -Stream Zone.Identifier -ErrorAction SilentlyContinue) { 'has Zone.Identifier' } else { 'no Zone.Identifier' }
    $sig = (Get-AuthenticodeSignature -LiteralPath $recorder.FullName).Status
    Write-Output "The new recorder cannot be launched here ($why; $zone; signature $sig). Swapping the program file by hand, the same steps the recorder takes."
}
finally { if (Get-PlainItem $runCopy) { Remove-Item -LiteralPath $runCopy -Force -ErrorAction SilentlyContinue } }
if (-not $launched) {
    $old = $installedItem.FullName + '.old'
    $newCopy = $installedItem.FullName + '.new'
    if (Get-PlainItem $newCopy) { Remove-Item -LiteralPath $newCopy -Force }
    if ((Get-Sha256 $installedItem.FullName) -eq (Get-Sha256 $recorder.FullName)) { Write-Output 'The recorder is already current.'; Write-Output 'UPDATE-OK'; return }
    Copy-Item -LiteralPath $recorder.FullName -Destination $newCopy
    if ((Get-Sha256 $newCopy) -ne (Get-Sha256 $recorder.FullName)) { Remove-Item -LiteralPath $newCopy -Force; throw 'The copied recorder does not match the verified one.' }
    $wasRunning = (Get-Service -Name 'UnravisBlackbox').Status -eq 'Running'
    if ($wasRunning) { Stop-Service -Name 'UnravisBlackbox' -ErrorAction Stop; (Get-Service -Name 'UnravisBlackbox').WaitForStatus('Stopped', [TimeSpan]::FromSeconds(30)) }
    if (Get-PlainItem $old) { Remove-Item -LiteralPath $old -Force }
    Move-Item -LiteralPath $installedItem.FullName -Destination $old
    Move-Item -LiteralPath $newCopy -Destination $installedItem.FullName
    $good = $true
    if ($wasRunning) {
        try { Start-Service -Name 'UnravisBlackbox' -ErrorAction Stop; Start-Sleep -Seconds 3; $good = (Get-Service -Name 'UnravisBlackbox').Status -eq 'Running' } catch { $good = $false }
    }
    if (-not $good) {
        if ((Get-Service -Name 'UnravisBlackbox').Status -ne 'Stopped') { Stop-Service -Name 'UnravisBlackbox' -Force -ErrorAction SilentlyContinue; Start-Sleep -Seconds 2 }
        Remove-Item -LiteralPath $installedItem.FullName -Force
        Move-Item -LiteralPath $old -Destination $installedItem.FullName
        Start-Service -Name 'UnravisBlackbox' -ErrorAction SilentlyContinue
        throw 'The new recorder did not stay running, so the previous program was put back.'
    }
    Write-Output "The recorder program was replaced by hand and the service is $((Get-Service -Name 'UnravisBlackbox').Status). The previous program is kept as unravis-blackbox.exe.old."
    Write-Output 'UPDATE-OK'
    return
}
if ($LASTEXITCODE -ne 0) { throw "The recorder update exited with code $LASTEXITCODE." }
'@ }
        'update.app' { $stage; $install; $appSwap; @'
Assert-VerifiedStage
$appSource = Join-Path $stage 'app'
$archiveRoot = Get-PlainItem $appSource
if (-not $archiveRoot -or -not $archiveRoot.PSIsContainer) { throw 'The verified app directory is missing.' }
Assert-PrivateStage $archiveRoot
Invoke-AppSwap
'@ }
        'update.app-start' { $install; @'
$sessionList = @(& quser.exe)
if ($LASTEXITCODE -ne 0 -or -not ($sessionList -match '^\s*>?\s*btlsupport1\s+(?:\S+\s+)?\d+\s+Active(?:\s|$)')) {
    Write-Output 'No active btlsupport1 session found. The app was not started.'
    Write-Output 'UPDATE-OK (nothing changed)'
    return
}
$program = Get-PlainItem $appExe
if (-not $program -or $program.PSIsContainer) { throw 'The installed app executable is missing.' }
$task = 'UnravisUpdate-' + [guid]::NewGuid().ToString('N')
$action = New-ScheduledTaskAction -Execute $appExe -WorkingDirectory $install
$principal = New-ScheduledTaskPrincipal -UserId btlsupport1 -LogonType Interactive
$null = Register-ScheduledTask -TaskName $task -Action $action -Principal $principal
try {
    $before = (Get-ScheduledTaskInfo -TaskName $task).LastRunTime
    Start-ScheduledTask -TaskName $task
    $deadline = [datetime]::UtcNow.AddSeconds(30)
    do {
        Start-Sleep -Milliseconds 250
        $info = Get-ScheduledTaskInfo -TaskName $task
        $ran = $info.LastRunTime -ne $before -and $info.LastTaskResult -ne 267011 # SCHED_S_TASK_HAS_NOT_RUN
    } until ($ran -or [datetime]::UtcNow -ge $deadline)
    if (-not $ran -or $info.LastTaskResult -notin 0, 267009) {
        throw "The interactive task did not start successfully (result $($info.LastTaskResult))."
    }
    Write-Output 'Started Unravis in the btlsupport1 session.'
} finally {
    Unregister-ScheduledTask -TaskName $task -Confirm:$false
}
'@ }
        'update.rollback' { $install; $appSwap; @'
Write-Output 'For Blackbox rollback, use the installed unravis-blackbox.exe.old to restore the recorder manually.'
Invoke-AppSwap -Rollback
'@ }
        'update.cleanup' { $stage; @'
$existing = Get-PlainItem $stage
if ($existing) {
    Assert-PrivateStage (Get-PlainItem $updateRoot)
    Get-PlainTree $existing | ForEach-Object { Assert-PrivateStage $_ }
    Remove-Item -LiteralPath $stage -Recurse -Force
}
Write-Output "Staging cleared for $tag."
'@ }
    }
    $source = $header + "`n" + @'
$mutex = New-Object Threading.Mutex($false, 'Global\UnravisRemoteUpdate')
$locked = $false
try {
    try { $locked = $mutex.WaitOne(0) } catch [Threading.AbandonedMutexException] { $locked = $true }
    if (-not $locked) { throw 'Another Unravis update action is running.' }
'@ + "`n" + ($body -join "`n") + "`n" + @'
    Write-Output 'UPDATE-OK'
} catch {
    Write-Output ('UPDATE-FAILED: ' + $_.Exception.Message)
    exit 1
} finally {
    if ($locked) { $mutex.ReleaseMutex() }
    $mutex.Dispose()
}
'@
    return (New-UpdatePowerShellCommand $source $Fn $Tag)
}

function New-UpdateStatusCommand($Config) {
    $statePath = $script:UpdateInstall + '\setup-state.json'
    foreach ($path in @($script:UpdateManifest, $statePath)) {
        $reason = Test-SaltReadCall 'file.read' @($path) $Config
        if ($reason) { throw $reason }
    }
    foreach ($path in @($script:UpdateInstall, $script:UpdateRoot)) {
        $reason = Test-ReadOnlyCommand "Get-ChildItem $path" $Config
        if ($reason) { throw $reason }
    }
    $paths = @(
        ('$manifestPath = ' + (ConvertTo-ShSingleQuoted $script:UpdateManifest))
        ('$statePath = ' + (ConvertTo-ShSingleQuoted $statePath))
        ('$install = ' + (ConvertTo-ShSingleQuoted $script:UpdateInstall))
        ('$updateRoot = ' + (ConvertTo-ShSingleQuoted $script:UpdateRoot))
    )
    $source = $script:UpdatePathChecks + "`n" + @'
function Get-RecordedVersion([string]$path) {
    $item = Get-PlainItem $path
    if ($item -and -not $item.PSIsContainer) {
        (Get-Content -LiteralPath $path -Raw | ConvertFrom-Json).version
    }
}
$old = @(
    if ((Get-PlainItem $install).PSIsContainer) {
        Get-ChildItem -LiteralPath $install -Force -Filter '*.old' | Select-Object -ExpandProperty Name
    }
)
[ordered]@{
    blackboxManifestVersion = Get-RecordedVersion $manifestPath
    appSetupStateVersion = Get-RecordedVersion $statePath
    updateDirectoryExists = [bool](Get-PlainItem $updateRoot).PSIsContainer
    appBackups = $old
} | ConvertTo-Json
'@
    return (New-UpdatePowerShellCommand (($paths -join "`n") + "`n" + $source))
}

# ---------------------------------------------------------------- Blackbox verbs (B6)
# Only these fixed verbs of `unravis-blackbox config ...` can be run on a minion. Reads work in readonly mode; the four
# changes go through the same WriteRequest / WriteApprove gate as a service restart. The recorder itself checks every change,
# restarts, waits 60 s for a healthy recorder and rolls back by itself; this tool only builds the exact command.
$script:BlackboxReads = @('blackbox.show', 'blackbox.history', 'blackbox.status', 'blackbox.sqlstatus')
# The SQL sampler service verbs take no arguments at all. install/enable only run the recorder's own install-sql / enable-sql;
# grant/revoke run the fixed texts below (owner-authorised C14 change, 2026-11-28; refused unless SQL_GRANT_ALLOWED is true).
# BL-811 adds two more: sqlfetchcert (the recorder's own read-only sql-fetch-cert, no arguments, no SQL_GRANT_ALLOWED needed) and
# sqlprobeset (one fixed key of the SQL reach: port, instance or certificate; goes through config set so history and rollback work).
# BL-808 adds sqlprofileset (the profile or queryText setting through config set).
# These SQL steps run on the one SQL server only and are judged from the output text (Get-SqlOutcome).
$script:SqlWrites = @('blackbox.installsql', 'blackbox.grantsql', 'blackbox.enablesql', 'blackbox.revokesql', 'blackbox.sqlfetchcert', 'blackbox.sqlprobeset', 'blackbox.sqlprofileset')
$script:SqlProbeWrites = @('blackbox.sqlprobeset')
$script:SqlFlagWrites = @('blackbox.grantsql', 'blackbox.revokesql')
$script:BlackboxWrites = @('blackbox.collector', 'blackbox.counter.add', 'blackbox.counter.remove', 'blackbox.rollback', 'blackbox.keep') + $script:SqlWrites
# Stricter than the recorder's own check: no & ^ " $ or * in a counter path, so no shell on the way can read it as more than text.
$script:BlackboxCounterRe = '^\\[A-Za-z0-9 .#_%/:-]+(\([A-Za-z0-9 .#_%/:-]+\))?\\[A-Za-z0-9 .#_%/:()-]+\z'
# The command starts with a variable, not '&': Salt reads a command-line value as YAML, and a leading & is a YAML anchor.
# ProgramW6432 is the 64-bit Program Files even for a 32-bit process; ProgramFiles is the fallback.
$script:BlackboxExe = '$pf=$env:ProgramW6432;if(!$pf){$pf=$env:ProgramFiles};$x=Join-Path $pf ''Unravis Blackbox\unravis-blackbox.exe''; & $x'

function Test-BlackboxWrite {
    # Returns $null when allowed, otherwise the reason it is refused. $WriteArgs: collector = on|off then optional every=<seconds>;
    # counter add/remove = nothing (the path is $Name); rollback = nothing.
    param([string]$Fn, [string]$Name, [string[]]$WriteArgs = @(), $Config)
    if ($null -eq $WriteArgs) { $WriteArgs = @() }
    if ($Config.Mode -ne 'write') { return 'REMOTE_MODE is readonly; set REMOTE_MODE=write in the settings file to request changes' }
    if ($script:BlackboxWrites -notcontains $Fn) { return "'$Fn' is not a Blackbox change this tool can make ($($script:BlackboxWrites -join ', '))" }
    if ($Fn -in $script:SqlProbeWrites) {
        # Name = the key (port | instance | certificate), one argument = the value. Nothing else can be said: no host, no path, no free text.
        if ($Name -cnotin 'port', 'instance', 'certificate') { return 'the key must be port, instance or certificate' }
        if ($WriteArgs.Count -ne 1) { return 'give exactly one value' }
        $v = $WriteArgs[0]
        switch ($Name) {
            'port' {
                if ($v -cne 'clear' -and ($v -cnotmatch '^[1-9][0-9]{0,4}\z' -or [int]$v -gt 65535)) { return 'port must be a whole number from 1 to 65535, or clear' }
            }
            'instance' {
                if ($v -cne 'clear') {
                    if ($v -cnotmatch '^[A-Za-z_][A-Za-z0-9_]{0,15}\z') { return 'instance must be a named instance such as SQL2022 (letters, digits and underscore, at most 16)' }
                    if ($v -ieq 'default' -or $v -ieq 'mssqlserver') { return 'instance must be a named instance, not the default one; use port for the default instance' }
                    if (-not (Test-YamlSafe $v)) { return 'instance could be read as YAML; rephrase it' }
                }
            }
            'certificate' {
                if ($v -cnotin 'fetched', 'off') { return 'certificate takes fetched (the file sql-fetch-cert wrote) or off' }
            }
        }
        return $null
    }
    if ($Fn -eq 'blackbox.sqlprofileset') {
        if ($Name -cnotin 'profile', 'queryText') { return 'the key must be profile or queryText' }
        if ($WriteArgs.Count -ne 1) { return 'give exactly one value' }
        switch ($Name) {
            'profile' {
                if ($WriteArgs[0] -cnotin 'standard', 'everything', 'deep') { return 'profile takes standard, everything or deep' }
            }
            'queryText' {
                if ($WriteArgs[0] -cnotin 'on', 'off') { return 'queryText takes on or off' }
            }
        }
        return $null
    }
    if ($Fn -in $script:SqlWrites) {
        if (-not [string]::IsNullOrEmpty($Name) -or $WriteArgs.Count -ne 0) { return "$Fn takes no name and no arguments" }
        if ($Fn -in $script:SqlFlagWrites -and -not ($null -ne $Config.PSObject.Properties['SqlGrantAllowed'] -and $Config.SqlGrantAllowed -eq $true)) {
            return 'the SQL grant and revoke are switched off: the owner must set SQL_GRANT_ALLOWED=true in the settings file (outside the repo) first'
        }
        return $null
    }
    switch ($Fn) {
        'blackbox.collector' {
            if ($Name -cnotmatch '^[a-z][a-z0-9._]{1,62}\z') { return 'collector id must be a plain id such as redis.info' }
            if ($WriteArgs.Count -lt 1 -or $WriteArgs.Count -gt 2) { return 'give on or off, and optionally every=<seconds>' }
            if ($WriteArgs[0] -cnotin 'on', 'off') { return 'the first argument must be on or off' }
            if ($WriteArgs.Count -eq 2) {
                if ($WriteArgs[1] -cnotmatch '^every=[0-9]{1,5}\z') { return 'the second argument must be every=<whole seconds>, for example every=60' }
                if ([int]$WriteArgs[1].Substring(6) -gt 86400) { return 'every must be 0 to 86400 seconds' }
            }
        }
        { $_ -in 'blackbox.counter.add', 'blackbox.counter.remove' } {
            if ($Name -notmatch $script:BlackboxCounterRe) { return 'counter path must look like \Object(instance)\Counter, with letters, digits, space and . # _ % / : - only' }
            if (([regex]::Matches($Name, '%')).Count -gt 1) { return 'counter path may hold only one percent sign' }
            if (-not (Test-YamlSafe $Name)) { return 'counter path could be read as YAML; rephrase it' }
            if ($WriteArgs.Count -ne 0) { return 'a counter change takes no extra arguments' }
        }
        'blackbox.keep' {
            # D8: how long the recorder keeps history. Name = days | maxGB, one value. Digits (and one point for maxGB) only.
            if ($Name -cnotin 'days', 'maxGB') { return 'the name must be days or maxGB' }
            if ($WriteArgs.Count -ne 1) { return 'give exactly one value' }
            $v = $WriteArgs[0]
            if ($Name -ceq 'days') {
                if ($v -cnotmatch '^[1-9][0-9]{0,2}\z' -or [int]$v -gt 365) { return 'days must be a whole number from 1 to 365' }
            } else {
                if ($v -cnotmatch '^(0|[1-9][0-9]{0,4})(\.[0-9]{1,3})?\z') { return 'maxGB must be a plain number such as 3 or 3.5 (digits and one point only)' }
                $gb = [double]::Parse($v, [Globalization.CultureInfo]::InvariantCulture)
                if ($gb -lt 0.1 -or $gb -gt 10000) { return 'maxGB must be from 0.1 to 10000' }
            }
        }
        'blackbox.rollback' {
            if ($Name -cne 'last') { return "rollback takes the name 'last' (it undoes the last change)" }
            if ($WriteArgs.Count -ne 0) { return 'rollback takes no extra arguments' }
        }
    }
    return $null
}

function New-BlackboxCommand {
    # Builds the PowerShell text Salt runs on the minion (cmd.run, shell=powershell). Every value was checked by
    # Test-BlackboxWrite / the read list first; each is also single-quoted here. Returns @{ Cmd; Kwargs; Text }.
    param([string]$Fn, [string]$Name, [string[]]$WriteArgs = @())
    $exe = $script:BlackboxExe
    switch ($Fn) {
        'blackbox.show' { $tail = 'config show --json' }
        'blackbox.history' { $tail = 'config history --json' }
        'blackbox.status' { $tail = 'status --json' }
        'blackbox.sqlstatus' { $tail = 'sql-status --json' }
        'blackbox.installsql' { $tail = 'install-sql --json' }
        'blackbox.enablesql' { $tail = 'enable-sql --json' }
        'blackbox.sqlfetchcert' { $tail = 'sql-fetch-cert --json' }
        'blackbox.sqlprobeset' {
            # Test-BlackboxWrite has already limited the key and the value to a fixed set; the value is quoted here as well.
            $key = switch ($Name) { 'port' { 'probe.port' } 'instance' { 'probe.instance' } 'certificate' { 'probe.serverCertificate' } default { throw "unknown SQL reach key '$Name'" } }
            $tail = "config set $key '$($WriteArgs[0])' --json"
        }
        'blackbox.sqlprofileset' {
            $key = switch -CaseSensitive ($Name) { 'profile' { 'sql.profile' } 'queryText' { 'sql.queryText' } default { throw "unknown SQL settings key '$Name'" } }
            $tail = "config set $key '$($WriteArgs[0])' --json"
        }
        { $_ -in $script:SqlFlagWrites } {
            # Not the recorder: a fixed SQL recipe over Windows authentication (no password anywhere).
            $mode = if ($Fn -eq 'blackbox.grantsql') { 'grant' } else { 'revoke' }
            $recipe = New-SqlGrantCommand $mode
            return @{ Cmd = $recipe.Cmd; Kwargs = $recipe.Kwargs; Text = "$Fn (fixed SQL $mode text, recipe sha256 $($recipe.Sha256))"; Sha256 = $recipe.Sha256; Sha256Full = $recipe.Sha256Full }
        }
        'blackbox.rollback' { $tail = 'config rollback --json' }
        'blackbox.collector' {
            $tail = "config set '$Name' $($WriteArgs[0])"
            if ($WriteArgs.Count -eq 2) { $tail += ' --every ' + $WriteArgs[1].Substring(6) }
            $tail += ' --json'
        }
        'blackbox.keep' {
            # Test-BlackboxWrite has already limited the name and the value; the value is quoted here as well.
            $key = switch -CaseSensitive ($Name) { 'days' { 'keep.days' } 'maxGB' { 'keep.maxGB' } default { throw "unknown keep name '$Name'" } }
            $tail = "config set $key '$($WriteArgs[0])' --json"
        }
        'blackbox.counter.add' { $tail = "config set counters.extra add '$Name' --json" }
        'blackbox.counter.remove' { $tail = "config set counters.extra remove '$Name' --json" }
        default { throw "unknown Blackbox verb '$Fn'" }
    }
    # The exit code is passed on, so Salt (with --retcode-passthrough) and the caller see a refused or rolled-back change as a failure.
    $cmd = "$exe $tail; exit `$LASTEXITCODE"
    return @{ Cmd = $cmd; Kwargs = @('shell=powershell'); Text = "unravis-blackbox $tail" }
}

# ---------------------------------------------------------------- SQL grant / revoke (owner-authorised C14 change)
# The text below is a SNAPSHOT of what `unravis-blackbox` prints today (cmd/unravis-blackbox/grant.go, grantScript and
# revokeScript, without the comments); Test-RemoteSalt.ps1 compares the two so they cannot drift apart. Fixed text only: nothing
# a caller types ever reaches SQL. The 2022 form is for SQL Server 2022 and newer (major version 16 or more); older servers
# have no VIEW SERVER PERFORMANCE STATE and use VIEW SERVER STATE.
$script:SqlLogin = 'NT SERVICE\UnravisBlackboxSql'
$script:SqlGrant2022 = @(
    'CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;',
    'GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\UnravisBlackboxSql];',
    'GRANT VIEW ANY DATABASE TO [NT SERVICE\UnravisBlackboxSql];')
$script:SqlGrant2019 = @($script:SqlGrant2022 | ForEach-Object { $_.Replace('VIEW SERVER PERFORMANCE STATE', 'VIEW SERVER STATE') })
$script:SqlRevoke2022 = @(
    'REVOKE VIEW ANY DATABASE FROM [NT SERVICE\UnravisBlackboxSql];',
    'REVOKE VIEW SERVER PERFORMANCE STATE FROM [NT SERVICE\UnravisBlackboxSql];',
    'DROP LOGIN [NT SERVICE\UnravisBlackboxSql];')
$script:SqlRevoke2019 = @($script:SqlRevoke2022 | ForEach-Object { $_.Replace('VIEW SERVER PERFORMANCE STATE', 'VIEW SERVER STATE') })
# What the login must hold after the grant, EXACTLY: right:state pairs from sys.server_permissions (G = granted, W = granted with
# grant option, D = denied). CONNECT SQL is the one SQL Server gives every new login. No server role membership at all.
$script:SqlRights2022 = @('CONNECT SQL:G', 'VIEW ANY DATABASE:G', 'VIEW SERVER PERFORMANCE STATE:G')
$script:SqlRights2019 = @($script:SqlRights2022 | ForEach-Object { $_.Replace('VIEW SERVER PERFORMANCE STATE', 'VIEW SERVER STATE') })

function Get-SqlRecipeSource {
    # The PowerShell text (Windows PowerShell 5.1 on the minion) for the grant or the revoke. Built only from the constants above.
    # Connects to the default local instance, the same "(local)" the sampler uses, with Windows authentication of the minion's own
    # account. The only SQL it sends is the fixed statements, and two read-only checks (the version, and who holds what).
    param([Parameter(Mandatory)][ValidateSet('grant', 'revoke')][string]$Mode)
    $q = { param($list) '@(' + (($list | ForEach-Object { '"' + $_ + '"' }) -join ',') + ')' }
    $login = $script:SqlLogin
    $head = @(
        '$ErrorActionPreference=''Stop'''
        '$who=[Security.Principal.WindowsIdentity]::GetCurrent().Name'
        'try{'
        '$cn=New-Object System.Data.SqlClient.SqlConnection ''Server=(local);Database=master;Integrated Security=SSPI;Connect Timeout=15'''
        'function Q([string]$s){$c=$cn.CreateCommand();$c.CommandText=$s;$c.CommandTimeout=30;$c}'
    )
    if ($Mode -eq 'revoke') {
        $head += '$sv=Get-Service -Name UnravisBlackboxSql -ErrorAction SilentlyContinue'
        $head += 'if($sv -and $sv.Status -ne ''Stopped''){throw ''The UnravisBlackboxSql service is not stopped. Stop it first (service.stop UnravisBlackboxSql), then revoke.''}'
    }
    $body = @(
        '$cn.Open()'
        '$v=[int](Q "SELECT CONVERT(int,SERVERPROPERTY(''ProductMajorVersion''))").ExecuteScalar()'
        ('$have=[int](Q "SELECT COUNT(*) FROM sys.server_principals WHERE name=N''' + $login + '''").ExecuteScalar()')
    )
    if ($Mode -eq 'grant') {
        $body += ('if($v -ge 16){$st=' + (& $q $script:SqlGrant2022) + '}else{$st=' + (& $q $script:SqlGrant2019) + '}')
        $body += 'foreach($s in $st){if($s.StartsWith(''CREATE LOGIN'') -and $have -gt 0){continue};[void](Q $s).ExecuteNonQuery()}'
        # Read back what the login holds and refuse anything but the exact allowed set: no extra right, no 'W' (grant option), no
        # denied right, no missing right, and no server role at all. The statements above have already run; a failure here is
        # reported as GRANT-FAILED with the surprise, and the owner decides (revokesql rolls it back).
        $body += ('$rd=(Q "SELECT p.permission_name,p.state FROM sys.server_permissions p JOIN sys.server_principals s ON s.principal_id=p.grantee_principal_id WHERE s.name=N''' + $login + '''").ExecuteReader()')
        $body += '$got=@();while($rd.Read()){$got+=($rd.GetString(0)+'':''+$rd.GetString(1).Trim())};$rd.Close();$got=@($got|Sort-Object -Unique)'
        $body += ('$rd=(Q "SELECT r.name FROM sys.server_role_members m JOIN sys.server_principals s ON s.principal_id=m.member_principal_id JOIN sys.server_principals r ON r.principal_id=m.role_principal_id WHERE s.name=N''' + $login + '''").ExecuteReader()')
        $body += '$roles=@();while($rd.Read()){$roles+=$rd.GetString(0)};$rd.Close()'
        $body += ('if($v -ge 16){$want=' + (& $q $script:SqlRights2022) + '}else{$want=' + (& $q $script:SqlRights2019) + '}')
        $body += '$extra=@($got|Where-Object{$want -notcontains $_});$miss=@($want|Where-Object{$got -notcontains $_})'
        $body += 'if($extra.Count -gt 0 -or $miss.Count -gt 0 -or $roles.Count -gt 0){throw (''unexpected rights: extra=[{0}] missing=[{1}] roles=[{2}]'' -f ($extra -join '', ''),($miss -join '', ''),($roles -join '', ''))}'
        $body += '''GRANT-OK as={0} major={1} rights={2}'' -f $who,$v,($got -join '','')'
    } else {
        $body += ('if($have -gt 0){if($v -ge 16){$st=' + (& $q $script:SqlRevoke2022) + '}else{$st=' + (& $q $script:SqlRevoke2019) + '};foreach($s in $st){[void](Q $s).ExecuteNonQuery()}}')
        $body += '''REVOKE-OK as={0} major={1} login-was-present={2}'' -f $who,$v,($have -gt 0)'
    }
    $tail = @(
        '$cn.Close()'
        '}catch{''{0}-FAILED as={1}: {2}'' -f ''' + $Mode.ToUpperInvariant() + ''',$who,$_.Exception.Message;exit 1}'
    )
    return (($head + $body + $tail) -join "`n")
}

function New-SqlGrantCommand {
    # The one Salt command for a grant or revoke: the recipe above, base64 inside the same loader the update recipes use.
    param([Parameter(Mandatory)][ValidateSet('grant', 'revoke')][string]$Mode)
    $src = Get-SqlRecipeSource $Mode
    $rec = New-UpdatePowerShellCommand $src
    $wrapped = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($rec.Cmd)).Length + 80
    if ($wrapped -gt $script:UpdateSingleCallLimit) { throw 'the SQL recipe is longer than one Salt call allows' }
    $sha = [System.Security.Cryptography.SHA256]::Create()
    $hex = -join ($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($src)) | ForEach-Object { $_.ToString('x2') })
    return @{ Cmd = $rec.Cmd; Kwargs = $rec.Kwargs; Source = $src; Sha256 = $hex.Substring(0, 16); Sha256Full = $hex }
}

function Get-SqlOutcome {
    # Decides from the OUTPUT TEXT alone whether a SQL step worked (this master refuses --retcode-passthrough, so no exit code is
    # available). Fails closed: only a recognised success shape is 'ok'. Returns @{ Outcome = ok|failed|unrecognised; Rights; Detail }.
    #   grantsql  -> a line 'GRANT-OK as=.. major=.. rights=..'        revokesql -> a line 'REVOKE-OK as=..'
    #   installsql -> the recorder's JSON line with ok=true, service=UnravisBlackboxSql, started=false
    #   enablesql  -> the same with started=true
    # Any '-FAILED' text, or a recorder line with ok=false, is 'failed'.
    param([string]$Fn, [string]$Out)
    $res = @{ Outcome = 'unrecognised'; Rights = ''; Detail = '' }
    $text = [string]$Out
    try {
        $o = $text | ConvertFrom-Json -ErrorAction Stop
        if ($o -is [pscustomobject]) {
            $vals = @($o.PSObject.Properties | ForEach-Object { $_.Value })
            if ($vals.Count -ne 1 -or $vals[0] -isnot [string]) { $res.Detail = 'the master did not return the minion text'; return $res }
            $text = $vals[0]
        }
    } catch { $text = [string]$Out }
    $cut = { param($t) $t = ([string]$t).Trim(); if ($t.Length -gt 300) { $t.Substring(0, 300) } else { $t } }
    $lines = @($text -split "\r?\n" | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
    $bad = @($lines | Where-Object { $_ -match '-FAILED' })
    if ($bad.Count -gt 0) { $res.Outcome = 'failed'; $res.Detail = & $cut $bad[0]; return $res }
    switch ($Fn) {
        'blackbox.grantsql' {
            $ok = @($lines | Where-Object { $_ -match '^GRANT-OK as=' })
            if ($ok.Count -eq 1 -and @($lines | Where-Object { $_ -match '^REVOKE-OK' }).Count -eq 0) {
                $res.Outcome = 'ok'; $res.Rights = & $cut $ok[0]
            }
        }
        'blackbox.revokesql' {
            $ok = @($lines | Where-Object { $_ -match '^REVOKE-OK as=' })
            if ($ok.Count -eq 1 -and @($lines | Where-Object { $_ -match '^GRANT-OK' }).Count -eq 0) {
                $res.Outcome = 'ok'; $res.Rights = & $cut $ok[0]
            }
        }
        { $_ -in 'blackbox.installsql', 'blackbox.enablesql' } {
            $started = ($Fn -eq 'blackbox.enablesql')
            $oks = 0
            foreach ($l in @($lines | Where-Object { $_.StartsWith('{') })) {
                $j = $null
                try { $j = $l | ConvertFrom-Json -ErrorAction Stop } catch { continue }
                if ($j -isnot [pscustomobject] -or $null -eq $j.PSObject.Properties['ok']) { continue }
                if ($j.ok -eq $false) {
                    $why = if ($null -ne $j.PSObject.Properties['reason']) { [string]$j.reason } else { '' }
                    $res.Outcome = 'failed'; $res.Detail = & $cut ("recorder refused: reason=$why"); return $res
                }
                if ($j.ok -eq $true -and $null -ne $j.PSObject.Properties['service'] -and $j.service -ceq 'UnravisBlackboxSql' -and $null -ne $j.PSObject.Properties['started'] -and $j.started -eq $started) { $oks++ }
            }
            if ($oks -eq 1) { $res.Outcome = 'ok' }
        }
        'blackbox.sqlfetchcert' {
            # The recorder's JSON line: ok=true, saved=true, file=server.der and a 64-hex sha256. Rights carries the fingerprint, the
            # subject and the expiry so the approver can compare them with the SQL Server before pinning.
            $oks = 0
            foreach ($l in @($lines | Where-Object { $_.StartsWith('{') })) {
                $j = $null
                try { $j = $l | ConvertFrom-Json -ErrorAction Stop } catch { continue }
                if ($j -isnot [pscustomobject] -or $null -eq $j.PSObject.Properties['ok']) { continue }
                if ($j.ok -eq $false) {
                    $why = if ($null -ne $j.PSObject.Properties['reason'] -and [string]$j.reason -cmatch '^[a-z][a-z0-9-]{0,39}\z') { [string]$j.reason } else { 'other' }
                    $res.Outcome = 'failed'; $res.Detail = & $cut ("recorder refused: reason=$why"); return $res
                }
                if ($j.ok -eq $true -and $null -ne $j.PSObject.Properties['saved'] -and $j.saved -eq $true -and $null -ne $j.PSObject.Properties['file'] -and $j.file -ceq 'server.der' -and
                    $null -ne $j.PSObject.Properties['sha256'] -and [string]$j.sha256 -cmatch '^[0-9a-f]{64}\z') {
                    $oks++
                    $subject = if ($null -ne $j.PSObject.Properties['subject']) { ([string]$j.subject -replace '[^\x20-\x7E]', '?') } else { '' }
                    # PowerShell 7 turns a date string into a DateTime, so read the expiry from the line itself.
                    $until = [regex]::Match($l, '"notAfter"\s*:\s*"([0-9TZ:.+-]{1,40})"').Groups[1].Value
                    $expired = if ($null -ne $j.PSObject.Properties['expired'] -and $j.expired -eq $true) { ' EXPIRED' } else { '' }
                    $res.Rights = & $cut ("sha256=$($j.sha256) subject=$subject notAfter=$until$expired")
                }
            }
            if ($oks -ne 1) { $res.Rights = '' }
            if ($oks -eq 1) { $res.Outcome = 'ok' }
        }
        { $_ -in $script:SqlProbeWrites -or $_ -eq 'blackbox.sqlprofileset' } {
            # config set --json reports ok=true with a change object and restart status for both services.
            $oks = 0
            foreach ($l in @($lines | Where-Object { $_.StartsWith('{') })) {
                $j = $null
                try { $j = $l | ConvertFrom-Json -ErrorAction Stop } catch { continue }
                if ($j -isnot [pscustomobject] -or $null -eq $j.PSObject.Properties['ok']) { continue }
                if ($j.ok -eq $false) {
                    $why = if ($null -ne $j.PSObject.Properties['reason'] -and [string]$j.reason -cmatch '^[a-z][a-z0-9-]{0,39}\z') { [string]$j.reason } else { 'other' }
                    $res.Outcome = 'failed'; $res.Detail = & $cut ("recorder refused: reason=$why"); return $res
                }
                if ($j.ok -eq $true -and $null -ne $j.PSObject.Properties['change'] -and $null -ne $j.PSObject.Properties['restarted']) {
                    $oks++
                    $saved = if ($Fn -in $script:SqlProbeWrites) { 'probe change saved' } else { 'SQL setting saved' }
                    $sqlR = if ($null -ne $j.PSObject.Properties['sqlRestarted'] -and $j.sqlRestarted -eq $true) { 'SQL service restarted' }
                    elseif ($Fn -eq 'blackbox.sqlprofileset') { 'SQL service not restarted. Use blackbox.enablesql to apply the setting.' }
                    else { 'SQL service not restarted' }
                    $res.Rights = & $cut ("$saved; recorder restarted=$($j.restarted); $sqlR")
                }
            }
            if ($oks -ne 1) { $res.Rights = '' }
            if ($oks -eq 1) { $res.Outcome = 'ok' }
        }
    }
    if ($res.Outcome -eq 'unrecognised') { $res.Detail = 'no recognisable success line in the output' }
    return $res
}

function Get-WriteHash {
    # The 12-character code of a change request. A request with no extra arguments keeps the older text, so a service request
    # made before this version still verifies.
    # A SQL grant or revoke also binds the SHA-256 of the exact recipe the request was made for, so the approval is for that text.
    param([string]$Target, [string]$Fn, [string]$Name, [string]$WriteArgsText, [string]$Created, [string]$RecipeSha = '')
    $text = if ($WriteArgsText) { "$Target|$Fn|$Name|$WriteArgsText|$Created" } else { "$Target|$Fn|$Name|$Created" }
    if ($RecipeSha) { $text += "|recipe:$RecipeSha" }
    $sha = [System.Security.Cryptography.SHA256]::Create()
    return -join ($sha.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($text)) | Select-Object -First 6 | ForEach-Object { $_.ToString('x2') })
}

# ---------------------------------------------------------------- pulling a bundle (B6)
function Test-PullPath {
    # A bundle (.zip) or its manifest inside a snapshots folder that REMOTE_LOG_PATHS allows. Nothing else can be pulled.
    param([string]$Path, $Config)
    if (-not (Test-PathAllowed $Path $Config.LogPaths)) { return "path '$Path' is outside REMOTE_LOG_PATHS (or REMOTE_LOG_PATHS is empty)" }
    if ($Path -match '[*?]') { return 'wildcards are not allowed when pulling' }
    if ($Path -notmatch '^[A-Za-z]:') { return 'pulling is for Windows minions (a full drive-letter path)' }
    if ($Path -notmatch '(?i)\\snapshots\\[A-Za-z0-9][A-Za-z0-9._\-]{0,63}\.(zip|manifest\.json)\z') { return 'only a bundle (.zip) or its .manifest.json directly inside a snapshots folder can be pulled' }
    if ($Path -match '(?i)\\snapshots\\(con|prn|aux|nul|com[0-9]|lpt[0-9])\.') { return 'that is a Windows device name, not a file' }
    # The snapshots folder must sit directly in a folder REMOTE_LOG_PATHS names, not somewhere below it.
    $parent = $Path.Substring(0, $Path.ToLowerInvariant().LastIndexOf('\snapshots\')).TrimEnd('\')
    if (@($Config.LogPaths | Where-Object { $_.TrimEnd('\', '/') -ieq $parent }).Count -eq 0) { return 'the snapshots folder must be directly inside a folder named in REMOTE_LOG_PATHS' }
    if (-not (Test-YamlSafe $Path)) { return 'path could be read as YAML; rephrase it' }
    return $null
}

function New-PullChunkCommand {
    # PowerShell text for the minion that prints one line "size|sha256|offset|base64" for one chunk. The first chunk also
    # carries the SHA-256 of the whole file (Get-FileHash reads the file once); later chunks print '-'. It refuses a link
    # (junction or symbolic link) in the file or any parent folder, because the minion runs it as SYSTEM.
    param([string]$Path, [long]$Offset, [int]$ChunkBytes, [bool]$WithHash)
    $hash = if ($WithHash) { "(Get-FileHash -LiteralPath '__P__' -Algorithm SHA256).Hash" } else { "'-'" }
    $t = '$ProgressPreference=''SilentlyContinue'';$q=''__P__'';while($q){if((Get-Item -LiteralPath $q -Force).Attributes -band ''ReparsePoint''){throw ''link''};$q=Split-Path $q};' +
        '$f=[IO.File]::Open(''__P__'',''Open'',''Read'',''ReadWrite'');try{$n=$f.Length;[void]$f.Seek(__O__,''Begin'');$b=New-Object byte[] __C__;$r=$f.Read($b,0,__C__);' +
        '(''{0}|{1}|{2}|{3}'' -f $n,__H__,__O__,[Convert]::ToBase64String($b,0,$r))}finally{$f.Dispose()}'
    return $t.Replace('__H__', $hash).Replace('__P__', $Path).Replace('__O__', [string]$Offset).Replace('__C__', [string]$ChunkBytes)
}

function ConvertFrom-PullPiece {
    # Reads the one data line of a piece. Anything else in the minion's answer (progress text, a warning) before it is ignored;
    # a line that is not exactly size|sha256-or-dash|offset|base64 is refused. The first piece must carry a real SHA-256.
    param([string]$Text, [long]$ExpectOffset, [bool]$First)
    $m = [regex]::Match([string]$Text, '(?m)^([0-9]{1,15})\|([0-9A-Fa-f]{64}|-)\|([0-9]{1,15})\|([A-Za-z0-9+/]*={0,2})\s*\z')
    if (-not $m.Success) { throw 'the minion did not answer in the expected shape' }
    if ([long]$m.Groups[3].Value -ne $ExpectOffset) { throw 'the minion answered for a different offset' }
    if ($First -and $m.Groups[2].Value -eq '-') { throw 'the first piece has no SHA-256 (could the minion not hash the file?)' }
    try { $bytes = [Convert]::FromBase64String($m.Groups[4].Value) } catch { throw 'a piece is not valid base64' }
    return @{ Size = [long]$m.Groups[1].Value; Hash = $m.Groups[2].Value.ToLowerInvariant(); Offset = $ExpectOffset; Data = $bytes }
}

function Test-SaltRunCall {
    param([string]$Fn)
    if ($script:RunFns -notcontains $Fn) { return "'$Fn' is not on the read-only salt-run list ($($script:RunFns -join ', '))" }
    return $null
}

# ---------------------------------------------------------------- building the remote command (one string, every word quoted)
function New-SaltRemoteCommand {
    # $Tool = salt | salt-run | salt-key. $Words are already validated; each is single-quoted for the master's shell.
    param([string]$Tool, [string[]]$Words, $Config, [int]$TimeoutSec = 30, [switch]$Retcode)
    $parts = New-Object System.Collections.Generic.List[string]
    if ($Config.UseSudo) { $parts.Add('sudo'); $parts.Add('-n') }
    $parts.Add($Tool)
    $parts.Add('--out=json'); $parts.Add('--no-color')
    if ($Tool -eq 'salt') { $parts.Add('--static') }
    if ($Tool -eq 'salt') { $parts.Add('-t'); $parts.Add([string]$TimeoutSec) }
    if ($Retcode) { $parts.Add('--retcode-passthrough') }   # the master exits non-zero when the command on the minion fails
    foreach ($x in $Words) { $parts.Add((ConvertTo-ShSingleQuoted $x)) }
    return ($parts -join ' ')
}

function New-ReadRecipe {
    # Builds the cmd.run string for a log recipe. Returns @{ Cmd; Shell; Kwargs } or throws on bad input. Os = windows | linux.
    param([string]$Recipe, [string]$Os, [string]$Path, [int]$Lines = 200, [string]$Pattern, [string]$LogName, $Config)
    if ($Lines -lt 1 -or $Lines -gt 5000) { throw 'Lines must be 1 to 5000.' }
    if ($Recipe -in 'LogTail', 'LogGrep', 'LogList') {
        if (-not (Test-PathAllowed $Path $Config.LogPaths)) { throw "path '$Path' is outside REMOTE_LOG_PATHS (or REMOTE_LOG_PATHS is empty)" }
        if (-not (Test-YamlSafe $Path)) { throw 'path could be read as YAML; rephrase it' }
    }
    $isWin = ($Os -eq 'windows')
    switch ($Recipe) {
        'LogTail' {
            if ($Path -match '[*?]') { throw 'wildcards are not allowed in LogTail; list the folder first' }
            if ($isWin) { return @{ Cmd = "Get-Content -LiteralPath '$Path' -Tail $Lines"; Kwargs = @('shell=powershell') } }
            return @{ Cmd = "tail -n $Lines '$Path'"; Kwargs = @('python_shell=False') }
        }
        'LogGrep' {
            if ($Path -match '[*?]') { throw 'wildcards are not allowed in LogGrep; list the folder first' }
            if (-not (Test-SafePattern $Pattern)) { throw 'pattern may only use letters, digits, space and . : \ / - = , @ [ ] * + ? (no ": " and no " #")' }
            if ($isWin) { return @{ Cmd = "Select-String -LiteralPath '$Path' -Pattern '$Pattern'"; Kwargs = @('shell=powershell'); LastLines = $Lines } }
            return @{ Cmd = "grep -n -i -m $Lines -e '$Pattern' '$Path'"; Kwargs = @('python_shell=False') }
        }
        'LogList' {
            if ($isWin) { return @{ Cmd = "Get-ChildItem -LiteralPath '$Path'"; Kwargs = @('shell=powershell') } }
            return @{ Cmd = "ls -la '$Path'"; Kwargs = @('python_shell=False') }
        }
        'EventLog' {
            if ($Os -ne 'windows') { throw 'EventLog is for Windows minions; use LogTail on Linux' }
            if ($LogName -notmatch '^[A-Za-z0-9][A-Za-z0-9 _.\-]{0,99}\z') { throw 'LogName must be a plain event log name such as Application or System' }
            if (-not (Test-YamlSafe $LogName)) { throw 'LogName could be read as YAML' }
            if ($Lines -gt 500) { throw 'EventLog Lines must be 1 to 500' }
            return @{ Cmd = "Get-WinEvent -LogName '$LogName' -MaxEvents $Lines | Select-Object TimeCreated,Id,LevelDisplayName,ProviderName,Message | Format-List | Out-String -Width 4096"; Kwargs = @('shell=powershell') }
        }
    }
    throw "unknown recipe '$Recipe'"
}

# ---------------------------------------------------------------- running ssh
function ConvertTo-WinArg {
    # Quotes one argument for a Windows command line (CommandLineToArgvW rules).
    param([string]$Arg)
    if ($Arg -ne '' -and $Arg -notmatch '[\s"]') { return $Arg }
    $sb = New-Object System.Text.StringBuilder
    [void]$sb.Append('"')
    $bs = 0
    foreach ($c in $Arg.ToCharArray()) {
        if ($c -eq '\') { $bs++; continue }
        if ($c -eq '"') { [void]$sb.Append('\', $bs * 2 + 1); [void]$sb.Append('"'); $bs = 0; continue }
        if ($bs -gt 0) { [void]$sb.Append('\', $bs); $bs = 0 }
        [void]$sb.Append($c)
    }
    if ($bs -gt 0) { [void]$sb.Append('\', $bs * 2) }
    [void]$sb.Append('"')
    return $sb.ToString()
}

function Get-KnownHostsPath { return (Join-Path (Get-RemoteHome) 'known_hosts') }

function New-SshArgs {
    # The full ssh argument list. Never contains a secret. -F NUL ignores the user's own ~/.ssh/config.
    param($Config, [string]$RemoteCommand)
    $kh = (Get-KnownHostsPath).Replace('\', '/')
    if ($kh -match '\s') { $kh = '"' + $kh + '"' }   # ssh splits this option on spaces unless it is quoted
    $a = New-Object System.Collections.Generic.List[string]
    $a.Add('-F'); $a.Add('NUL'); $a.Add('-T')
    foreach ($o in @('StrictHostKeyChecking=yes', "UserKnownHostsFile=$kh", 'GlobalKnownHostsFile=NUL', 'ConnectTimeout=15', 'ServerAliveInterval=15', 'ServerAliveCountMax=3',
            'ForwardAgent=no', 'ForwardX11=no', 'ClearAllForwardings=yes', 'PermitLocalCommand=no', 'LogLevel=ERROR', 'NumberOfPasswordPrompts=1')) { $a.Add('-o'); $a.Add($o) }
    if ($Config.KeyPath) {
        foreach ($o in @('BatchMode=yes', 'IdentitiesOnly=yes', 'PasswordAuthentication=no', 'KbdInteractiveAuthentication=no')) { $a.Add('-o'); $a.Add($o) }
        $a.Add('-i'); $a.Add($Config.KeyPath)
    } else {
        foreach ($o in @('PreferredAuthentications=password', 'KbdInteractiveAuthentication=no', 'PubkeyAuthentication=no')) { $a.Add('-o'); $a.Add($o) }
    }
    $a.Add('-p'); $a.Add([string]$Config.Port)
    $a.Add('-l'); $a.Add($Config.User)
    $a.Add('--'); $a.Add($Config.Host)
    if ($RemoteCommand) { $a.Add($RemoteCommand) }
    return , $a.ToArray()
}

function Invoke-Process {
    # Runs an exe with captured output, a timeout and optional extra environment. Returns @{ Exit; Out; Err; TimedOut }.
    param([string]$File, [string[]]$Arguments, [hashtable]$ExtraEnv = @{}, [int]$TimeoutSec = 60, [string]$StdIn = $null, [int]$MaxBytes = 4194304)
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $File
    $psi.Arguments = (($Arguments | ForEach-Object { ConvertTo-WinArg $_ }) -join ' ')
    $psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true; $psi.RedirectStandardInput = $true
    $psi.StandardOutputEncoding = [System.Text.Encoding]::UTF8; $psi.StandardErrorEncoding = [System.Text.Encoding]::UTF8
    foreach ($k in $ExtraEnv.Keys) { $psi.EnvironmentVariables[$k] = [string]$ExtraEnv[$k] }
    $p = New-Object System.Diagnostics.Process
    $p.StartInfo = $psi
    [void]$p.Start()
    $outTask = $p.StandardOutput.ReadToEndAsync(); $errTask = $p.StandardError.ReadToEndAsync()
    if ($null -ne $StdIn) { $p.StandardInput.Write($StdIn) }
    $p.StandardInput.Close()
    $timedOut = $false
    if (-not $p.WaitForExit($TimeoutSec * 1000)) {
        $timedOut = $true
        # Kill the whole tree (ssh starts the askpass helper); a grandchild holding the pipe would otherwise stall the read.
        try { & (Join-Path $env:SystemRoot 'System32\taskkill.exe') /T /F /PID $p.Id 2>&1 | Out-Null } catch {}
        try { $p.Kill() } catch {}
    }
    else { $p.WaitForExit() }
    $out = ''; $err = ''
    if ($outTask.Wait(3000)) { $out = $outTask.Result }
    if ($errTask.Wait(3000)) { $err = $errTask.Result }
    if ($out.Length -gt $MaxBytes) { $out = $out.Substring(0, $MaxBytes) + "`n[output cut at $MaxBytes characters]" }
    $code = if ($timedOut) { -1 } else { $p.ExitCode }
    $p.Dispose()
    return @{ Exit = $code; Out = $out; Err = $err; TimedOut = $timedOut }
}

function Invoke-RemoteSsh {
    # Runs one remote command over ssh. Password sign-in goes through SSH_ASKPASS with the password in the child's
    # environment only, never on a command line. Output and errors are scrubbed of the password before they return.
    param($Config, [string]$RemoteCommand, [int]$TimeoutSec = 60, [string]$SshExe = (Join-Path $env:SystemRoot 'System32\OpenSSH\ssh.exe'))
    $args1 = New-SshArgs $Config $RemoteCommand
    $env1 = @{}
    if ($Config.Password) {
        $env1['SSH_ASKPASS'] = (Join-Path $PSScriptRoot 'askpass.cmd')
        $env1['SSH_ASKPASS_REQUIRE'] = 'force'
        $env1['DISPLAY'] = 'unravis:0'
        $env1['UNRAVIS_SSH_PW'] = $Config.Password
    }
    $secrets = @($Config.Password) | Where-Object { $_ }
    $r = Invoke-Process -File $SshExe -Arguments $args1 -ExtraEnv $env1 -TimeoutSec $TimeoutSec
    $r.Out = Protect-Text $r.Out $secrets -ExactOnly   # the generic password= pattern runs later, on parsed text (it would corrupt JSON)
    $r.Err = Protect-Text $r.Err $secrets
    return $r
}

function Get-ServerHostKeys {
    # Reads the server's host key WITHOUT logging in. ssh-keyscan from Win32-OpenSSH 9.5 fails against servers that offer only newer
    # key exchanges (choose_kex: unsupported KEX method), so ask ssh itself, authentication switched off, into a throwaway file that is
    # deleted straight away. The key is only ever trusted by TrustHost, after it matches the fingerprint the owner pinned.
    param($Config)
    $tmp = Join-Path ([System.IO.Path]::GetTempPath()) ('ur-hostkey-' + [guid]::NewGuid().ToString('N') + '.tmp')
    try {
        $a = @('-F', 'NUL', '-T', '-o', 'BatchMode=yes', '-o', 'PreferredAuthentications=none', '-o', 'StrictHostKeyChecking=no',
            ('-oUserKnownHostsFile=' + $(if ($tmp -match '\s') { '"' + $tmp.Replace('\', '/') + '"' } else { $tmp.Replace('\', '/') })), '-o', 'GlobalKnownHostsFile=NUL', '-o', 'ConnectTimeout=15',
            '-o', 'ForwardAgent=no', '-o', 'ClearAllForwardings=yes', '-o', 'KexAlgorithms=curve25519-sha256',
            '-p', [string]$Config.Port, '-l', $Config.User, '--', $Config.Host, 'exit')
        $null = Invoke-Process -File (Join-Path $env:SystemRoot 'System32\OpenSSH\ssh.exe') -Arguments $a -TimeoutSec 30
        if (-not (Test-Path -LiteralPath $tmp)) { throw "Could not read the server's host key (no reply from $($Config.Host):$($Config.Port))." }
        $keys = @(Get-Content -LiteralPath $tmp | Where-Object { $_ -and -not $_.StartsWith('#') })
        if ($keys.Count -eq 0) { throw "Could not read the server's host key." }
        return ,$keys
    }
    finally { Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue }
}
