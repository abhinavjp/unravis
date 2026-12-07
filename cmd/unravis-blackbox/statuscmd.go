package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// statusReasonSentences are the ONLY messages `status` may print for a failure: one fixed sentence per reason word,
// never err.Error(), so no path or OS text reaches the terminal or --json. The words are blackbox.ReadKind plus the two
// the settings can give.
var statusReasonSentences = map[string]string{
	string(blackbox.ReadNotFound):    "No Blackbox recording is in that folder: the manifest is not there. Check the folder, or that the recorder has run.",
	string(blackbox.ReadUnreachable): "The recording folder could not be read.",
	string(blackbox.ReadBadData):     "The recording folder holds something that is not a plain Blackbox recording file, so it was not read.",
	string(blackbox.ReadNewerFormat): "The recordings were written by a newer Blackbox than this program. Update this program.",
	"invalid-config":                 "No recording folder is known. Give --folder <dir>, or --config <file> with a valid settings file.",
	"other":                          "The status could not be read.",
}

// runStatus is `status`: read-only, no read key, nothing started. It reads the recording folder through
// FolderSource.Manifest, which takes the manifest and moves the last-sample time forward to the newest sample in the
// newest recording file (the recorder rewrites the manifest only every few minutes). It also reads the service state and
// the public SQL status file, and nothing else.
func runStatus(folder, configPath string, d deps, ans answer) int {
	cfg, ok := statusConfig(folder, configPath)
	if !ok {
		return failStatus(ans, "invalid-config")
	}
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: cfg.Folder})
	mr, err := src.Manifest(context.Background())
	if err != nil {
		return failStatus(ans, statusReason(err))
	}
	now := d.now().UTC()
	rec := blackbox.RecorderStatus{}
	if d.disk != nil {
		if di, derr := d.disk.Free(cfg.Folder); derr == nil && di.Total > 0 {
			rec.FreePercent, rec.FreeKnown = di.FreePercent(), true
		}
	}
	doc := blackbox.BuildStatusDoc(now, cfg, mr.Manifest, rec, true)
	svc, svcErr := d.mgr.Svc.State(blackbox.ServiceName)
	sql := describeSQLForStatus(d, cfg.Folder, now)
	state := recorderState(svc, svcErr, doc.LastSample, now, mr.Manifest.CadenceSeconds())

	fields := map[string]any{
		"version": version, "state": state, "service": serviceWord(svc, svcErr),
		"intervalSeconds": doc.IntervalSeconds, "samples": doc.Samples, "files": doc.Files, "bytes": doc.Bytes, "gaps": doc.Gaps,
		"recorderVersion": cleanVersion(doc.Version), "sql": sql,
	}
	if doc.FirstSample != nil {
		fields["firstSample"] = doc.FirstSample.UTC()
	}
	if doc.LastSample != nil {
		fields["lastSample"] = doc.LastSample.UTC()
	}
	if doc.FreePercent != nil {
		fields["freePercent"] = *doc.FreePercent
	}
	return ans.ok(statusText(fields, doc, sql), fields)
}

// statusConfig is the settings the status reads. --folder wins; without it the settings file must give the folder.
// A settings file that cannot be read is fine when --folder is given: the defaults stand in.
func statusConfig(folder, configPath string) (blackbox.Config, bool) {
	cfg, err := blackbox.LoadConfig(configPath)
	if err != nil {
		if folder == "" {
			return cfg, false
		}
		cfg = blackbox.Default()
	}
	if folder != "" {
		cfg.Folder = folder
	}
	return cfg, cfg.Folder != ""
}

func statusReason(err error) string {
	if errors.Is(err, blackbox.ErrNewerFormat) {
		return string(blackbox.ReadNewerFormat)
	}
	var re *blackbox.ReadError
	if errors.As(err, &re) {
		return string(re.Kind)
	}
	return "other"
}

func failStatus(ans answer, reason string) int {
	msg, ok := statusReasonSentences[reason]
	if !ok {
		reason, msg = "other", statusReasonSentences["other"]
	}
	if ans.asJSON {
		_ = json.NewEncoder(ans.out).Encode(map[string]any{"ok": false, "reason": reason, "message": msg})
	} else {
		_, _ = fmt.Fprintln(ans.err, msg)
	}
	return exitFail
}

func describeSQLForStatus(d deps, folder string, now time.Time) blackbox.SQLWords {
	run, _ := blackbox.ReadSQLStatusFacts(folder, now) // the public file first, then the runner's own file
	if d.sqlMgr == nil {
		return blackbox.DescribeSQL(blackbox.SvcNotInstalled, errors.New("no service manager"), run)
	}
	st, err := d.sqlMgr.Svc.State(blackbox.SQLServiceName)
	return blackbox.DescribeSQL(st, err, run)
}

func serviceWord(st blackbox.SvcState, err error) string {
	if err != nil {
		return "unknown"
	}
	return st.String()
}

// cleanVersion keeps the recorder version a short printable word: a recording folder is not trusted, and its manifest
// could hold any text.
func cleanVersion(v string) string {
	if v == "" || len(v) > 40 {
		return "unknown"
	}
	for _, r := range v {
		if r < 0x20 || r > 0x7e {
			return "unknown"
		}
	}
	return v
}

// recorderState is a plain word for the recorder from what can be seen without asking it: the service, and how old the
// newest sample is. last is the newest sample in the newest recording file, so the manifest's slow rewrite does not make
// a healthy recorder look late; when the files cannot be tailed it is the manifest's own time.
func recorderState(st blackbox.SvcState, err error, last *time.Time, now time.Time, interval int) string {
	switch {
	case err != nil:
		return "unknown"
	case st == blackbox.SvcNotInstalled:
		return "not-installed"
	case st != blackbox.SvcRunning:
		return "stopped"
	case last != nil && blackbox.IsLate(*last, now, interval):
		return blackbox.StateRunningLate
	}
	return blackbox.StateRunning
}

func statusText(f map[string]any, doc blackbox.StatusDoc, sql blackbox.SQLWords) string {
	when := func(t *time.Time) string {
		if t == nil {
			return "none yet"
		}
		return t.UTC().Format(time.RFC3339)
	}
	free := "unknown"
	if doc.FreePercent != nil {
		free = fmt.Sprintf("%.0f%%", *doc.FreePercent)
	}
	lines := []string{
		"Unravis Blackbox " + version,
		"Recorder: " + fmt.Sprint(f["state"]) + " (service " + fmt.Sprint(f["service"]) + ")",
		"First sample: " + when(doc.FirstSample),
		"Last sample: " + when(doc.LastSample),
		fmt.Sprintf("Samples: %d in %d files, %s, %d gaps", doc.Samples, doc.Files, humanBytes(doc.Bytes), doc.Gaps),
		"Free space on the recordings drive: " + free,
		"SQL: " + sql.Say,
	}
	return strings.Join(lines, "\n")
}
