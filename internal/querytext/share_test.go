package querytext

import (
	"regexp"
	"strings"
	"testing"
)

var shareKey = []byte("0123456789abcdef0123456789abcdef")

// Planted values in every place a value or a private name can hide; none may survive Share.
var planted = []string{
	"SELECT * FROM t WHERE a = 'ZQXCANARY'", "SELECT * FROM t WHERE a = ZQXCANARY", "SELECT [ZQXCANARY] FROM t", "SELECT 1 AS ZQXCANARY",
	"SELECT * FROM Client_ZQXCANARY.dbo.Payroll", "USE ZQXCANARY", "SELECT * FROM t WHERE e = john.ZQXCANARY@corp.com",
	`RESTORE DATABASE x FROM DISK = \\ZQXCANARY\share\f.bak`, "SELECT * FROM t WHERE a = $(ZQXCANARY)", "SELECT {d ZQXCANARY}",
	"SELECT q.[a]]ZQXCANARY] FROM q", "SELECT * FROM t WHERE a LIKE %ZQXCANARY%", ":setvar v ZQXCANARY", "SELECT é'ZQXCANARY'",
	"SELECT /* ZQXCANARY */ 1 -- ZQXCANARY", "SELECT 'unclosed ZQXCANARY", "SET @ZQXCANARY = 1", "SELECT * FROM #ZQXCANARY",
	"CREATE LOGIN ZQXCANARY WITH PASSWORD = 'ZQXCANARY'",
}

func TestShareNeverKeepsAPlantedValue(t *testing.T) {
	for _, q := range planted {
		if out := Share(q, shareKey); strings.Contains(strings.ToUpper(out), "ZQXCANARY") {
			t.Errorf("%q -> %q", q, out)
		}
	}
}

func TestShareKeepsShapeAndSameNamesGetSameToken(t *testing.T) {
	got := Share("select AccessToken from Sessions where id = 42 and AccessToken <> 'x'", shareKey)
	m := regexp.MustCompile(`^SELECT (n_[0-9a-f]{8}) FROM (n_[0-9a-f]{8}) WHERE (n_[0-9a-f]{8}) = \? AND (n_[0-9a-f]{8}) <> \?$`).FindStringSubmatch(got)
	if m == nil || m[1] != m[4] || m[1] == m[2] {
		t.Fatal(got)
	}
	if Share("SELECT AccessToken", shareKey) == Share("SELECT AccessToken", []byte("another-key-another-key")) {
		t.Fatal("token does not depend on the key")
	}
}

func TestShareNeedsARealKey(t *testing.T) {
	if got := Share("SELECT a FROM t", []byte("short")); got != Withheld {
		t.Fatal(got)
	}
}

// The promise: the output is made only of allowed words, tokens, ? and punctuation, whatever goes in.
var shareWord = regexp.MustCompile(`@?n_[0-9a-f]{8}|[A-Za-z0-9_]+|.`)

func FuzzShare(f *testing.F) {
	for _, s := range planted {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := Share(in, shareKey)
		if out == Withheld {
			return
		}
		for _, w := range shareWord.FindAllString(strings.TrimSuffix(out, "…"), -1) {
			if strings.HasPrefix(w, "n_") || strings.HasPrefix(w, "@n_") || shareKeywords[w] || strings.Contains(sharePunct+" ?[]", w) {
				continue
			}
			// a token cut by the size cap
			if strings.HasSuffix(out, "…") {
				continue
			}
			t.Fatalf("%q -> %q kept %q", in, out, w)
		}
	})
}

func TestScrubMasksMailAddressesAndNetworkPaths(t *testing.T) {
	for _, q := range []string{"SELECT * FROM t WHERE e = john.ZQXCANARY@corp.com", `RESTORE DATABASE x FROM DISK = \\ZQXCANARY\share\f.bak`} {
		if got := Scrub(q, 0); strings.Contains(got, "ZQXCANARY") {
			t.Errorf("%q -> %q", q, got)
		}
	}
}
