package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseDoctorOnly(t *testing.T) {
	got, err := parseDoctorOnly(" host-service , recording , host-service ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != "host-service" || got[1] != "recording" {
		t.Fatalf("got=%v, want [host-service recording]", got)
	}

	bad := []string{
		"",
		"   ",
		"unknown-id",
		"host-service,,recording",
		"host-service,",
		strings.Repeat("host-service,", 12) + "recording",
	}
	for _, raw := range bad {
		if _, err := parseDoctorOnly(raw); err == nil {
			t.Errorf("parseDoctorOnly(%q) succeeded, want error", raw)
		}
	}
}

func TestRunDoctorArgsBadOnlyExits2WithoutOutput(t *testing.T) {
	var out bytes.Buffer
	code := runDoctorArgs("", deps{}, answer{out: &out}, []string{"--only", "not-a-check"})
	if code != 2 {
		t.Fatalf("code=%d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no partial output on stdout, got %q", out.String())
	}
}
