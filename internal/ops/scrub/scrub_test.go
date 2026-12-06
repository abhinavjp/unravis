package scrub

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanMasksPlantedSecrets(t *testing.T) {
	const secret = "Zx9PlantedSecret77"
	cases := map[string]string{
		"key=value":         "login failed password=" + secret + " for bob",
		"json":              `{"user":"bob","password":"` + secret + `"}`,
		"url userinfo":      "connect mongodb://admin:" + secret + "@db.example:27017/x failed",
		"connection string": "Server=db;User Id=sa;Password=" + secret + ";Encrypt=true",
		"flag":              "sqlcmd --password " + secret + " -S db",
		"env style":         "DB_PASSWORD=" + secret,
	}
	for name, in := range cases {
		out := Clean(in, 2000)
		if strings.Contains(out, secret) {
			t.Errorf("%s: secret kept: %q", name, out)
		}
		if !strings.Contains(out, Mask) {
			t.Errorf("%s: no mask in %q", name, out)
		}
	}
}

func TestCleanStripsControlsButKeepsNewlineAndTab(t *testing.T) {
	got := Clean("a\x00b\x07c\x1b[31md\x7fe\u0085f\u009fg\r\nh\ti", 2000)
	want := "abc[31mdefg\nh\ti"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestCleanControlCharacterInsideKeyDoesNotHideSecret(t *testing.T) {
	out := Clean("pass\x00word=Zx9PlantedSecret77", 2000)
	if strings.Contains(out, "Zx9PlantedSecret77") {
		t.Errorf("secret kept: %q", out)
	}
}

func TestCleanCutsAtRuneBoundary(t *testing.T) {
	in := strings.Repeat("é", 1500) // 3000 bytes, each rune 2 bytes
	out := Clean(in, 2001)          // 2001 falls inside a rune
	if !strings.HasSuffix(out, CutMarker) {
		t.Fatalf("no cut marker")
	}
	body := strings.TrimSuffix(out, CutMarker)
	if !utf8.ValidString(body) || len(body) != 2000 {
		t.Errorf("body not cut at a rune boundary: len %d valid %v", len(body), utf8.ValidString(body))
	}
	if short := Clean("short", 2000); short != "short" {
		t.Errorf("short text changed: %q", short)
	}
}

func TestCleanInvalidUTF8(t *testing.T) {
	if out := Clean("a\xffb", 2000); out != "a�b" || !utf8.ValidString(out) {
		t.Errorf("got %q", out)
	}
}

func TestCleanWithholdsOversizedInput(t *testing.T) {
	in := "password=Zx9PlantedSecret77 " + strings.Repeat("x", MaxInput)
	if out := Clean(in, 2000); out != Withheld {
		t.Errorf("got %d bytes, want %q", len(out), Withheld)
	}
}

func TestCleanFailsClosedOnPanic(t *testing.T) {
	old := chain
	chain = func(string) string { panic("boom") }
	defer func() { chain = old }()
	if out := Clean("password=Zx9PlantedSecret77", 2000); out != Withheld {
		t.Errorf("got %q, want %q", out, Withheld)
	}
}
