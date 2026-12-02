package bbmongo

import (
	"errors"
	"strings"
	"testing"
)

func TestParseAddress(t *testing.T) {
	ok := []struct {
		in   string
		host string
		port int
	}{
		{"localhost:27017", "localhost", 27017},
		{"db1.example.test:28000", "db1.example.test", 28000},
		{"mongodb://localhost:27018", "localhost", 27018},
		{"mongodb://localhost", "localhost", 27017},
		{"MongoDB://Host", "Host", 27017},
		{"  10.0.0.5:27017  ", "10.0.0.5", 27017},
		{"[::1]:27017", "::1", 27017},
		{"mongodb://[::1]:27018", "::1", 27018},
		{"mongodb://[::1]", "::1", 27017},
	}
	for _, c := range ok {
		h, p, err := ParseAddress(c.in)
		if err != nil || h != c.host || p != c.port {
			t.Errorf("%q: got %q %d %v", c.in, h, p, err)
		}
	}
	bad := []string{
		"", "   ", "localhost", "[::1]", "::1", "::1:27017",
		"user:pass@localhost:27017", "mongodb://user:pass@localhost", "mongodb://user@localhost:27017", "@localhost:27017", // trufflehog:ignore
		"mongodb+srv://cluster.example.test", "mongodb+srv://u:p@cluster.example.test", // trufflehog:ignore
		"localhost:0", "localhost:70000", "localhost:65536", "localhost:-1", "localhost:abc", "localhost:", "localhost:027017", "localhost:+1",
		"mongodb://localhost:27017/", "mongodb://localhost/admin", "mongodb://localhost:27017?tls=true", "localhost:27017?x=1",
		"a:27017,b:27017", "mongodb://a,b",
		"local host:27017", "localhost :27017", "local\thost:27017", "localhost\n:27017",
		"[::1:27017", "[::1]x27017", "[fe80::1%eth0]:27017", "[]:27017", ":27017", "bad_host!:27017", ".host:27017",
		"mongodb://", "http://localhost:27017",
	}
	for _, in := range bad {
		if h, p, err := ParseAddress(in); !errors.Is(err, ErrAddress) || h != "" || p != 0 {
			t.Errorf("%q was accepted: %q %d %v", in, h, p, err)
		}
	}
}

func TestParseAddressErrorNeverEchoesInput(t *testing.T) {
	_, _, err := ParseAddress("mongodb://admin:hunter2-planted@host:27017") // trufflehog:ignore
	if err == nil {
		t.Fatal("userinfo was accepted")
	}
	if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "admin:") {
		t.Errorf("the error echoes the input")
	}
}
