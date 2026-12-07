package ops

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/clicore"
)

var testNow = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func TestParseWindowTable(t *testing.T) {
	cases := []struct {
		name     string
		from, to string
		summary  bool
		ok       bool
		msg      string // part of the error words
		wantFrom string // RFC 3339 UTC, when ok
	}{
		{name: "one hour in Z", from: "2026-12-06T10:00:00Z", to: "2026-12-06T11:00:00Z", ok: true, wantFrom: "2026-12-06T10:00:00Z"},
		{name: "offset +05:30 is the same instant", from: "2026-12-06T15:30:00+05:30", to: "2026-12-06T16:30:00+05:30", ok: true, wantFrom: "2026-12-06T10:00:00Z"},
		{name: "mixed zones", from: "2026-12-06T10:00:00Z", to: "2026-12-06T16:30:00+05:30", ok: true, wantFrom: "2026-12-06T10:00:00Z"},
		{name: "DST gap, offsets differ", from: "2026-03-08T01:30:00-08:00", to: "2026-03-08T03:30:00-07:00", ok: true, wantFrom: "2026-03-08T09:30:00Z"},
		{name: "DST fall back, same wall clock twice", from: "2026-11-01T01:30:00-07:00", to: "2026-11-01T01:30:00-08:00", ok: true, wantFrom: "2026-11-01T08:30:00Z"},
		{name: "fractional seconds", from: "2026-12-06T10:00:00.5Z", to: "2026-12-06T10:00:01.25Z", ok: true, wantFrom: "2026-12-06T10:00:00Z"},
		{name: "empty from", from: "", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "empty to", from: "2026-12-06T10:00:00Z", to: "", msg: "end"},
		{name: "both empty", msg: "start"},
		{name: "no zone", from: "2026-12-06T10:00:00", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "date only", from: "2026-12-06", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "lowercase z", from: "2026-12-06T10:00:00z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "lowercase t", from: "2026-12-06t10:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "seconds missing", from: "2026-12-06T10:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "space instead of T", from: "2026-12-06 10:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "leading space", from: " 2026-12-06T10:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "trailing space", from: "2026-12-06T10:00:00Z", to: "2026-12-06T11:00:00Z ", msg: "end"},
		{name: "trailing newline", from: "2026-12-06T10:00:00Z", to: "2026-12-06T11:00:00Z\n", msg: "end"},
		{name: "over 40 bytes", from: "2026-12-06T10:00:00Z" + strings.Repeat(" ", 30), to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "leap second text", from: "2026-12-05T23:59:60Z", to: "2026-12-06T01:00:00Z", msg: "start"},
		{name: "year 0000", from: "0000-01-01T00:00:00Z", to: "0000-01-01T01:00:00Z", msg: "start"},
		{name: "year 9999 is in the future", from: "9999-12-31T00:00:00Z", to: "9999-12-31T01:00:00Z", msg: "future"},
		{name: "month 13", from: "2026-13-06T10:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "30 February", from: "2026-02-30T10:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "hour 24", from: "2026-12-06T24:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "offset hour 24", from: "2026-12-06T10:00:00+24:00", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "offset minute 60", from: "2026-12-06T10:00:00+05:60", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "offset without colon", from: "2026-12-06T10:00:00+0530", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "full-width digits", from: "２026-12-06T10:00:00Z", to: "2026-12-06T11:00:00Z", msg: "start"},
		{name: "zero length", from: "2026-12-06T10:00:00Z", to: "2026-12-06T10:00:00Z", msg: "before"},
		{name: "reversed", from: "2026-12-06T11:00:00Z", to: "2026-12-06T10:00:00Z", msg: "before"},
		{name: "exactly 24 hours", from: "2026-12-05T10:00:00Z", to: "2026-12-06T10:00:00Z", ok: true, wantFrom: "2026-12-05T10:00:00Z"},
		{name: "24 hours and one second", from: "2026-12-05T09:59:59Z", to: "2026-12-06T10:00:00Z", msg: "24 hours"},
		{name: "7 days without summary", from: "2026-11-29T10:00:00Z", to: "2026-12-06T10:00:00Z", msg: "24 hours"},
		{name: "summary exactly 7 days", from: "2026-11-29T10:00:00Z", to: "2026-12-06T10:00:00Z", summary: true, ok: true, wantFrom: "2026-11-29T10:00:00Z"},
		{name: "summary 7 days and one second", from: "2026-11-29T09:59:59Z", to: "2026-12-06T10:00:00Z", summary: true, msg: "7 days"},
		{name: "summary also allows a short window", from: "2026-12-06T10:00:00Z", to: "2026-12-06T10:00:01Z", summary: true, ok: true, wantFrom: "2026-12-06T10:00:00Z"},
		{name: "end exactly now plus 5 minutes", from: "2026-12-06T11:05:00Z", to: "2026-12-06T12:05:00Z", ok: true, wantFrom: "2026-12-06T11:05:00Z"},
		{name: "end 5 minutes and one second ahead", from: "2026-12-06T11:05:01Z", to: "2026-12-06T12:05:01Z", msg: "future"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, err := parseWindowAt(c.from, c.to, c.summary, testNow)
			if c.ok {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if got := w.From.Format(time.RFC3339); got != c.wantFrom {
					t.Errorf("From = %s, want %s", got, c.wantFrom)
				}
				if w.From.Location() != time.UTC || w.To.Location() != time.UTC {
					t.Errorf("not UTC: %v %v", w.From.Location(), w.To.Location())
				}
				return
			}
			if err == nil {
				t.Fatalf("accepted %v", w)
			}
			if err.Code != clicore.CodeInvalidArgument || clicore.ExitCode(err.Code) != clicore.ExitUsage {
				t.Errorf("code %s", err.Code)
			}
			if err.Action != "Use a UTC time like 2026-12-06T10:00:00Z." {
				t.Errorf("action %q", err.Action)
			}
			if !strings.Contains(err.Message, c.msg) {
				t.Errorf("message %q lacks %q", err.Message, c.msg)
			}
		})
	}
}

func TestParseWindowNeverEchoesTheInput(t *testing.T) {
	for _, in := range []string{"SECRET-MARKER-123", "2026-12-06T10:00:00ZSECRET-MARKER-123", "password=hunter2"} {
		_, err := parseWindowAt(in, "2026-12-06T11:00:00Z", false, testNow)
		if err == nil {
			t.Fatalf("accepted %q", in)
		}
		if strings.Contains(err.Message, "SECRET") || strings.Contains(err.Message, "hunter2") || strings.Contains(err.Action, "SECRET") {
			t.Errorf("echoed the input: %q", err.Message)
		}
	}
}

func TestParseWindowUsesTheRealClock(t *testing.T) {
	now := time.Now().UTC()
	from, to := now.Add(-time.Hour).Format(time.RFC3339), now.Format(time.RFC3339)
	if _, err := ParseWindow(from, to, false); err != nil {
		t.Fatalf("a window ending now is refused: %v", err)
	}
	future := now.Add(2 * time.Hour).Format(time.RFC3339)
	if _, err := ParseWindow(now.Add(time.Hour).Format(time.RFC3339), future, false); err == nil {
		t.Error("a window ending in 2 hours is accepted")
	}
}
