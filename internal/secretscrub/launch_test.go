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
