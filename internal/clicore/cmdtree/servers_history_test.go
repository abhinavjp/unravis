package cmdtree

import (
	"bytes"
	"strings"
	"testing"
)

// BL-1073: the table prints only the fields it names, so a field the tool should never send does not reach the screen either.
func TestServersHistoryTablePrintsOnlyItsColumns(t *testing.T) {
	var b bytes.Buffer
	data := `{"changes":[{"seq":1,"at":"2026-12-01T10:00:00Z","verb":"keep-days","result":"applied","detail":"keep.days 30","who":"PLANTED-WHO","before":"PLANTED","hash":"PLANTED"}],` +
		`"verified":false,"pending":true,"problem":"The history could not be checked."}`
	if err := serversHistoryTable(&b, []byte(data)); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"keep.days 30", "does NOT verify. The history could not be checked.", "had not finished"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, "PLANTED") {
		t.Errorf("a field outside the columns was printed: %s", out)
	}
}
