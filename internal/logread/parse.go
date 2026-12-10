package logread

import (
	"strings"
	"time"
)

// What the reader parses out of a line (the time and the level) comes from the text of the line, which is untrusted: a caller must
// treat both as claims of that text, never as facts (the answer says so).

// parseSlog reads time=... and level=... from a slog text line ("time=2026-11-03T01:09:53.075+04:00 level=INFO msg=start").
func parseSlog(text string) (time.Time, string) {
	var t time.Time
	var lvl string
	if strings.HasPrefix(text, "time=") {
		end := strings.IndexByte(text, ' ')
		if end > 5 {
			if v, err := time.Parse(time.RFC3339Nano, text[5:end]); err == nil {
				t = v.UTC()
			}
		}
		if i := strings.Index(text, " level="); i >= 0 {
			rest := text[i+7:]
			if j := strings.IndexByte(rest, ' '); j >= 0 {
				rest = rest[:j]
			}
			lvl = normLevel(rest)
		}
	}
	return t, lvl
}

// parseLeadingTime reads a leading RFC 3339 time ("2026-12-09T10:46:36.068Z group name=..."), as the recorder's diagnostics log writes.
func parseLeadingTime(text string) time.Time {
	end := strings.IndexByte(text, ' ')
	if end < 20 {
		return time.Time{}
	}
	if v, err := time.Parse(time.RFC3339Nano, text[:end]); err == nil {
		return v.UTC()
	}
	return time.Time{}
}

// parseJSONTime reads the "time" member of the compact JSON text exposeLine wrote.
func parseJSONTime(text string) time.Time {
	const key = `"time":"`
	i := strings.Index(text, key)
	if i < 0 {
		return time.Time{}
	}
	rest := text[i+len(key):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return time.Time{}
	}
	if v, err := time.Parse(time.RFC3339Nano, rest[:j]); err == nil {
		return v.UTC()
	}
	return time.Time{}
}

// Levels in order of weight. A filter keeps a line at the level asked for or above it.
func normLevel(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "error", "err", "fatal", "panic":
		return "error"
	case "warn", "warning":
		return "warn"
	case "info":
		return "info"
	case "debug", "trace":
		return "debug"
	}
	return ""
}

func levelRank(l string) int {
	switch l {
	case "error":
		return 3
	case "warn":
		return 2
	case "info":
		return 1
	}
	return 0
}

// ParseLevel checks a --level value: error, warn, info, debug or all (empty means all).
func ParseLevel(s string) (string, error) {
	if s == "" || strings.EqualFold(s, "all") {
		return "", nil
	}
	l := normLevel(s)
	if l == "" || strings.ToLower(strings.TrimSpace(s)) != l {
		return "", invalid("--level must be error, warn, info, debug or all")
	}
	return l, nil
}
