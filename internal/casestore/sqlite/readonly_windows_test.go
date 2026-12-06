//go:build windows

package sqlite

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
)

// A root that is a junction is refused, and nothing is written through it.
func TestNewReadOnlyRefusesJunctionRoot(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "cases")
	junction(t, link, target)
	_, err := NewReadOnly(Options{Root: link, Protector: storetest.RandomProtector()})
	if !errors.Is(err, casestore.ErrReparsePoint) {
		t.Fatalf("NewReadOnly with a junction root = %v, want ErrReparsePoint", err)
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Fatalf("something was written through the junction: %d entries", len(entries))
	}
}

// With no Protector the machine-scope DPAPI protector is used, and no master key lookup or legacy check is ever set.
func TestNewReadOnlyDefaultsToTheMachineProtector(t *testing.T) {
	r, err := NewReadOnly(Options{Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if r.s.opt.Protector == nil {
		t.Fatal("no default protector")
	}
	if r.s.opt.Protectors != nil || r.s.opt.LegacyCheck != nil {
		t.Fatal("a master key lookup or a legacy check was set")
	}
}
