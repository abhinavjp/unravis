package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/statuscards"
	"api-audit-explorer/internal/cliattach"
)

func readAppRestart(ctx context.Context) []byte {
	return cliattach.Default(os.Executable, "unravis-blackbox/"+version).BlackboxRestart(ctx)
}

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
	var app struct {
		Restarting *statuscards.Restarting `json:"restarting"`
		Note       string                  `json:"restartNote"`
	}
	if folder == "" && d.restartStatus != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		raw := d.restartStatus(ctx)
		cancel()
		if json.Unmarshal(raw, &app) != nil {
			app.Restarting, app.Note = nil, ""
		}
	}
	fields := map[string]any{}
	var notice string
	if r := app.Restarting; r != nil && !r.Since.IsZero() {
		fields["restarting"] = r
		if r.ElapsedSeconds < r.GraceSeconds {
			fields["state"] = statuscards.StateRestarting
			return ans.ok(statuscards.RestartLine(r.Since)+"\n"+r.Message(), fields)
		}
		notice = statuscards.RestartUnreachable
	} else if app.Note == statuscards.RestartedMessage {
		notice = app.Note
	}
	cfg, ok := statusConfig(folder, configPath)
	if !ok {
		return failStatusNote(ans, "invalid-config", fields, notice)
	}
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: cfg.Folder})
	mr, err := src.Manifest(context.Background())
	if err != nil {
		return failStatusNote(ans, statusReason(err), fields, notice)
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
	var markedForDelete bool
	if svcErr == nil && svc == blackbox.SvcRunning {
		if dr, ok := d.mgr.Svc.(blackbox.ServiceDetailReader); ok {
			if detail, derr := dr.ServiceDetail(blackbox.ServiceName); derr == nil && detail.LooksDeleted(svc) {
				markedForDelete = true
				fields["markedForDelete"] = true
			}
		}
	}
	sql := describeSQLForStatus(d, cfg.Folder, now)
	state := recorderState(svc, svcErr, doc.LastSample, now, mr.Manifest.CadenceSeconds())

	fields["version"], fields["state"], fields["service"] = version, state, serviceWord(svc, svcErr)
	fields["intervalSeconds"], fields["samples"], fields["files"] = doc.IntervalSeconds, doc.Samples, doc.Files
	fields["bytes"], fields["gaps"], fields["recorderVersion"], fields["sql"] = doc.Bytes, doc.Gaps, cleanVersion(doc.Version), sql
	if doc.FirstSample != nil {
		fields["firstSample"] = doc.FirstSample.UTC()
	}
	if doc.LastSample != nil {
		fields["lastSample"] = doc.LastSample.UTC()
	}
	if doc.AutoSnapshots != nil {
		fields["autoSnapshots"] = doc.AutoSnapshots
	}
	if doc.FreePercent != nil {
		fields["freePercent"] = *doc.FreePercent
	}
	var stoppedAt *time.Time
	var stoppedReason string
	// Only a service that is plainly stopped carries a stop time; a start that failed after an earlier stop must not claim that old stop.
	if svcErr == nil && svc == blackbox.SvcStopped {
		if run, ok := mr.Manifest.LatestRun(); ok && run.Stop != nil && !run.Stop.IsZero() {
			t := run.Stop.UTC()
			stoppedAt = &t
			stoppedReason = run.Reason
			fields["stoppedAt"] = t.Format(time.RFC3339)
			if stoppedReason != "" {
				fields["stoppedReason"] = stoppedReason
			}
		}
	}
	if next := statusNext(svc, svcErr, markedForDelete, stoppedAt, stoppedReason); next != "" {
		fields["next"] = next
	}
	line := statusText(fields, doc, sql)
	if notice != "" {
		line += "\n" + notice
		fields["restartNote"] = notice
	}
	return ans.ok(line, fields)
}

// statusConfig is the settings the status reads. --folder wins; without it the settings file must give the folder.
// A settings file that cannot be read is fine when --folder is given: the defaults stand in.
func statusConfig(folder, configPath string) (blackbox.Config, bool) {
	cfg, err := blackbox.LoadConfigForRead(configPath)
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
	return failStatusNote(ans, reason, map[string]any{}, "")
}

// failStatusNote is failStatus with the restart state of the app (BL-1049): fields carries the restarting object and notice the one
// fixed restart sentence to add after the reason.
func failStatusNote(ans answer, reason string, fields map[string]any, notice string) int {
	msg, ok := statusReasonSentences[reason]
	if !ok {
		reason, msg = "other", statusReasonSentences["other"]
	}
	if notice != "" {
		msg += " " + notice
	}
	if ans.asJSON {
		fields["ok"], fields["reason"], fields["message"] = false, reason, msg
		_ = json.NewEncoder(ans.out).Encode(fields)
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

func statusNext(st blackbox.SvcState, err error, markedForDelete bool, stoppedAt *time.Time, stoppedReason string) string {
	if err != nil {
		return ""
	}
	if markedForDelete {
		return `Windows is removing the recorder's service and it is still running: stop it with "net stop UnravisBlackbox" from an administrator PowerShell, then run "unravis-blackbox install".`
	}
	switch st {
	case blackbox.SvcStopped:
		const advice = `start it with "unravis-blackbox start" from an administrator PowerShell, or use "Ask Windows, then run it" on the "Start the recorder" step in Check this PC in Unravis.`
		if prefix := stoppedPrefix(stoppedAt, stoppedReason); prefix != "" {
			return prefix + " " + advice
		}
		return advice
	case blackbox.SvcNotInstalled:
		return `install it with "unravis-blackbox install" from an administrator PowerShell, or from the This PC page in Unravis.`
	}
	return ""
}

// stoppedPrefix formats the plain sentence naming when and how the latest run stopped (BL-1103).
func stoppedPrefix(stoppedAt *time.Time, reason string) string {
	if stoppedAt == nil || stoppedAt.IsZero() {
		return ""
	}
	when := stoppedAt.Local().Format("2006-01-02 15:04")
	switch reason {
	case "stopped":
		return fmt.Sprintf("It stopped cleanly at %s (a person or Windows asked it to stop), and Windows does not restart a clean stop on its own.", when)
	case "crash":
		return fmt.Sprintf("It stopped at %s after a crash.", when)
	default:
		return fmt.Sprintf("It stopped at %s.", when)
	}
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
	if sql.Note != "" {
		lines = append(lines, "SQL note: "+sql.Note)
	}
	lines = append(lines, blackbox.AutoSnapshotLines(doc.AutoSnapshots)...)
	if next, ok := f["next"].(string); ok && next != "" {
		lines = append(lines, "Next: "+next)
	}
	return strings.Join(lines, "\n")
}

// readConfigError words a settings-read failure of a read-only verb. When the file is admin-only and the public copy could not
// stand in either, the real reason stays and the way out is added. The original error is wrapped, so reasonOf still sees it.
func readConfigError(err error) error {
	if err != nil && errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("cannot read the Blackbox settings: access denied. Ask an administrator, or run this as an administrator: %w", err)
	}
	return err
}
