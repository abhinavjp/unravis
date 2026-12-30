package blackbox

import (
	"strings"
	"testing"
)

func TestScrubberHidesByDefault(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadScrubber(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := LoadScrubber(dir, false)
	got := a.Name("db01.example.test")
	if !strings.HasPrefix(got, "h:") || got != b.Name("DB01.example.test") || strings.Contains(got, "example") {
		t.Fatalf("hash = %q, second = %q", got, b.Name("DB01.example.test"))
	}
	other, _ := LoadScrubber(t.TempDir(), false)
	if other.Name("db01.example.test") == got {
		t.Fatal("two installations hash alike")
	}
	shown, _ := LoadScrubber(dir, true)
	if shown.Name("db01.example.test") != "db01.example.test" {
		t.Fatal("showNames did not show")
	}
	var none *Scrubber
	if none.Name("db01") != "hidden" {
		t.Fatal("no key must hide")
	}
}
