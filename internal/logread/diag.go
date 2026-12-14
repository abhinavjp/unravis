package logread

import (
	"fmt"
	"time"
)

// Finding is one thing `diag status` found, in plain words. State is ok, warn, fail or unknown ("unknown" means the check could not run,
// which is not the same as fine).
type Finding struct {
	Area  string `json:"area"`
	State string `json:"state"`
	Say   string `json:"say"`
}

// Disk is the free space of the drive that holds the logs.
type Disk struct {
	FreeBytes  int64   `json:"freeBytes"`
	TotalBytes int64   `json:"totalBytes"`
	FreePct    float64 `json:"freePercent"`
}

// Status is the answer of `diag status`: one page, from reads that already exist, with no new collection. The counts of error and warn
// lines are parsed from the text of the app log, which is untrusted (anyone who can write to a person's own folder can plant lines,
// and the app logs text that came from servers), so they are labelled as claims of the log.
type Status struct {
	Generated time.Time    `json:"generated"`
	Findings  []Finding    `json:"findings"`
	Logs      []KindStatus `json:"logs"`
	Disk      *Disk        `json:"disk,omitempty"`
	BytesRead int64        `json:"bytesRead"`
	Partial   bool         `json:"partial"`
	Truncated []string     `json:"truncated"`
	Note      string       `json:"note"`
}

const statusNote = "Findings are plain readings of what is on this PC. The counts of error and warn lines are parsed from the text of the app log, " +
	"which is untrusted, so they are claims of the log, not facts. unknown means the check could not run, which is not the same as fine."

const (
	// statusReadBudget is the most `diag status` reads from logs to count recent errors.
	statusReadBudget int64 = 1 << 20
	staleRecorderLog       = 15 * time.Minute
	recentCrash            = 7 * 24 * time.Hour
)

// BuildStatus makes the status page for a route.
func BuildStatus(env Env, route Route, opt Options) (*Status, error) {
	now := env.now()
	st := &Status{Generated: now.UTC(), Findings: []Finding{}, Truncated: []string{}, Note: statusNote}
	list, err := List(env, route, "")
	if err != nil {
		return nil, err
	}
	st.Logs = list
	byKind := map[Kind]KindStatus{}
	for _, ks := range list {
		byKind[ks.Kind] = ks
		switch {
		case ks.Readable:
			st.add(string(ks.Kind)+" log", "ok", fmt.Sprintf("%d file(s), %s, newest %s.", len(ks.Files), humanBytes(ks.Bytes), ks.Newest.UTC().Format(time.RFC3339)))
		case ks.Reason == "no log files on this PC":
			st.add(string(ks.Kind)+" log", "unknown", "No log files on this PC (nothing has written one yet, or it is not installed).")
		default:
			st.add(string(ks.Kind)+" log", "warn", "Exists but "+ks.Reason+".")
		}
	}
	if ks, ok := byKind[KindApp]; ok && ks.Readable {
		e, w, partial, caps, read, cerr := countRecent(env, route, ks, now.Add(-24*time.Hour), opt)
		st.BytesRead += read
		if partial {
			st.Partial = true
			st.Truncated = append(st.Truncated, caps...)
		}
		switch {
		case cerr != nil:
			st.add("app errors", "unknown", "The app log could not be read to count recent errors.")
		case e > 0:
			st.add("app errors", "warn", fmt.Sprintf("The app log says %d error and %d warn line(s) in the last 24 hours (parsed from the log text).", e, w))
		default:
			st.add("app errors", "ok", fmt.Sprintf("The app log says no error lines in the last 24 hours (%d warn, parsed from the log text).", w))
		}
	}
	if ks, ok := byKind[KindBlackbox]; ok && ks.Readable {
		age := now.Sub(*ks.Newest)
		if age > staleRecorderLog {
			st.add("recorder", "warn", fmt.Sprintf("The recorder's diagnostics log was last written %s ago; the recorder may be stopped.", humanDur(age)))
		} else {
			st.add("recorder", "ok", "The recorder's diagnostics log is being written.")
		}
	}
	if ks, ok := byKind[KindCrash]; ok {
		if f, ok := crashFinding(ks, now); ok {
			st.Findings = append(st.Findings, f)
		}
	}
	if dir, derr := env.dirOfLogs(route); derr == nil {
		if d := diskOf(dir); d != nil {
			st.Disk = d
			switch {
			case d.FreeBytes < 500<<20:
				st.add("disk", "fail", fmt.Sprintf("Only %s free on the drive that holds the logs.", humanBytes(d.FreeBytes)))
			case d.FreeBytes < 2<<30 || d.FreePct < 10:
				st.add("disk", "warn", fmt.Sprintf("%s free (%.0f%%) on the drive that holds the logs.", humanBytes(d.FreeBytes), d.FreePct))
			default:
				st.add("disk", "ok", fmt.Sprintf("%s free (%.0f%%) on the drive that holds the logs.", humanBytes(d.FreeBytes), d.FreePct))
			}
		}
	}
	return st, nil
}

// crashFinding is the crashes finding. The time of the newest report comes from the folder listing, so it is known
// whether or not this account can open the file: a recent report that cannot be read is still a recent report, never
// "no crash report" (WO14-F01).
func crashFinding(ks KindStatus, now time.Time) (Finding, bool) {
	if !ks.Available || ks.Newest == nil {
		return Finding{}, false
	}
	if age := now.Sub(*ks.Newest); age < recentCrash {
		if !ks.Readable {
			// The "crash log" line already says this account cannot open the folder's files; do not tell it to read one.
			return Finding{"crashes", "warn", "A crash report was written " + humanDur(age) + " ago. This account cannot open it; an administrator can."}, true
		}
		return Finding{"crashes", "warn", "A crash report was written " + humanDur(age) + " ago. Read it with the crash log."}, true
	}
	return Finding{"crashes", "ok", "No crash report in the last 7 days."}, true
}

func (st *Status) add(area, state, say string) {
	st.Findings = append(st.Findings, Finding{area, state, say})
}

// countRecent counts the error and warn lines of the app log since a time, reading at most statusReadBudget bytes. The levels are parsed
// from the text of the lines.
func countRecent(env Env, route Route, ks KindStatus, since time.Time, opt Options) (errs, warns int, partial bool, caps []string, read int64, err error) {
	s, _ := specOf(ks.Kind)
	var spent int64
	limit := statusReadBudget
	if opt.MaxBytesRead > 0 && opt.MaxBytesRead < limit {
		limit = opt.MaxBytesRead
	}
	charge := func(n int64) bool {
		if spent+n > limit {
			return false
		}
		if opt.Charge != nil && !opt.Charge(n) {
			return false
		}
		spent += n
		return true
	}
	sc := &scanner{s: s, route: route, files: ks.Files, charge: charge, done: opt.Done}
	err = sc.backward(0, func(l scanLine) bool {
		if !l.Time.IsZero() && l.Time.Before(since) {
			return true
		}
		switch l.Level {
		case "error":
			errs++
		case "warn":
			warns++
		}
		return false
	})
	return errs, warns, sc.partial, sc.caps, sc.bytesRead, err
}

// dirOfLogs is the folder whose drive `diag status` reports: the app log folder (or the first folder that resolves).
func (e Env) dirOfLogs(route Route) (string, error) {
	for _, k := range []Kind{KindApp, KindBlackbox, KindOpsAudit} {
		s, _ := specOf(k)
		if d, err := e.folderOf(s, route); err == nil {
			return d, nil
		}
	}
	return "", ErrNotFound
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

func humanDur(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	case d >= 2*time.Minute:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	}
	return "a moment"
}

// Bundle is `diag bundle`: the status and the scrubbed tail of every readable log, one document.
type Bundle struct {
	Status *Status            `json:"status"`
	Tails  map[string]*Result `json:"tails"`
	Note   string             `json:"note"`
}

const bundleNote = "One document for a person or an AI that is helping: the status page and the newest lines of every log this account can read. " +
	"Every line is scrubbed and untrusted text. Nothing was sent anywhere."

// BuildBundle makes the bundle. linesPerLog is 1 to 200 (0 means 50). All the tails share one read budget.
func BuildBundle(env Env, route Route, linesPerLog int, opt Options) (*Bundle, error) {
	if linesPerLog < 0 || linesPerLog > 200 {
		return nil, invalid("--lines-per-log must be from 1 to 200")
	}
	if linesPerLog == 0 {
		linesPerLog = 50
	}
	st, err := BuildStatus(env, route, opt)
	if err != nil {
		return nil, err
	}
	b := &Bundle{Status: st, Tails: map[string]*Result{}, Note: bundleNote}
	total := MaxBytesRead
	if opt.MaxBytesRead > 0 && opt.MaxBytesRead < total {
		total = opt.MaxBytesRead
	}
	budget := total - st.BytesRead
	outLeft := outBudget(opt.MaxOutBytes) - 16<<10 // the status page is small; the rest is for the tails
	for _, ks := range st.Logs {
		if !ks.Readable {
			continue
		}
		if budget <= 0 {
			st.Partial = true
			st.Truncated = append(st.Truncated, CapBytesRead)
			break
		}
		o := opt
		o.MaxBytesRead = budget
		o.MaxOutBytes = outLeft
		if outLeft < 1<<10 {
			st.Partial = true
			st.Truncated = append(st.Truncated, CapBytesOut)
			break
		}
		res, err := Tail(env, route, Request{Kind: ks.Kind, Lines: linesPerLog}, o)
		if err != nil {
			continue
		}
		budget -= res.BytesRead
		for _, l := range res.Lines {
			outLeft -= lineSize(l)
		}
		if res.Partial {
			st.Partial = true
			st.Truncated = append(st.Truncated, res.Truncated...)
		}
		b.Tails[string(ks.Kind)] = res
	}
	return b, nil
}
