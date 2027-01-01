package cmdtree

import (
	"bytes"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-763: status says in words why a recorder does not update itself, and nothing for a code it does not know.
func TestBlackboxStatusSaysWhySelfUpdateIsOff(t *testing.T) {
	for reason, want := range map[string]string{blackbox.OffNoKeys: "Recorder A: " + blackbox.OffReasonWords(blackbox.OffNoKeys),
		blackbox.OffTooOld: "Recorder A: " + blackbox.OffReasonWords(blackbox.OffTooOld), "planted": ""} {
		var out bytes.Buffer
		data := []byte(`{"items":[{"id":"bb-1","name":"Recorder A","facts":{"update":{"state":"off","reason":"` + reason + `"}}}]}`)
		if err := blackboxStatusTable(&out, data); err != nil {
			t.Fatal(err)
		}
		if want != "" && !strings.Contains(out.String(), want) || want == "" && strings.Contains(out.String(), "Self-update") {
			t.Errorf("%q: %s", reason, out.String())
		}
	}
}
