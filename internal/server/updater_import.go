package server

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"api-audit-explorer/internal/update"
)

// "Import update" (BL-149, docs/auto-updater/SPEC.md section 10): a release folder carried to this PC is checked with the same
// code as `unravis-setup --verify` (update.VerifyFolder), the setup program is copied into the download folder (checked again),
// and that copy is started with the signed hash and version. Nothing here makes a network call, and any doubt starts nothing.
//
//	POST /api/update/import {folder}   always HTTP 200 with {started, code, version, current}

// importReply says what happened. Code is stable; the page owns the words for it.
type importReply struct {
	Started bool   `json:"started"`
	Code    string `json:"code"`
	Version string `json:"version,omitempty"` // the version in the folder
	Current string `json:"current,omitempty"`
}

// Import checks the release in dir and, only when everything is right, starts its setup program.
func (u *Updater) Import(ctx context.Context, dir string) importReply {
	r := importReply{Current: u.fetcher.Current}
	refuse := func(code string) importReply { r.Code = code; return r }
	if !u.CanInstall() {
		return refuse("not-available")
	}
	u.inst.mu.Lock()
	switch {
	case u.inst.running || u.inst.busy:
		u.inst.mu.Unlock()
		return refuse("busy")
	case u.silent != nil && u.inst.info.State == "launched" && u.now().Sub(u.inst.launchedAt) < startingGrace:
		u.inst.mu.Unlock()
		return refuse("starting")
	}
	u.inst.busy = true
	u.inst.mu.Unlock()
	defer func() { u.inst.mu.Lock(); u.inst.busy = false; u.inst.mu.Unlock() }()
	u.touchPower()

	dir, code := localFolder(dir)
	if code != "" {
		return refuse(code)
	}
	want := u.fetcher.Want
	if want == "" {
		want = u.channel
	}
	res, err := update.VerifyFolder(dir, update.Trust{Keys: u.fetcher.Keys, Channel: u.channel, Want: want}, u.fetcher.Current, u.now())
	m := res.Manifest
	if m != nil {
		r.Version = m.Version
	}
	switch {
	case errors.Is(err, update.ErrManifestMissing):
		return refuse("manifest-missing")
	case errors.Is(err, update.ErrSignatureMissing):
		return refuse("signature-missing")
	case errors.Is(err, update.ErrExpired):
		return refuse("expired")
	case errors.Is(err, update.ErrFileMismatch):
		return refuse("bad-hash")
	case err != nil:
		return refuse("not-genuine")
	}
	if code := u.importRefusal(m, want); code != "" {
		return refuse(code)
	}
	if !slices.ContainsFunc(res.Files, func(f update.FolderFile) bool { return f.Kind == update.AssetSetup && f.Found }) {
		return refuse("setup-missing")
	}
	// Copy into the download folder (checked while copying) and start that copy, so a file swapped in the picked folder after
	// the check is never run.
	dl := &update.Downloader{Dir: u.dl.Dir, Folder: dir, Current: u.fetcher.Current}
	got, err := dl.Download(ctx, m, update.AssetSetup, nil)
	if err != nil {
		return refuse("copy-failed")
	}
	u.inst.mu.Lock()
	u.inst.gen++
	gen := u.inst.gen
	u.inst.m = m
	u.inst.info = InstallInfo{State: "ready", Version: m.Version, Done: got.Size, Total: got.Size}
	u.inst.mu.Unlock()
	if err := u.launcher(true)(got.Path, got.SHA256, m.Version); err != nil {
		u.setInstall(gen, InstallInfo{State: "failed", Version: m.Version, Error: failText(err)})
		return refuse("launch-failed")
	}
	u.noteLaunched(gen, m.Version, got.Size)
	r.Started, r.Code = true, "started"
	return r
}

// importRefusal says why a genuine release must still not be installed: not newer, older than one this PC has seen, held back by
// the publisher (the last control file this PC read), or a version that already failed here. "" means install it.
func (u *Updater) importRefusal(m *update.Manifest, channel string) string {
	// No memory file yet means nothing seen and nothing held. A file that is there but cannot be read refuses, as the
	// online check does: it may hold the publisher's hold or a newer release.
	st, rerr := update.ReadState(u.fetcher.StatePath)
	if rerr != nil && u.fetcher.StatePath != "" {
		if _, serr := os.Stat(u.fetcher.StatePath); !errors.Is(serr, fs.ErrNotExist) {
			return "memory-unreadable"
		}
	}
	decision, _, err := update.Judge(m, u.fetcher.Current, st.SeenSeq[channel])
	if err != nil {
		return "not-genuine"
	}
	if decision != update.DecisionInstall {
		cur, cerr := update.ParseVersion(u.fetcher.Current)
		next, nerr := update.ParseVersion(m.Version)
		switch {
		case cerr != nil || nerr != nil:
			return "not-genuine"
		case update.Compare(next, cur) == 0:
			return "same-version"
		case update.Compare(next, cur) < 0:
			return "older-version"
		case m.Seq < st.SeenSeq[channel]:
			return "older-release"
		}
		return "too-old-to-jump"
	}
	if c := st.Control[channel]; c != nil && ((c.Pause && u.now().Before(c.Expires)) || slices.Contains(c.Blocked, m.Version)) {
		return "on-hold"
	}
	if slices.Contains(st.KeptBlocked[channel], m.Version) {
		return "on-hold"
	}
	if (&update.Tracker{StateDir: u.dir}).Skipped(m.Version) {
		return "failed-here"
	}
	return ""
}

// cleanFolderText accepts what people paste: surrounding spaces and the quotes of Explorer's "Copy as path".
func cleanFolderText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// pathParts splits the part of a path after its root.
func pathParts(rest string) []string {
	return strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == filepath.Separator })
}

// updateImport answers POST /api/update/import.
func (h *handler) updateImport(w http.ResponseWriter, r *http.Request) {
	u, demo := h.updaterAndDemo()
	var in struct {
		Folder string `json:"folder"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if demo {
		if code := r.URL.Query().Get("preview"); code != "" {
			writeJSON(w, http.StatusOK, importReply{Started: code == "started", Code: code, Version: "1.3.0", Current: "1.2.0"}, 1024)
			return
		}
	}
	reply := importReply{Code: "not-available"}
	if u != nil {
		reply = u.Import(r.Context(), in.Folder)
	}
	h.event(r, "update_import", "ok", reply.Started, "code", reply.Code)
	writeJSON(w, http.StatusOK, reply, 1024)
}
