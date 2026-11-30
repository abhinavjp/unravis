package service

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/remote/registry"
)

// ErrConfigHistoryFolder means the server has no allowed Blackbox history folder.
var ErrConfigHistoryFolder = errors.New("Add the Blackbox program folder's config-changes folder to this server's allowed Blackbox folders.") //nolint:staticcheck // shown to the person as a sentence

const auditTooLong = "the audit file is too long to check from here, read it on the server with config history"

// RemoteAuditMaxBytes bounds one remote read: the whole chain is needed to verify it, and the real file is a few KB.
const RemoteAuditMaxBytes = 8 << 20

// ConfigHistory lists one allowed folder and reads at most one file, capped at
// RemoteAuditMaxBytes (8 MiB, about 25,000 changes) per call. It caches nothing
// and starts no background work.
func (s *Service) ConfigHistory(ctx context.Context, id, machine string) (blackbox.ConfigHistory, error) {
	e, err := s.entry(id)
	if err != nil {
		return blackbox.ConfigHistory{}, err
	}
	dir := configHistoryFolder(e.Folders[registry.FolderBlackbox])
	if dir == "" {
		return blackbox.ConfigHistory{}, ErrConfigHistoryFolder
	}
	sep, sameName := "/", func(a, b string) bool { return a == b }
	if len(dir) >= 2 && dir[1] == ':' {
		sep, sameName = `\`, strings.EqualFold
		dir = strings.ReplaceAll(dir, "/", sep) // winok: this is a remote Windows drive path
	}
	t, err := s.openEntry(ctx, e, machine)
	if err != nil {
		return blackbox.ConfigHistory{}, err
	}
	defer t.close()
	if err := auditRead(ctx, "list", dir, nil); err != nil {
		return blackbox.ConfigHistory{}, err
	}
	files, err := t.tr.List(ctx, dir)
	if err != nil {
		return blackbox.ConfigHistory{}, err
	}

	var found, pending bool
	var size int64
	for _, file := range files {
		switch {
		case sameName(file.Name, blackbox.ConfigAuditFile):
			found, size = true, file.Size
		case sameName(file.Name, blackbox.ConfigPendingFile):
			pending = true
		}
	}
	if !found {
		return blackbox.HistoryFromAudit(nil, "", pending), nil
	}
	if size > RemoteAuditMaxBytes {
		return blackbox.HistoryFromAudit(nil, auditTooLong, pending), nil
	}

	path := dir + sep + blackbox.ConfigAuditFile
	if err := auditRead(ctx, "read", path, nil); err != nil {
		return blackbox.ConfigHistory{}, err
	}
	f, err := t.tr.Open(ctx, path, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return blackbox.HistoryFromAudit(nil, "", pending), nil
	}
	if err != nil {
		return blackbox.ConfigHistory{}, err
	}
	defer func() { _ = f.Close() }()
	r := &io.LimitedReader{R: f, N: RemoteAuditMaxBytes}
	lines, problem, err := blackbox.VerifyAudit(r)
	if err != nil {
		return blackbox.ConfigHistory{}, err
	}
	if problem == "" && r.N == 0 {
		// The file may have grown since List. The limit's EOF cannot verify its end.
		problem = auditTooLong
	}
	return blackbox.HistoryFromAudit(lines, problem, pending), nil
}

func configHistoryFolder(folders []string) string {
	for _, dir := range folders {
		dir = strings.TrimRight(dir, `\/`)
		if strings.EqualFold(dir[strings.LastIndexAny(dir, `\/`)+1:], blackbox.ConfigChangeDir) {
			return dir
		}
	}
	return ""
}
