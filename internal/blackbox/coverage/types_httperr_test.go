package coverage

import "testing"

// BL-1360: a PC without IIS still has the HTTP.sys error log. Seen on a real recording (25 Dec): its rows made "IIS logs" read as recording.
func TestHTTPErrIsNotAnIISLog(t *testing.T) {
	if got := TypeOfGroup("httpErr"); got != TypeHost {
		t.Fatalf("httpErr is judged as %s", got)
	}
	if got := TypeOfGroup("iisLog"); got != TypeIISLog {
		t.Fatalf("iisLog is judged as %s", got)
	}
	if kind, ok := AbsentKind("httpErr"); ok {
		t.Fatalf("an absent HTTP.sys log marks %s absent", kind)
	}
}
