package privacy

import (
	"strings"
	"testing"
)

// A network path with spaces outside quotes, in text that reads as SQL, is masked whole.
func TestScrubTextUNCWithSpacesInSQL(t *testing.T) {
	for _, in := range []string{
		`SELECT a FROM t WHERE p = \\srv\Payroll Files\John Smith\f.bak`,
		`SELECT a FROM t WHERE p = \\srv\share\John Smith`,
		`SELECT a FROM t WHERE p = \\srv\john@corp.com\John Smith\f`,
	} {
		if out := ScrubText(in); strings.Contains(out, "Smith") || strings.Contains(out, "Files") {
			t.Errorf("ScrubText(%q) = %q", in, out)
		}
	}
}
