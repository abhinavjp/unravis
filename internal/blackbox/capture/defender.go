package capture

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Defender service states, as DefenderRunner.Service reports them.
const (
	ServiceRunning = "running"
	ServiceStopped = "stopped"
	ServiceAbsent  = "absent"
)

// DefenderScanCap is the most scans the report is asked to list; scan type totals are added up from that list. DefenderScript carries
// the same number (a test holds them together).
const DefenderScanCap = 20000

// DefenderScript is the whole PowerShell text of a Defender capture. It is a constant: the only two values that vary, the number of
// seconds and the folder of the temporary recording, reach it through environment variables that this program sets (an integer it
// clamped and a folder it created), never through the command line and never from a person's text.
//
// It uses the two documented cmdlets of the Defender module, New-MpPerformanceRecording and Get-MpPerformanceReport, and prints one
// JSON object. File paths stay inside PowerShell: a process is reduced to its file name and scans are added up by scan type before
// anything is printed. Durations are printed only when PowerShell holds them as a TimeSpan, whose unit is certain.
const DefenderScript = `$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$seconds = [int]$env:UNRAVIS_CAPTURE_SECONDS
$etl = Join-Path $env:UNRAVIS_CAPTURE_DIR 'defender.etl'
function Ms($v) { if ($v -is [timespan]) { [math]::Round($v.TotalMilliseconds, 3) } else { $null } }
$out = @{ stage = 'status'; cap = 20000 }
try {
  $s = Get-MpComputerStatus
  $out.runningMode = [string]$s.AMRunningMode
  $out.serviceEnabled = [bool]$s.AMServiceEnabled
  $out.antivirusEnabled = [bool]$s.AntivirusEnabled
  $out.realTimeEnabled = [bool]$s.RealTimeProtectionEnabled
  if ($out.serviceEnabled -and $out.antivirusEnabled) {
    $out.stage = 'record'
    New-MpPerformanceRecording -RecordTo $etl -Seconds $seconds | Out-Null
    $out.stage = 'report'
    $r = Get-MpPerformanceReport -Path $etl -TopProcesses 50 -TopExtensions 50 -TopScans $out.cap
    $out.processes = @($r.TopProcesses | Where-Object { $null -ne $_ } | ForEach-Object { @{ name = [IO.Path]::GetFileName([string]$_.ProcessPath); count = [long]$_.Count; totalMs = Ms $_.TotalDuration } })
    $out.extensions = @($r.TopExtensions | Where-Object { $null -ne $_ } | ForEach-Object { @{ name = [string]$_.Extension; count = [long]$_.Count; totalMs = Ms $_.TotalDuration } })
    $scans = @($r.TopScans | Where-Object { $null -ne $_ })
    $out.scans = $scans.Count
    $out.scanTypes = @($scans | Where-Object { $null -ne $_ } | Group-Object { [string]$_.ScanType } | ForEach-Object {
      $ms = $null
      if ($_.Group[0].Duration -is [timespan]) { $ms = [math]::Round(($_.Group | ForEach-Object { $_.Duration.TotalMilliseconds } | Measure-Object -Sum).Sum, 3) }
      @{ name = [string]$_.Name; count = [long]$_.Count; totalMs = $ms } })
    $out.stage = 'done'
  }
} catch {
  $out.failed = $true
  $out.errorId = [string]$_.FullyQualifiedErrorId
} finally {
  Remove-Item -LiteralPath $etl -Force -ErrorAction SilentlyContinue
}
$out | ConvertTo-Json -Depth 4 -Compress
`

// DefenderRunner is the Windows side of a Defender capture.
type DefenderRunner interface {
	// Service reads the state of the WinDefend service from the service manager. It starts no process.
	Service() (string, error)
	// Record runs DefenderScript and returns what it printed. Only called for a running service.
	Record(ctx context.Context, seconds int) ([]byte, error)
}

type defenderOut struct {
	Stage            string    `json:"stage"`
	Cap              int       `json:"cap"`
	RunningMode      string    `json:"runningMode"`
	ServiceEnabled   *bool     `json:"serviceEnabled"`
	AntivirusEnabled *bool     `json:"antivirusEnabled"`
	RealTimeEnabled  *bool     `json:"realTimeEnabled"`
	Processes        []costRow `json:"processes"`
	Extensions       []costRow `json:"extensions"`
	ScanTypes        []costRow `json:"scanTypes"`
	Scans            int       `json:"scans"`
	Failed           bool      `json:"failed"`
	ErrorID          string    `json:"errorId"`
}

type costRow struct {
	Name    string   `json:"name"`
	Count   int64    `json:"count"`
	TotalMs *float64 `json:"totalMs"`
}

// maxDefenderOutput bounds what is read of the script's output.
const maxDefenderOutput = 1 << 20

// RunDefender runs one Defender capture and returns its result.
func RunDefender(ctx context.Context, r DefenderRunner, seconds int, now func() time.Time) SavedCapture {
	start := now()
	res := SavedCapture{Schema: 1, Kind: KindDefender, ID: NewID(KindDefender, start), StartedUTC: start.UTC().Format(time.RFC3339), Seconds: seconds}
	svc, err := r.Service()
	if err != nil {
		return refused(res, err)
	}
	switch svc {
	case ServiceAbsent:
		res.State, res.Say = StateAbsent, "Microsoft Defender Antivirus is not installed on this PC (there is no WinDefend service), so there is no scan cost to record. If another antivirus product protects this PC, this capture cannot measure it."
		return res
	case ServiceStopped:
		res.State, res.Say = StateOff, "Microsoft Defender Antivirus is installed but its service is not running, so it scans nothing and nothing was recorded. This is usual when another antivirus product has replaced it."
		return res
	}
	raw, err := r.Record(ctx, seconds)
	res.MeasuredMs = now().Sub(start).Milliseconds()
	if err != nil {
		return refused(res, err)
	}
	return ParseDefender(res, raw)
}

// ParseDefender fills res from the script's output. Every name is reduced again here, so a path can never pass even if the script's
// output were not what it should be.
func ParseDefender(res SavedCapture, raw []byte) SavedCapture {
	fail := func(word string) SavedCapture {
		res.State, res.Reason = StateFailed, word
		res.Say = "The Defender capture could not finish (" + word + "). Nothing was left running by Unravis."
		return res
	}
	if len(raw) > maxDefenderOutput {
		return fail("output-too-large")
	}
	// PowerShell may print warnings before the object: the JSON is the last line that starts with a brace.
	line := ""
	for _, l := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		if l = strings.TrimSpace(strings.TrimPrefix(l, "\ufeff")); strings.HasPrefix(l, "{") {
			line = l
		}
	}
	var out defenderOut
	if line == "" || json.Unmarshal([]byte(line), &out) != nil {
		return fail("no-answer")
	}
	if out.Failed {
		switch {
		case out.Stage == "status":
			// The Defender cmdlets are missing or its WMI provider does not answer.
			return fail("status-unreadable")
		case strings.Contains(out.ErrorID, "NamedParameterNotFound") || strings.Contains(out.ErrorID, "CommandNotFound"):
			return fail("defender-too-old")
		default:
			return fail(out.Stage + "-failed")
		}
	}
	res.Defender = &DefenderCost{RunningMode: cleanWord(out.RunningMode), Processes: []ScanCost{}, Extensions: []ScanCost{}, ScanTypes: []ScanCost{}}
	if (out.ServiceEnabled != nil && !*out.ServiceEnabled) || (out.AntivirusEnabled != nil && !*out.AntivirusEnabled) {
		res.State, res.Say = StateOff, "Microsoft Defender Antivirus is turned off on this PC, so it scans nothing and nothing was recorded. This is usual when another antivirus product has replaced it."
		return res
	}
	if out.Stage != "done" {
		return fail("no-answer")
	}
	var why []string
	unit := false
	rows := func(in []costRow, clean func(string) string) []ScanCost {
		byName := map[string]*ScanCost{}
		for _, r := range in {
			if r.Count < 0 || (r.TotalMs != nil && *r.TotalMs < 0) {
				continue
			}
			name := clean(r.Name)
			c := byName[name]
			if c == nil {
				c = &ScanCost{Name: name}
				if r.TotalMs != nil {
					c.TotalMs = new(float64)
				}
				byName[name] = c
			}
			c.Count += r.Count
			if r.TotalMs == nil || c.TotalMs == nil {
				c.TotalMs, unit = nil, true
			} else {
				*c.TotalMs += *r.TotalMs
			}
		}
		list := make([]ScanCost, 0, len(byName))
		for _, c := range byName {
			list = append(list, *c)
		}
		sortCosts(list)
		if len(list) > maxResultRows {
			list = list[:maxResultRows]
		}
		return list
	}
	res.Defender.Processes = rows(out.Processes, func(s string) string {
		if n := ProgramName(s); n != "" {
			return n
		}
		return NameOtherX
	})
	res.Defender.Extensions = rows(out.Extensions, cleanExtension)
	res.Defender.ScanTypes = rows(out.ScanTypes, func(s string) string {
		if w := cleanWord(s); w != "" {
			return w
		}
		return NameOtherX
	})
	res.Defender.Scans = out.Scans
	if out.Cap > 0 && out.Scans >= out.Cap {
		why = addWhy(why, WhyScanCap)
	}
	if unit {
		why = addWhy(why, WhyDurationUnit)
	}
	if strings.Contains(strings.ToLower(out.RunningMode), "passive") {
		why = addWhy(why, WhyPassive)
	}
	if out.RealTimeEnabled != nil && !*out.RealTimeEnabled {
		why = addWhy(why, WhyRealtimeOff)
	}
	res.Incomplete = why
	res.State, res.Say = StateOK, "The Defender recording ran for its time."
	if len(why) > 0 {
		res.State, res.Say = StateIncomplete, "The Defender recording ran, but read it with care: "+sayWhy(why)+"."
	}
	return res
}

func cleanWord(s string) string {
	s = strings.TrimSpace(s)
	if !wordPattern.MatchString(s) {
		return ""
	}
	return s
}

// cleanExtension keeps a short plain extension and folds anything else (a long or odd one could be part of a file name) into one row.
func cleanExtension(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "(none)"
	}
	if !strings.HasPrefix(s, ".") {
		s = "." + s
	}
	if !extPattern.MatchString(s) {
		return NameOtherX
	}
	return s
}

// ErrDefenderTimeout is a script that did not end in its time and was stopped.
var ErrDefenderTimeout = errors.New("the Defender recording did not end in time and was stopped")
