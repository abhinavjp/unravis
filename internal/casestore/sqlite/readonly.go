package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/sealedfile"
)

// ReadOnly lists and describes cases with no database open and no write of any kind.
//
// It exists for the one-shot ops reader (docs/ops/OPS-READER-SPEC.md), which runs as another account and must never change an owner's case
// folder. New cannot be used for that: it makes the root (MkdirAll) and REWRITES its folder ACL (SecureDir). NewReadOnly does neither.
//
// What it uses, and why none of it writes (a test, TestReadOnlyWritesNothing, proves it on a real tree):
//   - Store.List: os.ReadDir of the root, and per case folder listRow = Lstat of the erase marker and of the key wrap, a read of the
//     wrap header (wrapEnding), FileKind of case.key and manifest.dat (header read), readManifest (a read) and, for the cases with no
//     folder, missingRows = indexedIDs (ReadDir) + readIndex (a read).
//   - Store.Entry: Stat of the folder, listRow, readManifest, or readIndex.
//
// None of them takes a folder lock, makes a file, heals a half re-wrap or builds an index. What it leaves out on purpose: Open (database,
// folder lock, heal, index builds), the per-case key cache (s.ck stays empty, so a case with its own key is always locked) and the master
// key lookup (Options.Protectors stays nil, so a master-key case is always locked).
type ReadOnly struct{ s *Store }

// NewReadOnly prepares a read-only view of the cases folder opt.Root. It never makes the folder and never changes an ACL or a file.
// opt.Root must already exist as a plain folder (no link or reparse point from the volume root down): if it does not, the error is
// casestore.ErrNotFound; a link is casestore.ErrReparsePoint. opt.Protector defaults to the machine-scope DPAPI protector
// (sealedfile.LocalMachine), which any account on this PC can unseal. opt.Protectors and opt.LegacyCheck are ignored (set to nil): the
// reader holds no master key and applies no legacy rule it cannot decide.
func NewReadOnly(opt Options) (*ReadOnly, error) {
	if opt.Root == "" {
		return nil, fmt.Errorf("%w: case store root is required", ErrInvalid)
	}
	root, err := filepath.Abs(opt.Root)
	if err != nil {
		return nil, err
	}
	if opt.Protector == nil {
		p, err := sealedfile.LocalMachine()
		if err != nil {
			return nil, err
		}
		opt.Protector = p
	}
	opt.Protectors, opt.LegacyCheck, opt.LegacyDone, opt.OnErase, opt.NewCaseKind = nil, nil, nil, nil, nil
	if opt.Now == nil {
		opt.Now = time.Now
	}
	fi, err := os.Lstat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, casestore.ErrNotFound
		}
		return nil, err
	}
	// Lstat first: RejectReparse skips a component that does not exist, and a link as the last component must not be followed.
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return nil, casestore.ErrReparsePoint
	}
	if err := casestore.RejectReparse(filepath.VolumeName(root)+string(filepath.Separator), root); err != nil {
		return nil, err
	}
	// Built as a literal, as New does, WITHOUT its MkdirAll and SecureDir (or any other call that writes). The zero
	// value of ck (an empty key cache) is what a store with no unlocked case key has.
	return &ReadOnly{s: &Store{opt: opt, root: root, open: map[casestore.CaseID]*caseState{}, erasing: map[casestore.CaseID]bool{}}}, nil
}

// List is Store.List: every case folder and every record whose folder is gone, oldest first.
func (r *ReadOnly) List(ctx context.Context) ([]casestore.CaseInfo, error) { return r.s.List(ctx) }

// Entry is Store.Entry: the record of one case without opening its database. A case with its own key (locked here, always) is
// casestore.ErrCaseLocked. A case that has neither a folder nor a record is casestore.ErrNotFound.
func (r *ReadOnly) Entry(ctx context.Context, id casestore.CaseID) (casestore.CaseInfo, error) {
	return r.s.Entry(ctx, id)
}

// Kinds says which protector sealed case.key and which sealed manifest.dat of the case folder, from the first bytes of each file ("" when
// the file is missing or not understood). It reads two headers and nothing else. An id that is not a case id gives "", "".
func (r *ReadOnly) Kinds(id casestore.CaseID) (key, manifest string) {
	if !validID(id) {
		return "", ""
	}
	dir, err := r.s.caseDir(id)
	if err != nil {
		return "", ""
	}
	if k, err := casestore.FileKind(filepath.Join(dir, keyName)); err == nil {
		key = k
	}
	if k, err := casestore.FileKind(filepath.Join(dir, manifestName)); err == nil {
		manifest = k
	}
	return key, manifest
}
