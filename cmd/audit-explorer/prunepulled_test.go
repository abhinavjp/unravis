package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrunePulledDryRunFlagStandsAlone(t *testing.T) {
	if f, err := parseFlags([]string{"--prune-pulled-dry-run"}); err != nil || !f.prunePulledDryRun {
		t.Fatalf("alone: %+v, %v", f, err)
	}
	for _, a := range [][]string{{"--prune-pulled-dry-run", "--demo"}, {"--quit", "--prune-pulled-dry-run"}, {"--prune-pulled-dry-run", "--no-browser"}} {
		if _, err := parseFlags(a); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Errorf("%v: want a 'cannot be combined' error, got %v", a, err)
		}
	}
}

func TestPrintPrunePlanDeletesNothing(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	old := now.Add(-30 * 24 * time.Hour)
	var dirs []string
	for _, job := range []string{"job-0000000000000001", "job-0000000000000002"} {
		dir := filepath.Join(root, "srv-aaaaaaaaaaaaaaaaaaaaaaaa", job)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "a.log")
		if err := os.WriteFile(file, make([]byte, 2048), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{file, dir} {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
		dirs = append(dirs, dir)
	}
	keep := func() ([]string, error) { return []string{dirs[1]}, nil }

	var out, errOut bytes.Buffer
	if code := printPrunePlan(&out, &errOut, root, keep, now); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"REMOVE", "KEEP", "2.0 KiB", "age 30d", "a saved Blackbox", "would remove 1 folders (2048 bytes), kept 1", "nothing is deleted"} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	for _, d := range dirs {
		if _, err := os.Stat(d); err != nil {
			t.Fatalf("dry run removed %s", d)
		}
	}
}

func TestPrintPrunePlanBadRootExitsTwo(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := printPrunePlan(&out, &errOut, "relative", nil, time.Now()); code != 2 || errOut.Len() == 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 3 << 20: "3.0 MiB", 5 << 30: "5.0 GiB"} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}
