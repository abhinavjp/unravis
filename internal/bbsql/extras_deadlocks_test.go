package bbsql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

func xeDeadlockRow(t time.Time) Row { return Row{"timestamp_utc": t, "deadlock_count": int64(1)} }

func TestDeadlocksCursor(t *testing.T) {
	now := healthNow
	newest, older := now.Add(-time.Minute), now.Add(-2*time.Minute)
	s := &deadlockSampler{obs: Observation{Time: now}}
	for _, tc := range []struct {
		name string
		rows []Row
		want []time.Time
	}{
		{"first read", []Row{xeDeadlockRow(now.Add(time.Hour)), xeDeadlockRow(newest), xeDeadlockRow(newest), xeDeadlockRow(older), xeDeadlockRow(now.Add(-time.Hour))}, []time.Time{older, newest}},
		{"repeated timestamps", []Row{xeDeadlockRow(newest), xeDeadlockRow(older)}, nil},
		{"next new timestamp", []Row{xeDeadlockRow(now), xeDeadlockRow(newest)}, []time.Time{now}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, cut, err := s.Decode(tc.rows)
			got, _ := payload.([]HealthEvent)
			if err != nil || cut || len(got) != len(tc.want) {
				t.Fatalf("Decode = %v, cut=%v, %v", got, cut, err)
			}
			for i, event := range got {
				if event != (HealthEvent{Kind: HealthDeadlock, T: tc.want[i]}) {
					t.Errorf("unexpected event %+v", event)
				}
			}
		})
	}
}

func TestDeadlocksRejectClumsyRows(t *testing.T) {
	start := healthNow.Add(-time.Minute)
	for name, row := range map[string]Row{
		"missing timestamp": {"deadlock_count": int64(1)},
		"string timestamp":  {"timestamp_utc": strings.Repeat("private", 10000), "deadlock_count": int64(1)},
		"zero timestamp":    xeDeadlockRow(time.Time{}),
		"invalid year":      xeDeadlockRow(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)),
		"wrong order":       xeDeadlockRow(healthNow),
		"non-unit count":    {"timestamp_utc": start, "deadlock_count": int64(2)},
		"string count":      {"timestamp_utc": start, "deadlock_count": "1"},
		"unexpected field":  {"timestamp_utc": start, "deadlock_count": int64(1), "event_data": "private"},
	} {
		t.Run(name, func(t *testing.T) {
			s := &deadlockSampler{obs: Observation{Time: healthNow}}
			payload, cut, err := s.Decode([]Row{xeDeadlockRow(start), row})
			if payload != nil || cut || !errors.Is(err, errDeadlockRow) || !s.cursor.IsZero() {
				t.Fatalf("invalid row affected the payload or cursor: %v, cut=%v, %v", payload, cut, err)
			}
		})
	}
}

func TestDeadlocksReplyAndRecordingByteCaps(t *testing.T) {
	if CapDeadlocks != 32 || strings.Count(stmtDeadlocks, "SELECT TOP 33 ") != 1 {
		t.Fatal("expected 32 kept events and one sentinel")
	}
	// datetime2(7) and int occupy at most 8 and 4 bytes per row before TDS
	// framing. Exercise the largest retained JSON timestamps and an oversend.
	if bytes := (statementCap(stmtDeadlocks) + 1) * (8 + 4); bytes > 396 {
		t.Fatalf("SQL scalar reply could reach %d bytes", bytes)
	}
	now := healthNow.Add(123456700 * time.Nanosecond)
	rows := make([]Row, CapDeadlocks+3)
	for i := range rows {
		rows[i] = xeDeadlockRow(now.Add(-time.Duration(i) * time.Second))
	}
	s := &deadlockSampler{obs: Observation{Time: now}}
	payload, cut, err := s.Decode(rows)
	if err != nil || !cut || len(payload.([]HealthEvent)) != CapDeadlocks {
		t.Fatalf("wrong cap: cut=%v, %v", cut, err)
	}
	line, err := json.Marshal(SampleDoc{V: 1, T: now, Kind: s.Kind(), Rows: payload, Truncated: cut})
	if err != nil || len(line)+1 > 2176 {
		t.Fatalf("recording takes %d bytes, want at most 2176: %v", len(line)+1, err)
	}
	// The same reply again: every row is already reported, so nothing is new
	// and nothing newer was cut. A long history is not "truncated" every hour.
	if payload, cut, err := s.Decode(rows); err != nil || cut || payload != nil {
		t.Fatalf("repeated capped response = %v, %v, %v", payload, cut, err)
	}
}

// The SQL has no time filter, so a server with a long deadlock history always
// returns 33 rows. Only rows cut that could still be new make a read truncated.
func TestDeadlocksTruncationIsAboutNewEventsOnly(t *testing.T) {
	now := healthNow
	hist := func(start time.Duration, n int) []Row {
		rows := make([]Row, n)
		for i := range rows {
			rows[i] = xeDeadlockRow(now.Add(start - time.Duration(i)*time.Minute))
		}
		return rows
	}
	t.Run("old history on a first read is complete", func(t *testing.T) {
		s := &deadlockSampler{obs: Observation{Time: now}}
		payload, cut, err := s.Decode(hist(-(healthFirstLookback + time.Hour), CapDeadlocks+8))
		if err != nil || cut || payload != nil {
			t.Fatalf("40 old rows = %v, cut=%v, %v", payload, cut, err)
		}
	})
	t.Run("old history after a cursor is complete", func(t *testing.T) {
		s := &deadlockSampler{obs: Observation{Time: now}}
		s.cursor = now.Add(-time.Minute)
		payload, cut, err := s.Decode(hist(-time.Minute, CapDeadlocks+8))
		if err != nil || cut || payload != nil {
			t.Fatalf("40 rows at or before the cursor = %v, cut=%v, %v", payload, cut, err)
		}
	})
	t.Run("new rows over the cap are truncated", func(t *testing.T) {
		s := &deadlockSampler{obs: Observation{Time: now}}
		s.cursor = now.Add(-2 * time.Hour)
		payload, cut, err := s.Decode(hist(-time.Second, CapDeadlocks+8))
		if err != nil || !cut || len(payload.([]HealthEvent)) != CapDeadlocks {
			t.Fatalf("40 new rows = %v, cut=%v, %v", payload, cut, err)
		}
	})
}

func TestDeadlocksUnsupportedStaysOnHourlyCadence(t *testing.T) {
	missing := mssql.Error{Number: 207, Message: "Invalid column name 'timestamp_utc'. private"}
	for _, tc := range []struct {
		name, statement string
		driverErr       mssql.Error
		want            string
	}{
		{"old version", stmtDeadlocks, missing, CodeNotSupported},
		// The pin makes 207 mean one thing; the localized text is never tested.
		{"other column text", stmtDeadlocks, mssql.Error{Number: 207, Message: "Invalid column name 'object_name'. private"}, CodeNotSupported},
		{"localized message", stmtDeadlocks, mssql.Error{Number: 207, Message: "Ungueltiger Spaltenname private"}, CodeNotSupported},
		{"empty message", stmtDeadlocks, mssql.Error{Number: 207}, CodeNotSupported},
		{"permissions", stmtDeadlocks, mssql.Error{Number: 229, Message: "private"}, CodePermission},
		{"other statement", stmtQHash, missing, CodeQuery},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := fixedStatementQueryError(context.Background(), tc.statement, fmt.Errorf("driver: %w", tc.driverErr))
			if Classify(err).Code != tc.want || strings.Contains(err.Error(), "private") {
				t.Fatalf("unexpected public error: %v", err)
			}
		})
	}
	q := &recQuery{replies: map[string][]Row{}, errFor: func(text string) error {
		if text == stmtDeadlocks {
			return missing
		}
		return nil
	}}
	r := extraTestRunner(t, q, healthNow, &deadlockSampler{})
	var logs []string
	r.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	for _, offset := range []time.Duration{0, 15 * time.Minute, time.Hour} {
		if err := r.Tick(healthNow.Add(offset)); err != nil {
			t.Fatal(err)
		}
	}
	if countText(q.texts(), stmtDeadlocks) != 2 || sampleCount(t, r.Dir, deadlocksKind) != 0 ||
		len(r.ExtrasOff()) != 0 || r.state.AutoOff || r.extraRuns[deadlocksKind].fails != 0 {
		t.Fatal("missing timestamp column affected cadence, recorded a false zero, or struck a failure latch")
	}
	if joined := strings.Join(logs, "\n"); !strings.Contains(joined, "not supported on this SQL Server version") || strings.Contains(joined, "private") {
		t.Fatalf("unexpected status: %s", joined)
	}
}

func TestDeadlocksRetryAfterRecordingWriteFailure(t *testing.T) {
	q := &recQuery{replies: map[string][]Row{stmtDeadlocks: {xeDeadlockRow(healthNow)}}}
	s := &deadlockSampler{}
	r := extraTestRunner(t, q, healthNow, s)
	r.q = q
	path := SamplePath(r.Dir, healthNow)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := r.tickExtras(ctx, ctx, healthNow); !errors.Is(err, errWriteFailed) || !s.cursor.IsZero() {
		t.Fatalf("failed write = %v with cursor %v", err, s.cursor)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := r.tickExtras(ctx, ctx, healthNow); err != nil {
		t.Fatal(err)
	}
	if got := sampleCount(t, r.Dir, deadlocksKind); got != 1 || !s.cursor.Equal(healthNow) {
		t.Fatalf("retry has %d samples and cursor %v", got, s.cursor)
	}
}
