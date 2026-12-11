package dbcheck

import (
	"strings"
	"testing"
)

// The This PC check says what was checked when the recorder's SQL service is not installed, keeps the reason code and
// repeats the typed address and port.
func TestSQLServiceNotInstalledSaysWhatWasChecked(t *testing.T) {
	res := SQLServiceNotInstalled("sql01.example.test", 1655)
	if res.ReasonCode != ReasonNotSetUp || res.OK || res.Kind != KindSQL || res.NextStep.Label == "" || res.NextStep.Action == "" {
		t.Fatalf("%+v", res)
	}
	for _, want := range []string{"The recorder's SQL service is not installed on this PC, so it has not read SQL Server yet.",
		"unravis-blackbox setup-sql", "Set up SQL recording button", "sql01.example.test:1655"} {
		if !strings.Contains(res.Plain, want) {
			t.Errorf("plain %q lacks %q", res.Plain, want)
		}
	}
	if res.Fix != SQLServiceNotInstalledFix || strings.Contains(res.Plain, "nothing to check") {
		t.Errorf("fix %q, plain %q", res.Fix, res.Plain)
	}
	if p := SQLServiceNotInstalled("", 1433).Plain; !strings.Contains(p, "Requested port: 1433") {
		t.Errorf("port only: %q", p)
	}
	// An address with odd characters is not echoed.
	if p := SQLServiceNotInstalled("bad host;drop", 1433).Plain; strings.Contains(p, "drop") {
		t.Errorf("unsafe host echoed: %q", p)
	}
	if p := SQLServiceNotInstalled("", 0).Plain; strings.Contains(p, "Requested") {
		t.Errorf("nothing typed, yet: %q", p)
	}
}

func TestWideRightsWarningRidesOnAPassingAnswer(t *testing.T) {
	res := Build(KindMongo, ReasonOK, "").WithWideRightsWarning("This MongoDB user can do more than read server figures. Unravis still only reads.")
	if !res.OK || len(res.Warnings) != 1 || res.Warnings[0].Code != WideRightsCode {
		t.Fatalf("%+v", res)
	}
}
