package dbcheck

import (
	"strings"
	"testing"
)

// The This PC check says what was checked when the recorder's SQL service is not installed, keeps the reason code and
// repeats only the typed port, never the typed host.
func TestSQLServiceNotInstalledSaysWhatWasChecked(t *testing.T) {
	res := SQLServiceNotInstalled("sql01.example.test", 1655)
	if res.ReasonCode != ReasonNotSetUp || res.OK || res.Kind != KindSQL || res.NextStep.Label == "" || res.NextStep.Action == "" {
		t.Fatalf("%+v", res)
	}
	for _, want := range []string{"The recorder's SQL service is not installed on this PC, so it has not read SQL Server yet.",
		"unravis-blackbox setup-sql", "Set up SQL recording button", "Requested port: 1655"} {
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
	if strings.Contains(res.Plain, "sql01") {
		t.Errorf("host echoed: %q", res.Plain)
	}
	// A host value that passes a letters-digits-colon check, but carries a secret, is never echoed, in Plain or Fix.
	for _, host := range []string{"user:secret@x", "user:secret", "[::1]", "sql01.example.test"} {
		res := SQLServiceNotInstalled(host, 1433)
		for _, text := range []string{res.Plain, res.Fix, res.NextStep.Label} {
			if strings.Contains(text, "secret") || strings.Contains(text, "user") || strings.Contains(text, host) {
				t.Errorf("host %q echoed in %q", host, text)
			}
		}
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
