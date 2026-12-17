// Package overlay shows a person's earlier (per-person) cases in the same list as the shared case store, in place.
//
// On a PC moved from the per-person layout to the shared one, the person's old cases stay in their own Windows folder, sealed for their
// account. The shared store cannot open that folder, but Unravis runs as the person, so it can: a second store opens the old folder with
// their own protector, and this overlay answers every call by whichever store holds the case. Nothing is copied or moved. New cases are made
// in the shared store; the old folder is never written to except by what the person does to those cases (an import, a close, an erase, or
// setting, changing or removing a case's own password). Removing an earlier case's password seals it for the person's Windows account again,
// because the earlier store has no master key of its own.
package overlay

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
)

// ErrEarlierCase is what the move-to-file calls answer for a case that is still in the person's own folder: those cases can be opened, imported into,
// closed and erased in place, but are not archived or freed from here.
var ErrEarlierCase = errors.New("overlay: this case is in your own folder, where it cannot be saved to a file or freed")

// Store is the shared store with the person's earlier store laid over it. Calls that name a case go to the store that holds it; list calls
// join both; calls that make or sweep cases are the shared store's alone.
type Store struct {
	*sqlite.Store // the shared store: everything not overridden below is its own
	old           *sqlite.Store
}

// New overlays old on shared. old may be nil (then Store is just the shared store).
func New(shared, old *sqlite.Store) *Store { return &Store{Store: shared, old: old} }

// Old is the earlier store (nil when there is none).
func (s *Store) Old() *sqlite.Store { return s.old }

// holder is the store that holds id: the earlier one only when the shared one has no folder for it.
func (s *Store) holder(id casestore.CaseID) *sqlite.Store {
	if s.old == nil || !id.Valid() {
		return s.Store
	}
	if _, err := os.Stat(filepath.Join(s.Root(), string(id))); err == nil {
		return s.Store
	}
	if _, err := os.Stat(filepath.Join(s.old.Root(), string(id))); err == nil {
		return s.old
	}
	// A case whose folder is gone but whose index row is still there (a freed archive): whichever store has the row holds it.
	ctx := context.Background()
	if _, err := s.Store.Entry(ctx, id); err != nil {
		if _, oerr := s.old.Entry(ctx, id); oerr == nil {
			return s.old
		}
	}
	return s.Store
}

// IsOld reports whether id is a case held by the earlier store.
func (s *Store) IsOld(id casestore.CaseID) bool { return s.old != nil && s.holder(id) == s.old }

// List joins both stores. The earlier store failing (its folder gone or unreadable) never hides the shared cases.
func (s *Store) List(ctx context.Context) ([]casestore.CaseInfo, error) {
	out, err := s.Store.List(ctx)
	if err != nil || s.old == nil {
		return out, err
	}
	if more, oerr := s.old.List(ctx); oerr == nil {
		out = append(out, more...)
	}
	return out, nil
}

// OldCount is how many cases the earlier store lists now (0 when it cannot be read).
func (s *Store) OldCount(ctx context.Context) int {
	if s.old == nil {
		return 0
	}
	list, err := s.old.List(ctx)
	if err != nil {
		return 0
	}
	return len(list)
}

func (s *Store) Open(ctx context.Context, id casestore.CaseID) (casestore.Case, error) {
	return s.holder(id).Open(ctx, id)
}

func (s *Store) CloseCase(ctx context.Context, id casestore.CaseID) error {
	return s.holder(id).CloseCase(ctx, id)
}

func (s *Store) Erase(ctx context.Context, id casestore.CaseID) error {
	return s.holder(id).Erase(ctx, id)
}

// Sweep erases closed cases of the shared store only. The earlier folder is never swept here: nothing in it is deleted by age.
func (s *Store) Sweep(ctx context.Context, now time.Time) ([]casestore.CaseID, error) {
	return s.Store.Sweep(ctx, now)
}

// Close closes both stores.
func (s *Store) Close() error {
	err := s.Store.Close()
	if s.old != nil {
		if oerr := s.old.Close(); err == nil {
			err = oerr
		}
	}
	return err
}

// casestore.Archiver

func (s *Store) Entry(ctx context.Context, id casestore.CaseID) (casestore.CaseInfo, error) {
	return s.holder(id).Entry(ctx, id)
}

func (s *Store) BeginArchive(ctx context.Context, id casestore.CaseID, believed casestore.State, p casestore.ArchivePending) (casestore.State, error) {
	if s.IsOld(id) {
		return "", ErrEarlierCase
	}
	return s.holder(id).BeginArchive(ctx, id, believed, p)
}

func (s *Store) CommitArchive(ctx context.Context, id casestore.CaseID, f casestore.ArchiveFile) error {
	if s.IsOld(id) {
		return ErrEarlierCase
	}
	return s.holder(id).CommitArchive(ctx, id, f)
}

func (s *Store) AbortArchive(ctx context.Context, id casestore.CaseID, stopped bool) error {
	if s.IsOld(id) {
		return ErrEarlierCase
	}
	return s.holder(id).AbortArchive(ctx, id, stopped)
}

func (s *Store) RestoreInPlace(ctx context.Context, id casestore.CaseID, believed casestore.State) error {
	if s.IsOld(id) {
		return ErrEarlierCase
	}
	return s.holder(id).RestoreInPlace(ctx, id, believed)
}

func (s *Store) BeginFree(ctx context.Context, id casestore.CaseID, believed casestore.State) error {
	if s.IsOld(id) {
		return ErrEarlierCase
	}
	return s.holder(id).BeginFree(ctx, id, believed)
}

func (s *Store) FinishFree(ctx context.Context, id casestore.CaseID) error {
	if s.IsOld(id) {
		return ErrEarlierCase
	}
	return s.holder(id).FinishFree(ctx, id)
}

func (s *Store) AddRestoreLine(ctx context.Context, id casestore.CaseID, l casestore.RestoreLine) error {
	return s.holder(id).AddRestoreLine(ctx, id, l)
}

func (s *Store) AddHistory(ctx context.Context, id casestore.CaseID, kind, detail string) error {
	return s.holder(id).AddHistory(ctx, id, kind, detail)
}

// casestore.CaseKeyer (a case with its own password lives in the store that holds it)

func (s *Store) CaseKey(id casestore.CaseID) (casestore.CaseKeyInfo, error) {
	return s.holder(id).CaseKey(id)
}

func (s *Store) UnlockCase(ctx context.Context, id casestore.CaseID, pass []byte) error {
	return s.holder(id).UnlockCase(ctx, id, pass)
}

func (s *Store) LockCaseKey(id casestore.CaseID) error { return s.holder(id).LockCaseKey(id) }

// The rest of casestore.CaseKeyer names a case too, so it goes to the store that holds it. Without these the embedded shared store
// answered for an earlier case: it has no folder for it (ErrNotFound on set, change and remove) and none of its unlocked key.
func (s *Store) SetCaseKey(ctx context.Context, id casestore.CaseID, pass []byte) error {
	return s.holder(id).SetCaseKey(ctx, id, pass)
}
func (s *Store) ChangeCaseKey(ctx context.Context, id casestore.CaseID, cur, next []byte) error {
	return s.holder(id).ChangeCaseKey(ctx, id, cur, next)
}
func (s *Store) RemoveCaseKey(ctx context.Context, id casestore.CaseID, cur []byte) error {
	return s.holder(id).RemoveCaseKey(ctx, id, cur)
}
func (s *Store) CaseKeyCheck(id casestore.CaseID) (string, error) {
	return s.holder(id).CaseKeyCheck(id)
}

// CaseArchiveKey is the key an archive file is sealed with. An earlier case is never archived (BeginArchive refuses it), so it has none here.
func (s *Store) CaseArchiveKey(id casestore.CaseID) (casestore.FileKey, string, error) {
	if s.IsOld(id) {
		return casestore.FileKey{}, "", ErrEarlierCase
	}
	return s.holder(id).CaseArchiveKey(id)
}
func (s *Store) CaseProtectors(id casestore.CaseID) casestore.ProtectorLookup {
	return s.holder(id).CaseProtectors(id)
}

func (s *Store) LockAllCaseKeys() {
	s.Store.LockAllCaseKeys()
	if s.old != nil {
		s.old.LockAllCaseKeys()
	}
}

// casestore.Lifecycle

func (s *Store) ReopenCase(ctx context.Context, id casestore.CaseID) error {
	return s.holder(id).ReopenCase(ctx, id)
}

func (s *Store) SetMark(ctx context.Context, id casestore.CaseID, mark string) error {
	return s.holder(id).SetMark(ctx, id, mark)
}

func (s *Store) Mark(ctx context.Context, id casestore.CaseID) (string, error) {
	return s.holder(id).Mark(ctx, id)
}

// The master-key re-wrap reads and moves a case's key file in the store that holds the case (the server asks through these three).

func (s *Store) CaseKind(id casestore.CaseID) (string, error) { return s.holder(id).CaseKind(id) }

func (s *Store) Rewrap(ctx context.Context, id casestore.CaseID) error {
	return s.holder(id).Rewrap(ctx, id)
}

func (s *Store) NeedsRewrap(id casestore.CaseID) bool { return s.holder(id).NeedsRewrap(id) }

var (
	_ casestore.Store     = (*Store)(nil)
	_ casestore.Archiver  = (*Store)(nil)
	_ casestore.CaseKeyer = (*Store)(nil)
	_ casestore.Lifecycle = (*Store)(nil)
)
