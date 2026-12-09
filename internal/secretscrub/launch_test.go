package secretscrub

import (
	"strings"
	"testing"
)

func TestMaskLaunchLink(t *testing.T) {
	code := "Wpiej0gqouEbKuZLDk9Xk5Szx8NkFtjG"
	cases := []string{
		"Open Unravis with this one-time link (works once): http://127.0.0.1:18765/launch?c=" + code,
		"GET /LAUNCH?C=" + code + " status=200",
		"url=\"http://localhost:1/launch?c=" + code + "\" next",
	}
	for _, in := range cases {
		out := Mask(in, "[redacted]")
		if strings.Contains(out, code) || !strings.Contains(out, "[redacted]") {
			t.Fatalf("code not masked: %q -> %q", in, out)
		}
	}
	if got := Mask("see /launch?c= for details", "[x]"); got != "see /launch?c= for details" {
		t.Fatalf("empty code changed the text: %q", got)
	}
	if out := Mask("İİİ http://h/LAUNCH?c="+code+" tail", "[r]"); strings.Contains(out, code) || !strings.HasSuffix(out, " tail") {
		t.Fatalf("non-ASCII text moved the offsets: %q", out)
	}
	// the carry path (a reader that goes line by line) masks it too
	var c Carry
	if out := c.Line("link http://h/launch?c="+code, "[redacted]"); strings.Contains(out, code) {
		t.Fatalf("carry left the code: %q", out)
	}
}

// A comment line between a key and its value used to skip every rule (BL-1022 review): the launch link and a password on it came out whole.
func TestCommentLineBetweenKeyAndValueIsStillMasked(t *testing.T) {
	var c Carry
	c.Line("DB_PASSWORD=", "***")
	got := c.Line("# retry http://127.0.0.1:1/launch?c=AbC123xyz password=Hunter7", "***")
	if strings.Contains(got, "AbC123xyz") || strings.Contains(got, "Hunter7") {
		t.Fatalf("comment line leaks: %q", got)
	}
}
