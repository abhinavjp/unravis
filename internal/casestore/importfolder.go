package casestore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"api-audit-explorer/internal/sealedfile"
)

// ImportCaseFolder copies one case from an earlier case folder into st as a new case. It is for a PC that was moved from the per-person
// layout to the shared one: the old case.db is sealed with keys the person can still read, but the shared store does not open that folder.
//
// srcDB is the old case.db and keys the old case's keys (CaseID is the old id). The new case gets a new id, its own folder, and the keys
// sealed the way the shared store seals new cases (kind and base). The old files are only read: nothing in the old folder is opened for
// writing, moved or deleted. On any failure the new folder is removed, and the old one is as it was.
func ImportCaseFolder(ctx context.Context, st RestoreStore, kind string, base sealedfile.Protector, srcDB string, keys Keys, title string) (CaseInfo, error) {
	if base == nil || kind == "" || !CaseID(keys.CaseID).Valid() {
		return CaseInfo{}, ErrLocked
	}
	if li, err := os.Lstat(srcDB); err != nil || !li.Mode().IsRegular() {
		return CaseInfo{}, ErrNotFound
	}
	created, err := st.Create(ctx, title)
	if err != nil {
		return CaseInfo{}, err
	}
	id := created.ID
	ok := false
	root := st.Root()
	dir := filepath.Join(root, string(id))
	defer func() {
		if ok {
			return
		}
		cleanup := context.WithoutCancel(ctx)
		if st.Erase(cleanup, id) != nil {
			_ = EraseKeyFile(filepath.Join(dir, KeyFileName))
			_ = os.RemoveAll(dir)
		}
	}()
	if err := RejectReparse(root, dir); err != nil {
		return CaseInfo{}, err
	}
	dbPath := filepath.Join(dir, "case.db")
	stage := dbPath + ".copy"
	if err := copyFileReadOnly(ctx, srcDB, stage); err != nil {
		return CaseInfo{}, err
	}
	defer os.Remove(stage)
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(dbPath + suffix)
	}
	if err := sealedfile.Replace(stage, dbPath); err != nil {
		return CaseInfo{}, err
	}
	// A write-ahead log the old program left behind holds committed pages the main file does not have yet: take it along.
	if _, err := os.Stat(srcDB + "-wal"); err == nil {
		if err := copyFileReadOnly(ctx, srcDB+"-wal", dbPath+"-wal"); err != nil {
			return CaseInfo{}, err
		}
	}
	oldID := keys.CaseID
	nk := Keys{DB: append([]byte(nil), keys.DB...), Pseudo: append([]byte(nil), keys.Pseudo...), CaseID: string(id)}
	defer nk.Zero()
	if err := WriteKeyFileKind(filepath.Join(dir, KeyFileName), kind, base, nk); err != nil {
		return CaseInfo{}, err
	}
	if _, err := RebindCaseDB(ctx, dbPath, nk.DB, oldID, string(id)); err != nil {
		if ctx.Err() != nil {
			return CaseInfo{}, ctx.Err()
		}
		return CaseInfo{}, ErrCaseFile
	}
	c, err := st.Open(ctx, id)
	if err != nil {
		if errors.Is(err, ErrLocked) || ctx.Err() != nil {
			return CaseInfo{}, err
		}
		return CaseInfo{}, ErrCaseFile
	}
	out := c.Info()
	if err := c.Close(); err != nil {
		return CaseInfo{}, fmt.Errorf("closing copied case: %w", err)
	}
	ok = true
	return out, nil
}

// copyFileReadOnly copies src to dst (which must not exist), opening src for reading only and sharing it with any other reader.
func copyFileReadOnly(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			_ = out.Close()
			_ = os.Remove(dst)
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				_ = os.Remove(dst)
				return werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = out.Close()
			_ = os.Remove(dst)
			return rerr
		}
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
