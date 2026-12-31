package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCheckUpdateFlagStandsAlone(t *testing.T) {
	if f, err := parseFlags([]string{"--check-update"}); err != nil || !f.checkUpdate {
		t.Fatalf("--check-update alone: %+v, %v", f, err)
	}
	for _, a := range [][]string{{"--check-update", "--demo"}, {"--check-update", "--no-browser"}, {"--quit", "--check-update"}} {
		if _, err := parseFlags(a); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Errorf("%v: want a 'cannot be combined' error, got %v", a, err)
		}
	}
}

// BL-152: a development build (no version stamped, as in tests) has no channel, so it never calls out and the answer is "dev" with exit 2.
func TestBL152RunCheckUpdateDevBuildMakesNoCall(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runCheckUpdate(&out, &errOut, 5*time.Second)
	if code != 2 {
		t.Fatalf("dev build must exit 2, got %d (%s%s)", code, out.String(), errOut.String())
	}
	var st map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &st); err != nil {
		t.Fatalf("output is not one JSON line: %q (%v; %s)", out.String(), err, errOut.String())
	}
	if st["status"] != "dev" {
		t.Fatalf("dev build must answer dev, got %s", out.String())
	}
}
