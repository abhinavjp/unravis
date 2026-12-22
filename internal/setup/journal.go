package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// UndoKind names how an action is undone. The journal stores kinds and data, never code, so a run that was cut off (power loss, a
// killed process) is undone by the next run from the file alone.
type UndoKind string

const (
	UndoRemoveFile  UndoKind = "remove-file"  // a file setup created: delete it
	UndoRestoreFile UndoKind = "restore-file" // a file setup replaced: put the backup back
	UndoRemoveDir   UndoKind = "remove-dir"   // a folder setup created: remove it when empty
	UndoRemoveTree  UndoKind = "remove-tree"  // a working folder setup created (staging, backup): remove it with what is in it
	UndoRegValue    UndoKind = "reg-value"    // a registry value setup set: put the old value back, or delete it
	UndoRegKey      UndoKind = "reg-key"      // a registry key setup created: delete it
	UndoPathEntry   UndoKind = "path-entry"   // a PATH entry setup added: remove only that entry
	UndoSvcDelete   UndoKind = "svc-delete"   // a service setup created: stop and delete it
	UndoSvcStart    UndoKind = "svc-start"    // a service setup stopped: start it again
	UndoSvcStop     UndoKind = "svc-stop"     // a service setup started: stop it (before its old program is put back)
	UndoSvcConfig   UndoKind = "svc-config"   // a service setup changed: put the old program and arguments back
	UndoFwRemove    UndoKind = "fw-remove"    // a firewall rule setup added: remove it
	UndoFwRestore   UndoKind = "fw-restore"   // a firewall rule setup replaced: put the old one back
	UndoSDDL        UndoKind = "sddl"         // permissions setup changed: put the old ones back
	UndoBlackbox    UndoKind = "blackbox"     // the Blackbox setup installed: remove service, settings, key and new recordings
)

// Undo is one journal entry: what an action is about to do and how to take it back. It is written before the action runs.
type Undo struct {
	Step string   `json:"step"`
	Kind UndoKind `json:"kind"`
	// Note says in plain words what the action does, for the log ("service created: delete service UnravisKeeper").
	Note   string `json:"note"`
	Path   string `json:"path,omitempty"`
	Backup string `json:"backup,omitempty"`
	SDDL   string `json:"sddl,omitempty"`
	Root   Root   `json:"root,omitempty"`
	Key    string `json:"key,omitempty"`
	Name   string `json:"name,omitempty"`
	// Old is the registry value before (nil: there was none). OldDWORD marks a DWORD value.
	Old      *string `json:"old,omitempty"`
	OldDWORD *uint32 `json:"oldDword,omitempty"`
	// OldMulti marks a REG_MULTI_SZ value (a list of text).
	OldMulti *[]string     `json:"oldMulti,omitempty"`
	Service  *ServiceSpec  `json:"service,omitempty"`
	Rule     *FirewallRule `json:"rule,omitempty"`
	// Existed says the recordings folder was there before the Blackbox install (then no recording is deleted on undo).
	Existed bool `json:"existed,omitempty"`
	// Dir is the Blackbox program folder; DirCreated says setup made it.
	Dir        string `json:"dir,omitempty"`
	DirCreated bool   `json:"dirCreated,omitempty"`
	// Kept names the files of Dir that were already there before the install: the undo leaves them to their restore-file entries.
	Kept []string `json:"kept,omitempty"`
}

// JournalFile is the journal on disk.
type JournalFile struct {
	Op      Op        `json:"op"`
	Version string    `json:"version"`
	Started time.Time `json:"started"`
	Undos   []Undo    `json:"undos"`
	// Committed says the run finished and the journal only waits to be deleted. A journal marked so is never replayed.
	Committed bool `json:"committed,omitempty"`
}

// Journal is the write-ahead list of what a run did. Every Record is on disk before the action it describes runs.
type Journal struct {
	path string
	f    JournalFile
	// remove and rename stand for os.Remove and os.Rename (tests replace them to simulate a locked file).
	remove func(string) error
	rename func(string, string) error
	// w, when set, makes every write create the file with an explicit owner and list (the machine journal); nil writes as the person.
	w *journalWriter
}

// journalWriter makes the journal file itself: with sddl as owner and list, in the create call, through sec. The machine journal is
// read back by ReadFileProven, which accepts only the system or the Administrators group as owner. A file made by os.WriteFile gets
// the default owner of the process token, which is not always that group (UAC off, the built-in Administrator account, a policy that
// makes the creator the owner), so the writer sets it instead of hoping.
type journalWriter struct {
	sec  FileSecurity
	sddl string
}

func (j *Journal) removeFile(p string) error {
	if j.remove != nil {
		return j.remove(p)
	}
	return os.Remove(p)
}

func (j *Journal) renameFile(from, to string) error {
	if j.rename != nil {
		return j.rename(from, to)
	}
	return os.Rename(from, to)
}

// JournalName is the journal's file name.
const JournalName = "journal.json"

// MachineJournalDir is where an elevated run keeps its journal: a folder under ProgramData that only administrators can change.
func MachineJournalDir(d Dirs) string { return filepath.Join(d.ProgramData, MachineJournalFolder) }

// UserJournalDir is where a run without administrator rights keeps its journal.
func UserJournalDir(d Dirs) string { return filepath.Join(d.LocalAppData, MachineJournalFolder) }

// NewJournal starts a journal at path, written as the person. A journal already there is an earlier run that did not finish: the
// caller rolls it back first.
func NewJournal(path string, op Op, version string, now time.Time) (*Journal, error) {
	return NewJournalWith(path, op, version, now, LoadJournal, nil)
}

// NewJournalWith is NewJournal with the two things the elevated run changes. load reads a journal already at path (it must return
// os.ErrNotExist when there is none, and any other error means "there is one that cannot be used", which refuses the new journal).
// w, when not nil, makes the journal file with an explicit owner and list (see journalWriter); nil writes it as the person.
func NewJournalWith(path string, op Op, version string, now time.Time, load func(string) (*Journal, error), w *journalWriter) (*Journal, error) {
	old, lerr := load(path)
	switch {
	case errors.Is(lerr, os.ErrNotExist):
	case lerr != nil || !old.f.Committed:
		// The journal of a run that finished (it could not be deleted) is not a run to roll back; it is simply replaced.
		return nil, fmt.Errorf("an earlier setup left a journal at %s", path)
	}
	j := &Journal{path: path, f: JournalFile{Op: op, Version: version, Started: now}, w: w}
	return j, j.save()
}

// Record writes u to the journal before its action runs.
func (j *Journal) Record(u Undo) error {
	j.f.Undos = append(j.f.Undos, u)
	if err := j.save(); err != nil {
		j.f.Undos = j.f.Undos[:len(j.f.Undos)-1]
		return fmt.Errorf("could not write the setup journal: %w", err)
	}
	return nil
}

// Undos returns the entries in the order they were written.
func (j *Journal) Undos() []Undo { return append([]Undo(nil), j.f.Undos...) }

// Path is the journal file.
func (j *Journal) Path() string { return j.path }

// Close deletes the journal: the run is finished (or fully undone).
func (j *Journal) Close() error {
	err := j.removeFile(j.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Commit retires the journal of a run that finished, before anything a rollback needs is removed. It first marks the journal as
// committed (one atomic write), so even a journal that cannot be deleted is never replayed; then it deletes it, trying again briefly
// (antivirus and indexers hold files for a moment), then moves it aside. gone says the journal file is no longer there under its name.
// An error means the journal is neither marked nor removed: the run is not committed and the caller must roll it back.
func (j *Journal) Commit(sleep func(time.Duration)) (gone bool, err error) {
	j.f.Committed = true
	markErr := j.save()
	if markErr != nil {
		j.f.Committed = false
	}
	var rmErr error
	for i := 0; i < 5; i++ {
		if i > 0 && sleep != nil {
			sleep(time.Duration(i) * 100 * time.Millisecond)
		}
		if rmErr = j.Close(); rmErr == nil {
			return true, nil
		}
	}
	if mvErr := j.renameFile(j.path, j.path+".done"); mvErr == nil {
		return true, nil
	}
	if markErr == nil {
		return false, nil
	}
	return false, fmt.Errorf("the setup journal could neither be deleted (%v) nor marked as finished (%v)", rmErr, markErr)
}

func (j *Journal) save() error {
	data, err := json.MarshalIndent(j.f, "", " ")
	if err != nil {
		return err
	}
	tmp := j.path + ".tmp"
	if j.w != nil {
		// The file is made new, with its owner and list in the create call. The rename keeps them: a file moved within a folder keeps
		// its own security descriptor.
		// A temp file left by a write that was cut off is cleared; anything else in its place (a folder, a link) is not ours to remove.
		if fi, err := os.Lstat(tmp); err == nil {
			if !fi.Mode().IsRegular() {
				return fmt.Errorf("%s is not a plain file, so the journal cannot be written", tmp)
			}
			if err := os.Remove(tmp); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := j.w.sec.CreateFileSDDL(tmp, j.w.sddl, data); err != nil {
			return err
		}
	} else if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, j.path)
}

// maxJournalBytes is the most a journal may hold when it is read through a proven handle. It equals the app's own limit in
// internal/update/journalpending.go, so the two never disagree about what is too large.
const maxJournalBytes = 8 << 20

// LoadJournal reads a journal left by a run that did not finish. It returns os.ErrNotExist when there is none.
func LoadJournal(path string) (*Journal, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseJournal(data, path)
}

// ParseJournal turns the bytes of the journal file at path into a journal. It reads nothing from disk, so the caller decides how the
// bytes were read (LoadJournal by path, or a proven handle).
func ParseJournal(data []byte, path string) (*Journal, error) {
	var f JournalFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("the setup journal at %s cannot be read: %w", path, err)
	}
	return &Journal{path: path, f: f}, nil
}

// Rollback undoes the entries newest first. It never stops at a failed undo: it carries on and returns what could not be put back,
// in plain words, for the Failed screen and the log. report is told about each undo.
func Rollback(sys *System, undos []Undo, report func(u Undo, err error)) (left []string) {
	for i := len(undos) - 1; i >= 0; i-- {
		u := undos[i]
		err := undoOne(sys, u)
		if report != nil {
			report(u, err)
		}
		if err != nil {
			left = append(left, fmt.Sprintf("%s (%v)", leftText(u), err))
		}
	}
	return left
}

// leftText says what is left when an undo fails.
func leftText(u Undo) string {
	switch u.Kind {
	case UndoRemoveFile, UndoRestoreFile:
		return "File " + u.Path
	case UndoRemoveDir, UndoRemoveTree:
		return "Folder " + u.Path
	case UndoRegValue:
		return fmt.Sprintf("Registry value %s\\%s\\%s", u.Root, u.Key, u.Name)
	case UndoRegKey:
		return fmt.Sprintf("Registry key %s\\%s", u.Root, u.Key)
	case UndoPathEntry:
		return "PATH entry " + u.Path
	case UndoSvcDelete, UndoSvcStart, UndoSvcStop, UndoSvcConfig:
		return "Service " + u.Name
	case UndoFwRemove, UndoFwRestore:
		return "Firewall rule " + u.Name
	case UndoSDDL:
		return "Permissions of " + u.Path
	case UndoBlackbox:
		return "Blackbox service " + blackbox.ServiceName
	}
	return u.Note
}

// asideSuffix names a file that could not be deleted (a program that is running, a scanner holding it) and was moved out of the way.
const asideSuffix = ".undo-old"

// removeOrAside deletes path. A file that cannot be deleted because it is in use (Windows lets a running program be renamed, not
// deleted) is renamed to path+asideSuffix instead, so what the journal puts back can take its place. That is what makes
// `unravis-setup.exe --recover` able to put back unravis-setup.exe, the very file it runs from. The moved file is removed the next
// time it is in the way (and by the next install, which clears the folder's leftovers).
func removeOrAside(path string) error {
	err := os.Remove(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	aside := path + asideSuffix
	_ = os.Remove(aside) // an earlier one, now unused
	if rerr := os.Rename(path, aside); rerr != nil {
		return err
	}
	return nil
}

func undoOne(sys *System, u Undo) error {
	switch u.Kind {
	case UndoRemoveFile:
		return removeOrAside(u.Path)
	case UndoRestoreFile:
		if _, err := os.Stat(u.Backup); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil // the action never moved the file away
			}
			return err
		}
		if err := removeOrAside(u.Path); err != nil {
			return err
		}
		return os.Rename(u.Backup, u.Path)
	case UndoRemoveDir:
		err := os.Remove(u.Path)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if ents, rerr := os.ReadDir(u.Path); rerr == nil && len(ents) > 0 {
			names := make([]string, 0, len(ents))
			for _, e := range ents {
				names = append(names, e.Name())
			}
			return fmt.Errorf("it holds files setup did not put there: %s", strings.Join(names, ", "))
		}
		return err
	case UndoRemoveTree:
		return os.RemoveAll(u.Path)
	case UndoRegValue:
		switch {
		case u.OldDWORD != nil:
			return sys.Reg.SetDWORD(u.Root, u.Key, u.Name, *u.OldDWORD)
		case u.Old != nil:
			return sys.Reg.SetString(u.Root, u.Key, u.Name, *u.Old)
		case u.OldMulti != nil:
			return sys.Reg.SetStrings(u.Root, u.Key, u.Name, *u.OldMulti)
		}
		if ok, _ := sys.Reg.KeyExists(u.Root, u.Key); !ok {
			return nil
		}
		// No old value: the undo is "not there", so a value that is already gone is done.
		if err := sys.Reg.DeleteValue(u.Root, u.Key, u.Name); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		return nil
	case UndoRegKey:
		return sys.Reg.DeleteKey(u.Root, u.Key)
	case UndoPathEntry:
		// Only our entry goes; the old string is never put back, so a PATH change by another installer in between is kept.
		if _, err := sys.Env.RemovePathEntry(u.Root, u.Path); err != nil {
			return err
		}
		_ = sys.Env.BroadcastEnvChange()
		return nil
	case UndoSvcDelete:
		st, err := sys.Svc.State(u.Name)
		if err != nil {
			return err
		}
		if st == blackbox.SvcNotInstalled {
			return nil
		}
		if _, err := sys.stopService(u.Name); err != nil {
			return err
		}
		return sys.Svc.Delete(u.Name)
	case UndoSvcStart:
		st, err := sys.Svc.State(u.Name)
		if err != nil || st == blackbox.SvcNotInstalled {
			return err
		}
		return sys.startService(u.Name)
	case UndoSvcStop:
		_, err := sys.stopService(u.Name)
		return err
	case UndoSvcConfig:
		if u.Service == nil {
			return nil
		}
		return sys.Svc.SetConfig(*u.Service)
	case UndoFwRemove:
		if _, err := sys.FW.Get(u.Name); errors.Is(err, ErrNotFound) {
			return nil
		}
		return sys.FW.Remove(u.Name)
	case UndoFwRestore:
		if u.Rule == nil {
			return nil
		}
		if err := sys.FW.Remove(u.Name); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		return sys.FW.Add(*u.Rule)
	case UndoSDDL:
		if _, err := os.Stat(u.Path); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return sys.Sec.SetSDDL(u.Path, u.SDDL)
	case UndoBlackbox:
		return undoBlackbox(sys, u)
	}
	return fmt.Errorf("unknown journal entry %q", u.Kind)
}

// undoBlackbox takes back a Blackbox install: the service, the read key hash, the settings and the program copy, and the recordings the
// service wrote, but only when setup made the recordings folder (recordings that were there before are never touched). Files that were
// in the program folder before are not deleted here: their restore-file entries (journalled before this one) put the old copies back.
func undoBlackbox(sys *System, u Undo) error {
	var errs []error
	if st, err := sys.Svc.State(blackbox.ServiceName); err != nil {
		errs = append(errs, err)
	} else if st != blackbox.SvcNotInstalled {
		if _, err := sys.stopService(blackbox.ServiceName); err != nil {
			errs = append(errs, err)
		} else if err := sys.Svc.Delete(blackbox.ServiceName); err != nil {
			errs = append(errs, err)
		}
	}
	kept := map[string]bool{}
	for _, n := range u.Kept {
		kept[n] = true
	}
	for _, name := range []string{blackbox.KeyFileName, blackbox.ConfigFileName, blackbox.ConfigFileName + ".bak", blackbox.ConfigFileName + blackbox.LastKnownGoodSuffix, blackbox.InstalledExeName} {
		if kept[name] {
			continue
		}
		if err := os.Remove(filepath.Join(u.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if u.DirCreated {
		_ = os.Remove(u.Dir)
	}
	if !u.Existed && u.Path != "" {
		if _, err := blackbox.RemoveRecordings(u.Path); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
