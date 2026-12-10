package server

import "testing"

// BL-1045: the series label for an IIS line never shows a site number as its name (readings stored before the fix carry it).
func TestBL1045IISLogLabelDropsANumberAsName(t *testing.T) {
	if got := bbIISLogLabel("Slow", "W3SVC12", "12"); got != "Slow (IIS W3SVC12)" {
		t.Errorf("number as name: %q", got)
	}
	if got := bbIISLogLabel("Slow", "W3SVC12", "Shop"); got != "Slow (IIS site Shop, W3SVC12)" {
		t.Errorf("named: %q", got)
	}
	if got := bbIISLogLabel("Slow", "W3SVC12", ""); got != "Slow (IIS W3SVC12)" {
		t.Errorf("no name: %q", got)
	}
}
