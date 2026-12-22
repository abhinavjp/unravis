package blackbox

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func servicesTestConfig(t *testing.T, watch ...string) Config {
	t.Helper()
	c := testConfig(t)
	if watch != nil {
		c.Services = &ServicesSettings{Watch: watch}
	}
	return c
}

func TestServicesSettingsValidate(t *testing.T) {
	long64 := strings.Repeat("a", 64)
	eight := []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8"}
	good := []struct {
		name string
		c    Config
	}{
		{"no block", servicesTestConfig(t)},
		{"empty block", servicesTestConfig(t)},
		{"empty list", servicesTestConfig(t, []string{}...)},
		{"eight names", servicesTestConfig(t, eight...)},
		{"every allowed character", servicesTestConfig(t, "My_Svc.v2-x$IN#1")},
		{"named SQL instance", servicesTestConfig(t, "MSSQL$SQL2022")},
		{"64 characters", servicesTestConfig(t, long64)},
		{"a default name", servicesTestConfig(t, "W3SVC")},
	}
	for _, g := range good {
		c := g.c
		if g.name == "empty block" {
			c.Services = &ServicesSettings{}
		}
		if err := c.Validate(); err != nil {
			t.Errorf("%s: refused: %v", g.name, err)
		}
	}

	bad := []struct {
		name  string
		watch []string
		want  string
	}{
		{"nine names", append(append([]string{}, eight...), "A9"), "at most 8"},
		{"wildcard star", []string{"Svc*"}, "wildcard"},
		{"wildcard question mark", []string{"Svc?"}, "wildcard"},
		{"wildcard bracket", []string{"Svc[12]"}, "wildcard"},
		{"space", []string{"My Service"}, "letters"},
		{"path", []string{`C:\Windows\svc.exe`}, "letters"}, // winok: string data, not a path
		{"slash", []string{"a/b"}, "letters"},
		{"quote", []string{`a"b`}, "letters"},
		{"control character", []string{"a\tb"}, "letters"},
		{"not ASCII", []string{"Dienst\u00e9"}, "letters"},
		{"empty", []string{""}, "letters"},
		{"65 characters", []string{long64 + "a"}, "64"},
		{"duplicate ignoring case", []string{"MyAppSvc", "myappsvc"}, "twice"},
	}
	for _, b := range bad {
		err := servicesTestConfig(t, b.watch...).Validate()
		if err == nil {
			t.Errorf("%s: accepted", b.name)
			continue
		}
		if !errors.Is(err, ErrInvalidConfig) || !strings.Contains(err.Error(), `"services.watch"`) || !strings.Contains(err.Error(), b.want) {
			t.Errorf("%s: error %q, want ErrInvalidConfig naming services.watch and saying %q", b.name, err, b.want)
		}
	}

	t.Run("an empty block is omitted from the file and a full one round-trips", func(t *testing.T) {
		c := servicesTestConfig(t)
		c.Services = &ServicesSettings{}
		out, err := c.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out, []byte(`"services"`)) {
			t.Fatalf("empty services block written:\n%s", out)
		}
		c = servicesTestConfig(t, "MyAppSvc", "MSSQL$SQL2022")
		out, err = c.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParseConfig(out)
		if err != nil {
			t.Fatalf("written file refused: %v\n%s", err, out)
		}
		if back.Services == nil || fmt.Sprint(back.Services.Watch) != "[MyAppSvc MSSQL$SQL2022]" {
			t.Fatalf("round trip: %+v", back.Services)
		}
	})
}

func TestServicesSettingsBadBlockIsRefused(t *testing.T) {
	base, err := servicesTestConfig(t).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	withBlock := func(block string) []byte {
		i := bytes.LastIndexByte(base, '}')
		return append(append([]byte{}, base[:i]...), `,"services": `+block+"}\n"...)
	}
	if _, err := ParseConfig(withBlock(`{"watch": ["MyAppSvc"]}`)); err != nil {
		t.Fatalf("a good block is refused: %v", err)
	}

	cases := map[string]string{
		"bad name":            `{"watch": ["C:\\Windows\\svc.exe"]}`, // winok: string data, not a path
		"nine names":          `{"watch": ["A1","A2","A3","A4","A5","A6","A7","A8","A9"]}`,
		"unknown key":         `{"watch": ["MyAppSvc"], "match": "My*"}`,
		"wildcard":            `{"watch": ["MSSQL$*"]}`,
		"duplicate":           `{"watch": ["Svc", "SVC"]}`,
		"not a list":          `{"watch": "MyAppSvc"}`,
		"default list":        `{"defaults": ["Spooler"]}`,
		"block not an object": `["MyAppSvc"]`,
	}
	for name, block := range cases {
		t.Run(name, func(t *testing.T) {
			data := withBlock(block)
			if _, err := ParseConfig(data); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("ParseConfig: %v, want ErrInvalidConfig", err)
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "blackbox.json")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConfig(path); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("LoadConfig: %v, want ErrInvalidConfig", err)
			}
			after, err := os.ReadFile(filepath.Clean(path))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, data) {
				t.Fatalf("the refused file was rewritten:\n%s", after)
			}
			st, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if !st.ModTime().Equal(before.ModTime()) || st.Size() != before.Size() {
				t.Fatalf("the refused file changed: %v %d -> %v %d", before.ModTime(), before.Size(), st.ModTime(), st.Size())
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Fatalf("files left beside the refused file: %v", entries)
			}
		})
	}
}
