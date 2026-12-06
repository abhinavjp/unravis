package guard

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestWithDefaultsFillsEveryZeroField(t *testing.T) {
	got := Limits{}.WithDefaults()
	want := Limits{
		MemoryBytes: 256 << 20,
		GCSoftBytes: 192 << 20,
		MaxReaders:  2,
		BusyWait:    10 * time.Second,
		SlotPrefix:  `Global\unravis-ops-slot`,
	}
	if got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
	if uint64(got.GCSoftBytes) >= got.MemoryBytes {
		t.Fatal("GC soft limit must be below the job wall")
	}
}

func TestWithDefaultsKeepsGivenValues(t *testing.T) {
	in := Limits{MemoryBytes: 512 << 20, GCSoftBytes: 100 << 20, MaxReaders: 1, BusyWait: 300 * time.Millisecond, SlotPrefix: "x"}
	if got := in.WithDefaults(); got != in {
		t.Fatalf("WithDefaults changed explicit values: %+v", got)
	}
}

func TestWithDefaultsKeepsGCBelowASmallWall(t *testing.T) {
	got := Limits{MemoryBytes: 128 << 20}.WithDefaults()
	if uint64(got.GCSoftBytes) >= got.MemoryBytes {
		t.Fatalf("GC limit %d is not below wall %d", got.GCSoftBytes, got.MemoryBytes)
	}
	if err := got.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRefusesGCAtOrAboveTheWall(t *testing.T) {
	bad := Limits{MemoryBytes: 100 << 20, GCSoftBytes: 100 << 20}.WithDefaults()
	if err := bad.validate(); err == nil {
		t.Fatal("GCSoftBytes == MemoryBytes must be refused")
	}
	if err := (Limits{MaxReaders: 99}.WithDefaults()).validate(); err == nil {
		t.Fatal("MaxReaders 99 must be refused")
	}
}

func TestErrBusyText(t *testing.T) {
	if ErrBusy.Error() != "guard: all reader slots are taken" {
		t.Fatalf("ErrBusy text = %q", ErrBusy.Error())
	}
}

func TestOpenSharedMissingFileIsNotExist(t *testing.T) {
	_, err := OpenShared(filepath.Join(t.TempDir(), "nope"))
	if !os.IsNotExist(err) {
		t.Fatalf("err = %v, want a not-exist error", err)
	}
}

func TestEnterIsANoOpOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows applies the real guard; see guard_windows_test.go")
	}
	rep, leave, err := Enter(context.Background(), Limits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	leave()
	leave()
	if rep.Slot != -1 || rep.Job || rep.BackgroundIO || rep.BelowNormalCPU || rep.ParentWatched || rep.Abandoned || len(rep.Degraded) != 0 {
		t.Fatalf("report = %+v, want Slot -1 and nothing applied", rep)
	}
}
