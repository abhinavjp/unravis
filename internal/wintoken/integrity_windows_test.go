//go:build windows

package wintoken

import (
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestIntegrityRIDMatchesWindows compares the level with Windows' own text form of the same SID.
func TestIntegrityRIDMatchesWindows(t *testing.T) {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &tok); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tok.Close() }()
	rid, err := IntegrityRID(tok)
	if err != nil {
		t.Fatal(err)
	}
	want, err := windows.StringToSid("S-1-16-" + strconv.FormatUint(uint64(rid), 10))
	if err != nil {
		t.Fatal(err)
	}
	groups, err := tok.GetTokenGroups()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups.AllGroups() {
		if s := g.Sid.String(); strings.HasPrefix(s, "S-1-16-") {
			if !g.Sid.Equals(want) {
				t.Fatalf("level %#x, Windows says %s", rid, s)
			}
			return
		}
	}
	t.Fatal("this process's token lists no integrity SID to compare with")
}

func TestIntegrityRIDRefusesAnInvalidToken(t *testing.T) {
	if rid, err := IntegrityRID(windows.Token(0)); err == nil || rid != 0 {
		t.Fatalf("got %#x, %v; want an error", rid, err)
	}
}

func TestRIDAtRefusesWhatIsNotAnIntegritySID(t *testing.T) {
	const base = 0x1000
	high := []byte{1, 1, 0, 0, 0, 0, 0, 16, 0x00, 0x30, 0, 0}
	with := func(i int, v byte) []byte {
		b := append([]byte(nil), high...)
		b[i] = v
		return b
	}
	two := append(with(1, 2), 0x00, 0x40, 0, 0)
	for _, c := range []struct {
		name string
		buf  []byte
		sid  uintptr
		want uint32 // 0: refused
	}{
		{"high", high, base, 0x3000},
		{"high after a label", append(make([]byte, 16), high...), base + 16, 0x3000},
		{"the last of two", two, base, 0x4000},
		{"nil SID", high, 0, 0},
		{"before the answer", high, base - 1, 0},
		{"at the end", high, base + uintptr(len(high)), 0},
		{"past the end", high, base + uintptr(len(high)) + 1, 0},
		{"far past the end", high, ^uintptr(0), 0},
		{"cut header", high[:7], base, 0},
		{"cut sub-authority", high[:11], base, 0},
		{"wrong revision", with(0, 2), base, 0},
		{"another authority", with(7, 5), base, 0},
		{"no sub-authority", with(1, 0), base, 0},
		{"count over the data", with(1, 2), base, 0},
		{"count over the maximum", append(with(1, 16), make([]byte, 64)...), base, 0},
	} {
		got, err := ridAt(c.buf, c.sid, base)
		if (err != nil) != (c.want == 0) || got != c.want {
			t.Errorf("%s: got %#x, %v; want %#x", c.name, got, err, c.want)
		}
	}
}
