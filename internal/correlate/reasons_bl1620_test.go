package correlate

import (
	"slices"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1620 (a): "no new line", "log missing" and "switched off" each have their own reason code.
func TestBL1620NoNewLineLogMissingAndSwitchedOffHaveTheirOwnReasons(t *testing.T) {
	off, on := false, true
	everything := &blackbox.Config{SQL: &blackbox.SQLSettings{Profile: blackbox.SQLProfileEverything}}
	standard := &blackbox.Config{}
	httpOff := &blackbox.Config{Collectors: map[string]blackbox.CollectorSetting{"web.http": {On: &off}, "web.iislog": {On: &off}}}
	iisOff := &blackbox.Config{Collectors: map[string]blackbox.CollectorSetting{"web.http": {On: &on}, "web.iislog": {On: &off}}}
	queues := func(_ int, s *blackbox.Sample) {
		s.HTTP = &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{{Pool: "api", CurrentQueueSize: f(0)}}}
	}
	for _, c := range []struct {
		name, id, reason string
		cfg              *blackbox.Config
		edit             func(int, *blackbox.Sample)
	}{
		{"no settings, nothing shows the log was read", "sqlLogin", ReasonNotRecorded, nil, nil},
		{"no new line", "sqlLogin", ReasonNoNewLines, everything, nil},
		{"error log switched off", "sqlLogin", ReasonDisabled, standard, nil},
		{"error log missing", "sqlErrors", ReasonLogMissing, everything, func(_ int, s *blackbox.Sample) { s.Absent = []string{"sqlLog"} }},
		{"error log unreadable", "sqlErrors", ReasonLogMissing, nil, func(_ int, s *blackbox.Sample) { s.SQLLog = &blackbox.SQLLogGroup{Unreadable: 1} }},
		{"web switched off", "webRequests", ReasonDisabled, httpOff, nil},
		{"request logs switched off", "webRequests", ReasonDisabled, iisOff, queues},
		{"no request log", "webRequests", ReasonLogMissing, nil, func(m int, s *blackbox.Sample) { queues(m, s); s.Absent = []string{"iisLog"} }},
	} {
		in := input(c.edit)
		in.Config = c.cfg
		if s := suspect(t, Run(in), c.id); s.Verdict != CannotTell || s.Reason != c.reason || s.Why == "" {
			t.Errorf("%s: %s %q %q, want %q", c.name, s.Verdict, s.Reason, s.Why, c.reason)
		}
	}
}

// BL-1620: the catalogue's suspect ids are real ones, so a renamed suspect cannot silently lose its "switched off" answer.
func TestCatalogueSuspectsExist(t *testing.T) {
	ids := IDs()
	for _, c := range blackbox.Catalogue() {
		for _, s := range c.Suspects {
			if !slices.Contains(ids, s) || c.Group == "" {
				t.Errorf("%s names suspect %q: unknown id, or the collector has no group", c.ID, s)
			}
		}
	}
}
