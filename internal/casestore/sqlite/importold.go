package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/sealedfile"
)

// copiedFromName is the note inside a copied case's folder: the id of the earlier case it was copied from. It holds no secret (the id is
// the old folder's name) and lets a second run skip what an earlier one copied.
const copiedFromName = "copied-from.txt"

var oldFolderName = regexp.MustCompile(`^[a-z2-7]{26}$`)

// OldCaseResult is the outcome for one case in the earlier folder.
type OldCaseResult struct {
	OldID  string // the earlier folder's name
	NewID  string // the new case, when copied
	Title  string
	Status string // OldCopied, OldAlready or OldSkipped
	Reason string // for OldSkipped: a plain sentence
}

const (
	OldCopied  = "copied"
	OldAlready = "already"
	OldSkipped = "skipped"
)

// ImportOldCases copies the cases in oldRoot (a person's earlier case folder, sealed for them alone) into this store as new cases. The old
// folder is only read; nothing there is changed or deleted. oldProt unseals the old keys and manifests. A case sealed with its own key or
// the master key is skipped (its key is not the person's Windows account), and so is one that does not open: the result says why. A case
// copied by an earlier run is not copied again.
func (s *Store) ImportOldCases(ctx context.Context, oldRoot string, oldProt sealedfile.Protector) ([]OldCaseResult, error) {
	entries, err := os.ReadDir(oldRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	done := s.copiedFrom()
	var out []OldCaseResult
	for _, e := range entries {
		if !e.IsDir() || !oldFolderName.MatchString(e.Name()) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		r := OldCaseResult{OldID: e.Name()}
		if done[e.Name()] {
			r.Status = OldAlready
			out = append(out, r)
			continue
		}
		r.Title, r.NewID, r.Reason = s.importOne(ctx, filepath.Join(oldRoot, e.Name()), e.Name(), oldProt)
		if r.NewID != "" {
			r.Status = OldCopied
		} else {
			r.Status = OldSkipped
		}
		out = append(out, r)
	}
	return out, nil
}

// copiedFrom lists the earlier case ids that cases in this store were copied from.
func (s *Store) copiedFrom() map[string]bool {
	seen := map[string]bool{}
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return seen
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.root, e.Name(), copiedFromName))
		if err != nil {
			continue // not a copy, or a folder this account cannot read
		}
		seen[strings.TrimSpace(string(b))] = true
	}
	return seen
}

func (s *Store) importOne(ctx context.Context, dir, oldID string, oldProt sealedfile.Protector) (title, newID, reason string) {
	if k, err := casestore.FileKind(filepath.Join(dir, keyName)); err != nil {
		return "", "", "The case's key file is missing or unreadable."
	} else if k != casestore.KindDPAPI {
		// Its title is sealed with that key too, so name it by its code.
		return "Case locked with its own password (code " + oldID[:8] + ")", "", "A case locked with its own password cannot be copied without that password. It is still safe in your own folder."
	}
	if _, err := os.Stat(filepath.Join(dir, dbName)); err != nil {
		return "", "", "The case's database is missing."
	}
	look := func(kind string) (sealedfile.Protector, error) {
		if kind == casestore.KindDPAPI {
			return oldProt, nil
		}
		return nil, ErrLocked
	}
	keys, _, err := casestore.ReadKeyFileAny(filepath.Join(dir, keyName), look)
	if err != nil {
		return "", "", "Windows would not unseal this case for the signed-in account."
	}
	defer keys.Zero()
	if keys.CaseID != oldID {
		return "", "", "The case's key file belongs to a different case."
	}
	man, err := readManifest(dir, oldProt)
	if err != nil || man.CaseID != oldID {
		return "", "", "The case's list entry could not be read."
	}
	kind := s.newKind()
	base, err := s.lookup(kind)
	if err != nil || base == nil {
		return "", "", "This PC's case store is locked. Unlock it with your master key first."
	}
	info, err := casestore.ImportCaseFolder(ctx, importAdapter{s}, kind, base, filepath.Join(dir, dbName), keys, man.Title)
	if err != nil {
		return man.Title, "", "The copy did not complete, so nothing was added."
	}
	// Written last: a copy cut short before this leaves a case the next run copies again, never a half-copied one marked as done.
	note := filepath.Join(s.root, string(info.ID), copiedFromName)
	if err := os.WriteFile(note, []byte(oldID+"\n"), 0o600); err != nil {
		_ = s.Erase(context.WithoutCancel(ctx), info.ID)
		return man.Title, "", "The copy did not complete, so nothing was added."
	}
	return man.Title, string(info.ID), ""
}

// importAdapter makes Store a casestore.RestoreStore. Create is the store's own: nothing opens the new case until the copy is in place, and
// it does not start the retention clock, so a copied investigation is not erased as if it were finished.
type importAdapter struct{ *Store }

func (a importAdapter) Root() string { return a.Store.root }

// OldCasesLeft counts the case folders in oldRoot that can be copied and that no case in this store was copied from yet. It lists folder names only: nothing is
// opened or unsealed.
func (s *Store) OldCasesLeft(oldRoot string) int {
	entries, err := os.ReadDir(oldRoot)
	if err != nil {
		return 0
	}
	done := s.copiedFrom()
	n := 0
	for _, e := range entries {
		if !e.IsDir() || !oldFolderName.MatchString(e.Name()) || done[e.Name()] {
			continue
		}
		// A case with its own password or a master key cannot be copied, so it is not offered.
		if k, err := casestore.FileKind(filepath.Join(oldRoot, e.Name(), keyName)); err == nil && k != casestore.KindDPAPI {
			continue
		}
		n++
	}
	return n
}
