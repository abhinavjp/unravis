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

// ConfigHistory lists one allowed folder and reads the current audit file and, when that file starts after a
// roll-over, the one archive before it to check the chain carries on. Each read is capped at RemoteAuditMaxBytes
// (8 MiB, about 25,000 changes). It caches nothing and starts no background work.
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

	var found, pending, tempFile bool
	var size int64
	archives := map[string]int64{} // rolled-over audit files by lower-case name
	for _, file := range files {
		switch {
		case sameName(file.Name, blackbox.ConfigAuditFile):
			found, size = true, file.Size
		case sameName(file.Name, blackbox.ConfigPendingFile):
			pending = true
		case sameName(file.Name, blackbox.ConfigAuditFile+".new"):
			tempFile = true
		case blackbox.IsAuditArchiveName(strings.ToLower(file.Name)):
			archives[strings.ToLower(file.Name)] = file.Size
		}
	}
	if !found {
		if tempFile || len(archives) > 0 {
			// A roll-over never leaves the current file out for good: it was removed, or a roll-over stopped.
			return blackbox.HistoryFromAudit(nil, blackbox.AuditArchivesCurrentProblem(false, nil), pending), nil
		}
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
	if problem == "" {
		if problem, err = checkAnchor(ctx, t, lines, archives, dir, sep); err != nil {
			return blackbox.ConfigHistory{}, err
		}
	}
	return blackbox.HistoryFromAudit(lines, problem, pending), nil
}

// checkAnchor judges whether the current audit file carries on from the archives, the way the program on the
// server does: a file that starts at line 1, is empty or is missing while archives exist was removed or replaced,
// and a file that starts later needs the archive right before it, intact and ending on the line it follows.
func checkAnchor(ctx context.Context, t *target, lines []blackbox.AuditLine, archives map[string]int64, dir, sep string) (string, error) {
	if len(lines) == 0 || lines[0].Seq == 1 {
		if len(archives) > 0 {
			return blackbox.AuditArchivesCurrentProblem(len(lines) > 0, lines), nil
		}
		return "", nil
	}
	name := blackbox.AuditArchiveName(lines[0].Seq - 1)
	size, ok := archives[strings.ToLower(name)]
	switch {
	case !ok:
		return blackbox.AuditAnchorMissing, nil
	case size > RemoteAuditMaxBytes:
		return auditTooLong, nil
	}
	path := dir + sep + name
	if err := auditRead(ctx, "read", path, nil); err != nil {
		return "", err
	}
	f, err := t.tr.Open(ctx, path, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return blackbox.AuditAnchorMissing, nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return blackbox.CheckAuditAnchor(&io.LimitedReader{R: f, N: RemoteAuditMaxBytes}, lines[0]), nil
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
