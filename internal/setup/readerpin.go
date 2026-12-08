package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"api-audit-explorer/internal/datadir"
)

// The installer's record of the AI reader (OPS-R4B-I1). For a per-machine install, setup writes under the same HKLM key as the shared
// folder record (datadir.AnchorKey) three values that name the installed command line program (bin\unravis.exe), its SHA-256 and the
// SHA-256 thumbprint of the leaf certificate that signed it. The key keeper serves ops.read only to a SYSTEM process that is that program;
// it reads them with datadir.ReadReaderPin and trusts them only while datadir.ReaderPin.Validate accepts them. The step runs at install,
// upgrade and repair (an update replaces the program, so the record is rewritten) and the uninstall removes the values. A problem here is
// reported to the person but never fails the install: the app works, only the AI reader is refused.

// ReaderPinReader reads the installer's record of the AI reader through reg exactly the way datadir.ReadReaderPin reads it from the real
// registry: the path and hash must be REG_SZ, the signers REG_MULTI_SZ, a missing key or value is datadir.ErrNoReaderPin, and the record
// carries the key's own owner and access list. Tests use it to send what setup wrote through datadir.ReaderPin.Validate.
func ReaderPinReader(reg Registry) func() (datadir.ReaderPin, error) {
	return func() (datadir.ReaderPin, error) {
		var p datadir.ReaderPin
		ok, err := reg.KeyExists(HKLM, AnchorKey)
		if err != nil {
			return p, err
		}
		if !ok {
			return p, datadir.ErrNoReaderPin
		}
		for _, v := range []struct {
			name string
			into *string
		}{{datadir.ReaderPathValue, &p.Path}, {datadir.ReaderSHA256Value, &p.SHA256}} {
			s, err := reg.GetString(HKLM, AnchorKey, v.name)
			switch {
			case errors.Is(err, ErrNotFound):
				return datadir.ReaderPin{}, datadir.ErrNoReaderPin
			case errors.Is(err, ErrWrongType):
				return datadir.ReaderPin{}, fmt.Errorf("%s is not a plain text value", v.name)
			case err != nil:
				return datadir.ReaderPin{}, err
			}
			*v.into = s
		}
		signers, err := reg.GetStrings(HKLM, AnchorKey, datadir.ReaderSignersValue)
		switch {
		case errors.Is(err, ErrNotFound):
			return datadir.ReaderPin{}, datadir.ErrNoReaderPin
		case errors.Is(err, ErrWrongType):
			return datadir.ReaderPin{}, fmt.Errorf("%s is not a list value", datadir.ReaderSignersValue)
		case err != nil:
			return datadir.ReaderPin{}, err
		}
		p.Signers = signers
		sec, err := reg.KeySecurity(HKLM, AnchorKey)
		if err != nil {
			return datadir.ReaderPin{}, err
		}
		p.Security = sec
		return p, nil
	}
}

// hashFile is the lower-case hex SHA-256 of the file (the fake System's Image uses it; the real one hashes on the handle it checks the
// signature on).
func hashFile(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the installed program's own path, built by the layout
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// readerPinValues are the three values of the record.
var readerPinValues = []string{datadir.ReaderPathValue, datadir.ReaderSHA256Value, datadir.ReaderSignersValue}

// note keeps a sentence for the person: setup finished, but this needs their attention. It goes to the log, to Result.Notes and to the end
// of the result message.
func (p *Plan) note(t *Txn, format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	t.Logf("%s: note: %s", t.step, s)
	p.notes = append(p.notes, s)
}

// readerPin writes (or, for a build it cannot vouch for, removes) the installer's record of the AI reader. It never fails the install.
func (p *Plan) readerPin(ctx context.Context, t *Txn) error {
	if p.r.Sys.Image == nil {
		t.Logf("reader-pin: this setup cannot check the program's signature; the AI reader record is left as it is")
		return nil
	}
	l := p.Layout
	exe, err := p.r.Sys.paths().Canonical(l.CLIExe)
	if err != nil {
		exe = l.CLIExe
	}
	drop := func(why string) {
		if err := p.removeReaderPin(t); err != nil {
			p.note(t, "%s An older AI reader record could not be removed (%s).", why, plainError(err))
			return
		}
		p.note(t, "%s", why)
	}
	if _, err := os.Lstat(exe); err != nil {
		drop("The unravis command is not part of this install, so no AI reader record was written and the AI reader will be refused.")
		return nil //nolint:nilerr // reported as a note; this step never fails the install
	}
	if err := p.r.refuseLink(l.CLIDir); err != nil {
		drop("The AI reader record was not written: " + plainError(err) + " The AI reader will be refused.")
		return nil
	}
	img, err := p.r.Sys.Image(exe)
	if err != nil {
		drop("Setup could not read " + exe + " to record it for the AI reader (" + plainError(err) + "), so the AI reader will be refused.")
		return nil
	}
	if img.Signer == "" {
		// An empty signer list is invalid and the key keeper would refuse it anyway; a thumbprint is never made up.
		drop("This build of Unravis is not signed, so the AI reader will be refused. No AI reader record was written.")
		return nil
	}
	sec, err := p.r.Sys.Reg.KeySecurity(HKLM, AnchorKey)
	if err != nil {
		p.note(t, "The AI reader record was not written: setup could not read who may change HKLM\\%s (%s). The AI reader will be refused.", AnchorKey, plainError(err))
		return nil
	}
	want, err := datadir.ReaderPin{Path: exe, SHA256: img.SHA256, Signers: []string{img.Signer}, Security: sec}.Validate()
	if err != nil {
		p.note(t, "The AI reader record was not written: %s. The AI reader will be refused.", plainError(err))
		return nil
	}
	if err := p.writeReaderPin(t, want); err != nil {
		// Never leave half a record (a new path with an old hash): the key keeper would refuse it anyway, and a clear "none" is easier to read.
		_ = p.removeReaderPin(t)
		p.note(t, "Setup could not write the AI reader record (%s). The AI reader will be refused until setup is run again.", plainError(err))
		return nil
	}
	if p.r.Sys.ReadPin != nil {
		if err := confirmReaderPin(p.r.Sys.ReadPin, want); err != nil {
			_ = p.removeReaderPin(t) // a record that does not read back as written is not left in place
			p.note(t, "The AI reader record was written but does not check out when read back (%s), so it was removed. The AI reader will be refused until setup is run again.", plainError(err))
			return nil
		}
	}
	t.Logf("reader-pin: recorded %s (SHA-256 %s, signer %s)", want.Path, want.SHA256, want.Signers[0])
	return nil
}

// writeReaderPin writes the three values, each journalled so a failed run puts the old record back.
func (p *Plan) writeReaderPin(t *Txn, w datadir.ReaderPin) error {
	if err := t.SetString(HKLM, AnchorKey, datadir.ReaderPathValue, w.Path); err != nil {
		return err
	}
	if err := t.SetString(HKLM, AnchorKey, datadir.ReaderSHA256Value, w.SHA256); err != nil {
		return err
	}
	return t.SetStrings(HKLM, AnchorKey, datadir.ReaderSignersValue, w.Signers)
}

// confirmReaderPin reads the record back the way the key keeper does and checks it is the one just written and passes Validate.
func confirmReaderPin(read func() (datadir.ReaderPin, error), want datadir.ReaderPin) error {
	got, err := read()
	if err != nil {
		return err
	}
	got, err = got.Validate()
	if err != nil {
		return err
	}
	if !samePath(got.Path, want.Path) || got.SHA256 != want.SHA256 || !slices.Equal(got.Signers, want.Signers) {
		return errors.New("it is not the record setup wrote")
	}
	return nil
}

// removeReaderPin removes an older record, journalled.
func (p *Plan) removeReaderPin(t *Txn) error {
	for _, name := range readerPinValues {
		if err := t.DeleteValue(HKLM, AnchorKey, name); err != nil {
			return err
		}
	}
	return nil
}

// removeReaderPinAtUninstall removes the record; whatever cannot be removed is listed.
func (p *Plan) removeReaderPinAtUninstall(ctx context.Context, t *Txn) error {
	for _, name := range readerPinValues {
		if err := p.r.Sys.Reg.DeleteValue(HKLM, AnchorKey, name); err != nil && !errors.Is(err, ErrNotFound) {
			p.leftf("Registry value HKLM\\%s\\%s (%v)", AnchorKey, name, err)
		}
	}
	return nil
}
