//go:build windows

package bbredis

import (
	"os"
	"testing"
)

func TestBL1520ProcessListGivesTheSameCreationTimeAsTheHandle(t *testing.T) {
	pid := uint32(os.Getpid()) //nolint:gosec // G115: the pid is a small positive number
	own, err := openOwnerProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = own.Close() }()
	want, _, err := own.Times()
	if err != nil {
		t.Fatal(err)
	}
	got, running, err := listedProcess(pid)
	if err != nil || !running || got != want {
		t.Fatalf("listed = %d %v %v, want %d", got, running, err, want)
	}
}
