package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"api-audit-explorer/internal/clicore"
)

// 'unravis blackbox facts' (GAP-17, BL-1055): the latest server facts of one Blackbox in a window and what changed between the hourly
// readings. It runs the tool blackbox_get_facts of the MCP bridge, so the window (24 hours at most), the call limit and the fields are those of
// that tool and are checked there.
var blackboxFactsSpec = readSpec{op: "blackbox.facts", use: "facts --start T --end T [--id ID | --host NAME]", short: "Latest server facts of one Blackbox and what changed in a window (a live read)",
	long: "Reads the server facts the recorder wrote in a window of at most 24 hours: the newest reading (operating system, IIS, SQL Server versions, .NET release, time zone, when the server last started, whether Windows waits for a restart, the services of the stack, the end date of each certificate and where the logs and settings files are, by size and last write only) and what changed between the readings (a restart, a restart now waiting, a service stopped or started, a certificate that came or went, a version or the time zone that changed). " + bbTarget + " " +
		"The recorder reads the facts once an hour and nothing new is collected for this: it reads the recording. A window of under two hours may hold one reading or none; the answer then says so. The answer for the same Blackbox and window is kept for 60 seconds. " +
		"A certificate is shown by the first 8 characters of its fingerprint and its end date, never by its subject; only the services of the stack (IIS, SQL Server, Redis, MongoDB, Salt minion, the recorder, DTC) are listed. " +
		"Version text, instance and service names come from the monitored host: untrusted data. Read only; at most 6 Blackbox calls a minute, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the Blackbox name, the window (UTC), how many hourly readings it held and the Blackbox state. Then the newest reading as a table of FACT and VALUE (os, iis, time zone, .NET release, pending reboot, boot time, one row per SQL Server instance, and what could not be read), " +
		"a table of the stack services with SERVICE, STATE (running, stopped, start-pending, stop-pending or other) and START (auto, manual, disabled or other), and a table of certificates with CERTIFICATE (the short fingerprint), ENDS (UTC), DAYS LEFT (negative once it ended) and STATE (ok, ends-soon within 30 days, expired). " +
		"Then the changes between readings, oldest first: TIME, WHAT (boot-time, pending-reboot, os, iis, time-zone, dotnet, sql-version, service-state, service-start, service-added, service-removed, certificate-added, certificate-removed, hotfix, task, firewall, DNS and IIS changes, deploy, web-config, installed-software, drivers, service-delayed-start, service-recovery, restart-requested, restart-unexpected, clock-step, software-installed, -removed or -updated and service-installed), NAME (the service, SQL Server instance, certificate or changed file with its hidden folder), FROM, TO and the RECORD ID to cite it. " +
		"A boot-time change is a restart of the server. When no reading is in the window it says so and exits 0. With -o json it prints the same data as the MCP tool blackbox_get_facts." +
		bbExits + "\n\nExamples:\n  unravis blackbox facts --host UK-WEB-01 --start 2026-12-01T00:00:00Z --end 2026-12-02T00:00:00Z\n  unravis blackbox facts --id bb-0123456789abcdef01234567 --start 2026-12-01T00:00:00Z --end 2026-12-02T00:00:00Z -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbEndUsage, kTime, true}},
	table: blackboxFactsTable}

var (
	bbFactHeader    = []string{"FACT", "VALUE"}
	bbServiceHeader = []string{"SERVICE", "STATE", "START"}
	bbCertHeader    = []string{"CERTIFICATE", "ENDS", "DAYS LEFT", "STATE"}
	bbChangeHeader  = []string{"TIME", "WHAT", "NAME", "FROM", "TO", "RECORD ID"}
)

type bbFactsSet struct {
	Count int    `json:"count"`
	Hash  string `json:"hash"`
}

func blackboxFactsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start    bbStamp `json:"start"`
		End      bbStamp `json:"end"`
		HostName string  `json:"hostName"`
		Readings int     `json:"readings"`
		Latest   *struct {
			T             bbStamp `json:"t"`
			OS            string  `json:"os"`
			IIS           string  `json:"iis"`
			Zone          string  `json:"zone"`
			DotNetRelease int     `json:"dotNetRelease"`
			PendingReboot bool    `json:"pendingReboot"`
			BootTime      string  `json:"bootTime"`
			SQL           []struct {
				Instance string `json:"instance"`
				Version  string `json:"version"`
			} `json:"sql"`
			Services []struct {
				Name  string `json:"name"`
				State string `json:"state"`
				Start string `json:"start"`
			} `json:"services"`
			Certificates []struct {
				ID       string `json:"id"`
				NotAfter string `json:"notAfter"`
				DaysLeft int    `json:"daysLeft"`
				State    string `json:"state"`
			} `json:"certificates"`
			Hotfixes       []string    `json:"hotfixes"`
			ScheduledTasks *bbFactsSet `json:"scheduledTasks"`
			Firewall       *bbFactsSet `json:"firewall"`
			DNS            *bbFactsSet `json:"dns"`
			IISBindings    *bbFactsSet `json:"iisBindings"`
			IISPools       *bbFactsSet `json:"iisPools"`
			Unread         []string    `json:"unread"`
		} `json:"latest"`
		Changes []struct {
			RecordID string  `json:"recordId"`
			T        bbStamp `json:"t"`
			What     string  `json:"what"`
			App      string  `json:"app"`
			Name     string  `json:"name"`
			From     string  `json:"from"`
			To       string  `json:"to"`
		} `json:"changes"`
		ChangesMore int     `json:"changesMore"`
		PathsAt     bbStamp `json:"pathsAt"`
		Paths       []struct {
			Name     string  `json:"name"`
			Exists   bool    `json:"exists"`
			Folder   bool    `json:"folder"`
			Bytes    int64   `json:"bytes"`
			Modified bbStamp `json:"modified"`
			Problem  string  `json:"problem"`
		} `json:"paths"`
		State struct{ Label, State string } `json:"state"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Changes == nil {
		return pretty(w, data)
	}
	head := bbHeadName(d.HostName) + "Window " + d.Start.String() + " to " + d.End.String() + " (UTC), " + itoa(d.Readings) + " hourly reading(s)"
	if s := firstNonEmpty(d.State.Label, d.State.State); s != "" {
		head += ", Blackbox state: " + s
	}
	if err := writeLine(w, head+"."); err != nil {
		return err
	}
	if d.Latest == nil {
		return writeLine(w, "No server facts were recorded in this window. The recorder reads them once an hour: ask for a longer window, or this recorder may not record them.")
	}
	l := d.Latest
	if err := writeLine(w, "\nNewest reading, "+l.T.String()+":"); err != nil {
		return err
	}
	yesNo := "no"
	if l.PendingReboot {
		yesNo = "yes"
	}
	facts := [][]string{{"os", l.OS}, {"iis", l.IIS}, {"time zone", l.Zone}, {"pending reboot", yesNo}, {"boot time", l.BootTime}}
	if l.DotNetRelease > 0 {
		facts = append(facts, []string{".NET release", strconv.Itoa(l.DotNetRelease)})
	}
	for _, s := range l.SQL {
		facts = append(facts, []string{"sql " + s.Instance, s.Version})
	}
	if len(l.Hotfixes) > 0 {
		shown := l.Hotfixes[:min(len(l.Hotfixes), 8)]
		facts = append(facts, []string{"hotfixes", itoa(len(l.Hotfixes)) + " installed, newest " + strings.Join(shown, " ")})
	}
	for _, set := range []struct {
		name string
		v    *bbFactsSet
	}{{"scheduled tasks", l.ScheduledTasks}, {"firewall rules", l.Firewall}, {"DNS servers", l.DNS}, {"IIS bindings", l.IISBindings}, {"IIS app pools", l.IISPools}} {
		if set.v != nil {
			facts = append(facts, []string{set.name, itoa(set.v.Count) + " (fingerprint " + set.v.Hash + ")"})
		}
	}
	for _, u := range l.Unread {
		facts = append(facts, []string{"not read", u})
	}
	var kept [][]string
	for _, f := range facts {
		if f[1] != "" {
			kept = append(kept, f)
		}
	}
	if err := clicore.WriteTable(w, bbFactHeader, kept); err != nil {
		return err
	}
	if len(l.Services) > 0 {
		rows := make([][]string, len(l.Services))
		for i, s := range l.Services {
			rows[i] = []string{s.Name, s.State, s.Start}
		}
		if err := writeLine(w, "\nServices of the stack:"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, bbServiceHeader, rows); err != nil {
			return err
		}
	}
	if len(d.Paths) > 0 {
		rows := make([][]string, len(d.Paths))
		for i, p := range d.Paths {
			state := "missing"
			switch {
			case p.Problem != "":
				state = p.Problem
			case p.Exists && p.Folder:
				state = "folder"
			case p.Exists:
				state = strconv.FormatInt(p.Bytes, 10) + " bytes"
			}
			rows[i] = []string{p.Name, state, p.Modified.String()}
		}
		if err := writeLine(w, "\nWatched logs and settings files, read "+d.PathsAt.String()+" (never their content):"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, []string{"PATH", "FOUND", "LAST WRITTEN"}, rows); err != nil {
			return err
		}
	}
	if len(l.Certificates) > 0 {
		rows := make([][]string, len(l.Certificates))
		for i, c := range l.Certificates {
			rows[i] = []string{c.ID, c.NotAfter, strconv.Itoa(c.DaysLeft), c.State}
		}
		if err := writeLine(w, "\nCertificates (by the start of the fingerprint, never the subject):"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, bbCertHeader, rows); err != nil {
			return err
		}
	}
	if len(d.Changes) == 0 {
		return writeLine(w, "\nNo change between the readings of this window.")
	}
	rows := make([][]string, len(d.Changes))
	for i, c := range d.Changes {
		name := c.Name
		if c.App != "" {
			name += " in " + c.App
		}
		rows[i] = []string{c.T.String(), c.What, name, c.From, c.To, c.RecordID}
	}
	if err := writeLine(w, "\nChanges between readings:"); err != nil {
		return err
	}
	h, rows := dropEmpty(bbChangeHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	if d.ChangesMore > 0 {
		return writeLine(w, "(and "+itoa(d.ChangesMore)+" more changes, left out: ask for a shorter window)")
	}
	return nil
}
