package blackbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The lines below are built from the message templates on Microsoft Learn (Database Engine events and errors, SQL Server
// 2017 table), with made-up names and figures in the %ls/%d places. They are not copied from a live ERRORLOG.
var c10Lines = []struct {
	number uint32
	line   string
}{
	{17890, "2026-12-01 02:00:01.10 spid8s      A significant part of sql server process memory has been paged out. This may result in a performance degradation. Duration: 0 seconds. Working set (KB): 1086000, committed (KB): 2048000, memory utilization: 53%."},
	{3197, "2026-12-01 02:00:02.00 spid60      I/O is frozen on database Payroll. No user action is required. However, if I/O is not resumed promptly, you could cancel the backup."},
	{3198, "2026-12-01 02:00:09.00 spid60      I/O was resumed on database Payroll. No user action is required."},
	{17883, "2026-12-01 02:00:10.00 Server      Process 0:0:0 (0x1a2c) Worker 0x00000000045E21A0 appears to be non-yielding on Scheduler 3. Thread creation time: 13304567890123. Approx Thread CPU Used: kernel 0 ms, user 60000 ms. Process Utilization 25%. System Idle 70%. Interval: 70010 ms."},
	{17884, "2026-12-01 02:00:11.00 Server      New queries assigned to process on Node 0 have not been picked up by a worker thread in the last 60 seconds. Blocking or long-running queries can contribute to this condition, and may degrade client response time."},
	{17887, "2026-12-01 02:00:12.00 Server      IO Completion Listener (0x2f4) Worker 0x0000000004A2C160 appears to be non-yielding on Node 0. Approx CPU Used: kernel 15 ms, user 0 ms, Interval: 15000."},
	{17888, "2026-12-01 02:00:13.00 Server      All schedulers on Node 0 appear deadlocked due to a large number of worker threads waiting on LCK_M_X. Process Utilization 2%."},
	{17891, "2026-12-01 02:00:14.00 Server      Resource Monitor (0x1d80) Worker 0x000000000A8F6160 appears to be non-yielding on Node 0. Memory freed: 4096 KB. Last wait: lazywriter_sleep. Last clerk: type MEMORYCLERK_SQLBUFFERPOOL, name default. Approx CPU Used: kernel 0 ms, user 70000 ms, Interval: 70000."},
	{844, "2026-12-01 02:00:15.00 spid55      Time out occurred while waiting for buffer latch -- type 4, bp 000000017A5E8000, page 1:1234, stat 0x10b, database id: 6, allocation unit id: 72057594046447616, task 0x0000000004E0C108 : 0, waittime 300 seconds, flags 0x1a, owning task 0x0000000004E0C988. Continuing to wait."},
	{5144, "2026-12-01 02:00:16.00 spid70      Autogrow of file 'Payroll_log' in database 'Payroll' was cancelled by user or timed out after 30016 milliseconds.  Use ALTER DATABASE to set a smaller FILEGROWTH value for this file or to explicitly set a new file size."},
	{5145, "2026-12-01 02:00:17.00 spid70      Autogrow of file 'Payroll' in database 'Payroll' took 12010 milliseconds.  Consider using ALTER DATABASE to set a smaller FILEGROWTH for this file."},
	{18264, "2026-12-01 02:00:18.00 Backup      Database backed up. Database: Payroll, creation date(time): 2024/01/01(10:00:00), pages dumped: 123456, first LSN: 1:2:3, last LSN: 4:5:6, number of dump devices: 1, device information: (FILE=1, TYPE=DISK: {'\\\\nas\\backup\\Payroll.bak'}). This is an informational message only. No user action is required."},
	{18265, "2026-12-01 02:00:19.00 Backup      Log was backed up. Database: Payroll, creation date(time): 2024/01/01(10:00:00), first LSN: 1:2:3, last LSN: 4:5:6, number of dump devices: 1, device information: (FILE=1, TYPE=DISK: {'D:\\Backup\\Payroll.trn'}). This is an informational message only. No user action is required."},
}

// C10: each allowlisted informational message is recorded as kind "message" with its number and nothing else.
func TestClassifyAllowlistedMessages(t *testing.T) {
	for _, c := range c10Lines {
		ev, ok := classifyLogLine(c.line, utc)
		if !ok || ev.Kind != SQLLogKindMessage || ev.Number != c.number || ev.Count != 1 || ev.Severity != 0 || ev.State != 0 || ev.Database != 0 || ev.Seconds != 0 || ev.T.IsZero() {
			t.Errorf("%d: got %+v ok=%v", c.number, ev, ok)
		}
	}
	// Not on the list, or not at the start of the message: nothing is recorded.
	for _, line := range []string{
		"2026-12-01 02:00:20.00 spid51      An unexpected query string was passed to a Web Service Description Language (WSDL) generation procedure.",
		"2026-12-01 02:00:20.00 Logon       Login failed for user 'I/O is frozen on database x'. [CLIENT: 10.1.2.3]",
		"2026-12-01 02:00:20.00 spid51      Starting up database 'Payroll'.",
	} {
		if ev, ok := classifyLogLine(line, utc); ok {
			t.Errorf("%q recorded as %+v", line, ev)
		}
	}
}

// 845, 9002, 701 and 18456 come with their own "Error:" line, which the error pattern already records with severity and
// state; their text line is not recorded. 833 in its current shape ("in database id N") is a slow I/O entry.
func TestHeaderedErrorsAndCurrentSlowIOShape(t *testing.T) {
	for _, c := range []struct {
		line          string
		number        uint32
		severity, sta uint8
	}{
		{"2026-12-01 03:00:00.00 spid55      Error: 845, Severity: 17, State: 1.", 845, 17, 1},
		{"2026-12-01 03:00:00.00 spid55      Error: 9002, Severity: 17, State: 2.", 9002, 17, 2},
		{"2026-12-01 03:00:00.00 spid55      Error: 701, Severity: 19, State: 123.", 701, 19, 123},
		{"2026-12-01 03:00:00.00 Logon       Error: 18456, Severity: 14, State: 8.", 18456, 14, 8},
	} {
		ev, ok := classifyLogLine(c.line, utc)
		if !ok || ev.Kind != SQLLogKindError || ev.Number != c.number || ev.Severity != c.severity || ev.State != c.sta {
			t.Errorf("%d: %+v", c.number, ev)
		}
	}
	for _, text := range []string{
		"2026-12-01 03:00:00.00 spid55      Time-out occurred while waiting for buffer latch type 2 for page (1:123), database ID 5.",
		"2026-12-01 03:00:00.00 spid55      The transaction log for database 'Payroll' is full due to 'LOG_BACKUP'.",
		"2026-12-01 03:00:00.00 spid55      There is insufficient system memory in resource pool 'default' to run this query.",
	} {
		if ev, ok := classifyLogLine(text, utc); ok {
			t.Errorf("text line recorded: %+v", ev)
		}
	}
	ev, ok := classifyLogLine(`2026-12-01 03:00:01.00 spid22s     SQL Server has encountered 4 occurrence(s) of I/O requests taking longer than 15 seconds to complete on file [E:\Data\Payroll.mdf] in database id 6. The OS file handle is 0x0000000000000A5C. The offset of the latest long I/O is: 0x0000123a4b0000. The duration of the long I/O is: 21000 ms.`, utc)
	if !ok || ev.Kind != SQLLogKindSlowIO || ev.Count != 4 || ev.Seconds != 15 || ev.Database != 6 {
		t.Errorf("current 833 shape: %+v ok=%v", ev, ok)
	}
}

// The whole chunk path: counts, no text, and a message line right after an "Error:" line of the same number and second
// is not counted twice.
func TestParseLogTextMessagesKeepNoText(t *testing.T) {
	var b strings.Builder
	for _, c := range c10Lines {
		b.WriteString(c.line + "\r\n")
	}
	b.WriteString("2026-12-01 02:00:21.00 spid8s      Error: 17890, Severity: 10, State: 1.\r\n")
	b.WriteString("2026-12-01 02:00:21.00 spid8s      A significant part of sql server process memory has been paged out. Duration: 5 seconds.\r\n")
	evs, _ := parseLogText(b.String(), utc, time.Time{})
	if len(evs) != len(c10Lines)+1 {
		t.Fatalf("%d events, want %d: %+v", len(evs), len(c10Lines)+1, evs)
	}
	agg, _ := aggregateSQLLog(evs)
	raw, _ := json.Marshal(agg)
	for _, secret := range []string{"Payroll", "nas", "Backup", "LCK_M_X", "lazywriter", "MEMORYCLERK", "1086000", "0x"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%q reached the sample: %s", secret, raw)
		}
	}
}
