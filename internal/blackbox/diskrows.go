package blackbox

import (
	"errors"
	"math"
	"sort"
	"strings"
	"syscall"
	"time"
)

// diskrows.go: the per-drive rows /status carries (FID-22), and the Windows words that decide a row's state.

// The four states of a DiskRow.
const (
	// DiskOK: read at the last attempt.
	DiskOK = "ok"
	// DiskWaiting: a read is outstanding or has not answered yet. The row keeps the last good value and its time. Never an error.
	DiskWaiting = "waiting"
	// DiskUnreachable: Windows itself said no (path not found, network unavailable, access denied, not ready).
	DiskUnreachable = "unreachable"
	// DiskSkipped: shown but never read (a USB stick, a mapped network letter, an optical drive): it can vanish or hang.
	DiskSkipped = "skipped"
)

// The closed set of row reasons. Never raw error text: /status is plain HTTP (the SQLStatus precedent, review C11).
const (
	ReasonNotFound     = "notFound"     // the path, server or share does not exist
	ReasonAccessDenied = "accessDenied" // Windows refused the recorder's account
	ReasonUnavailable  = "unavailable"  // the network or the server is not there
	ReasonNotReady     = "notReady"     // the drive is not ready
	ReasonUnreadable   = "unreadable"   // a local drive answered without a size
)

// The types of a DiskRow.
const (
	DiskTypeFixed     = "fixed"
	DiskTypeRemovable = "removable"
	DiskTypeNetwork   = "network" // a mapped network drive letter: never read
	DiskTypeOptical   = "optical"
	DiskTypeOther     = "other"
	DiskTypeShare     = "share"  // \\server\share[\folder], read on its own goroutine
	DiskTypeFolder    = "folder" // a folder on a drive letter, such as E:\Archive, read on its own goroutine
)

// DiskRow is one drive, share or folder on the Disk space card. Exactly one of Letter and Path is set.
type DiskRow struct {
	// Letter is the drive letter ("D") of a local drive; Path is the stored spelling of a share or folder.
	Letter string `json:"letter,omitempty"`
	Path   string `json:"path,omitempty"`
	// Label is the volume label when Windows gave one (a fixed drive only).
	Label string `json:"label,omitempty"`
	Type  string `json:"type"`
	// Recording marks the drive that holds the recordings: the only one whose floor stops the recording.
	Recording bool `json:"recording,omitempty"`
	// State is ok, waiting, unreachable or skipped. Reason is the closed word of an unreachable row.
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// The last good reading. A waiting row keeps it; an unreachable or skipped row has none.
	FreePercent *float64   `json:"freePercent,omitempty"`
	FreeBytes   *uint64    `json:"freeBytes,omitempty"`
	TotalBytes  *uint64    `json:"totalBytes,omitempty"`
	LastGoodAt  *time.Time `json:"lastGoodAt,omitempty"`
}

// DiskStatus is the "disks" key of /status. It is present only when blackbox.json has "diskDrives".
type DiskStatus struct {
	// Mode is recording, all or selected.
	Mode string `json:"mode"`
	// Rows is at most MaxDiskEntries rows: local drives in letter order, then shares in the order they were saved.
	Rows []DiskRow `json:"rows"`
	// More counts local drives left out because the 16 rows were full (shares are never dropped in favour of a drive;
	// the recording drive is never dropped).
	More int `json:"more,omitempty"`
}

// setValues fills the reading of a row.
func (r *DiskRow) setValues(i DiskInfo, at time.Time) {
	p := math.Round(i.FreePercent()*10) / 10
	f, t := i.Free, i.Total
	r.FreePercent, r.FreeBytes, r.TotalBytes = &p, &f, &t
	if !at.IsZero() {
		a := at.UTC()
		r.LastGoodAt = &a
	}
}

// The Windows error numbers that say, in Windows' own words, that a path cannot be had: not found (2, 3, 53, 67, 123, 161, 206),
// access denied (5, 65, 1219, 1260, 1326, 1909), not ready (21) or unavailable (51, 55, 59, 64, 1201, 1203, 1222, 1231, 1232).
// Any other error, and any slow answer, is NOT one of these: the row keeps waiting (owner rule LOAD NOT DURATION).
const (
	errFileNotFound      = syscall.Errno(2)
	errPathNotFound      = syscall.Errno(3)
	errAccessDenied      = syscall.Errno(5)
	errNotReady          = syscall.Errno(21)
	errRemNotList        = syscall.Errno(51)
	errBadNetPath        = syscall.Errno(53)
	errDevNotExist       = syscall.Errno(55)
	errUnexpNetErr       = syscall.Errno(59)
	errNetnameDeleted    = syscall.Errno(64)
	errNetworkAccessDeny = syscall.Errno(65)
	errBadNetName        = syscall.Errno(67)
	errConnectionUnavail = syscall.Errno(1201)
	errNoNetOrBadPath    = syscall.Errno(1203)
	errNoNetwork         = syscall.Errno(1222)
	errNetworkUnreach    = syscall.Errno(1231)
	errHostUnreach       = syscall.Errno(1232)
	errLogonFailure      = syscall.Errno(1326)
	errInvalidName       = syscall.Errno(123)
	errBadPathname       = syscall.Errno(161)
	errNameTooLong       = syscall.Errno(206)
	errSessionCredConfl  = syscall.Errno(1219)
	errAccessDisabled    = syscall.Errno(1260)
	errAccountLockedOut  = syscall.Errno(1909)
)

// classifyDiskErr is ClassifyDiskErr, kept under its old name for the recorder's own callers.
func classifyDiskErr(err error) (reason string, definite bool) { return ClassifyDiskErr(err) }

// ClassifyDiskErr turns a Windows error into a closed reason. definite is false for an error that does not say the path is
// gone (a timeout, an unknown failure): the caller then keeps the row waiting instead of calling it an error. It is exported so
// the server's path Test uses this one list and cannot drift from the recorder (WO18-F01).
func ClassifyDiskErr(err error) (reason string, definite bool) {
	var no syscall.Errno
	if !errors.As(err, &no) {
		return "", false
	}
	switch no {
	case errFileNotFound, errPathNotFound, errBadNetPath, errBadNetName, errInvalidName, errBadPathname, errNameTooLong:
		return ReasonNotFound, true
	case errAccessDenied, errNetworkAccessDeny, errLogonFailure, errSessionCredConfl, errAccessDisabled, errAccountLockedOut:
		return ReasonAccessDenied, true
	case errNotReady:
		return ReasonNotReady, true
	case errRemNotList, errDevNotExist, errUnexpNetErr, errNetnameDeleted, errConnectionUnavail, errNoNetOrBadPath,
		errNoNetwork, errNetworkUnreach, errHostUnreach:
		return ReasonUnavailable, true
	}
	return "", false
}

// volumeType names the type of a lister read.
func volumeType(v VolumeRead) string {
	switch {
	case v.Type != "":
		return v.Type
	case v.Fixed:
		return DiskTypeFixed
	}
	return DiskTypeOther
}

// filterWanted keeps the reads of the drives the selection watches. With nothing selected (absent) it keeps all of them, so the
// BL-802 behaviour is unchanged. Drives that are not fixed stay in: they become "skipped" rows, never reads.
func (s diskSel) filterWanted(in []VolumeRead) []VolumeRead {
	if !s.active || s.mode == DiskModeAll {
		return in
	}
	out := make([]VolumeRead, 0, len(in))
	for _, v := range in {
		if s.wantsLetter(v.Letter) {
			out = append(out, v)
		}
	}
	return out
}

// localRows builds the rows of the local drives from one (already filtered) lister read. at is the time of the read.
// With "all" only fixed drives are listed (a USB stick appears in the picker, not on the card); with "recording" and "selected"
// a chosen drive that is not fixed is a "skipped" row, and a chosen letter this PC does not have is "unreachable: notFound".
func (s diskSel) localRows(in []VolumeRead, at time.Time) []DiskRow {
	var rows []DiskRow
	have := map[string]bool{}
	for _, v := range in {
		if v.Letter == "" {
			continue
		}
		have[v.Letter] = true
		typ := volumeType(v)
		row := DiskRow{Letter: v.Letter, Label: v.Label, Type: typ, Recording: v.Letter == s.rec}
		switch {
		case !v.Fixed:
			if s.mode == DiskModeAll {
				continue
			}
			row.State, row.Label = DiskSkipped, ""
		case v.Err != nil:
			row.State = DiskUnreachable
			if reason, ok := classifyDiskErr(v.Err); ok {
				row.Reason = reason
			} else {
				row.Reason = ReasonUnreadable
			}
		case v.Info.Total == 0:
			row.State, row.Reason = DiskUnreachable, ReasonUnreadable
		default:
			row.State = DiskOK
			row.setValues(v.Info, at)
		}
		rows = append(rows, row)
	}
	// A chosen letter that this PC no longer has (a removed disk): Windows does not list it, which is Windows saying it is gone.
	var missing []string
	if s.mode != DiskModeAll {
		want := map[string]bool{}
		if s.rec != "" {
			want[s.rec] = true
		}
		if s.mode == DiskModeSelected {
			for l := range s.letters {
				want[l] = true
			}
		}
		for l := range want {
			if !have[l] {
				missing = append(missing, l)
			}
		}
		sort.Strings(missing)
	}
	for _, l := range missing {
		rows = append(rows, DiskRow{Letter: l, Type: DiskTypeFixed, Recording: l == s.rec, State: DiskUnreachable, Reason: ReasonNotFound})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Letter < rows[j].Letter })
	return rows
}

// composeDiskStatus puts the local rows and the share rows together, at most MaxDiskEntries. The recording drive and every share
// are kept; only other local drives can be dropped (counted in More).
func composeDiskStatus(mode string, local, shares []DiskRow) *DiskStatus {
	st := &DiskStatus{Mode: mode, Rows: make([]DiskRow, 0, len(local)+len(shares))}
	room := MaxDiskEntries - len(shares)
	if room < 0 {
		room = 0
	}
	if len(local) > room {
		keep := map[int]bool{}
		for i, r := range local {
			if r.Recording {
				keep[i] = true
			}
		}
		for i := range local {
			if len(keep) >= room {
				break
			}
			keep[i] = true
		}
		st.More = len(local) - len(keep)
		for i, r := range local {
			if keep[i] {
				st.Rows = append(st.Rows, r)
			}
		}
	} else {
		st.Rows = append(st.Rows, local...)
	}
	st.Rows = append(st.Rows, shares...)
	// Never silently drop a share: if rows still exceed the limit, drop local non-recording rows first and count them.
	for len(st.Rows) > MaxDiskEntries {
		drop := -1
		for i := len(st.Rows) - 1; i >= 0; i-- {
			if st.Rows[i].Path == "" && !st.Rows[i].Recording {
				drop = i
				break
			}
		}
		if drop < 0 {
			break // only shares and the recording drive remain: Validate prevents this
		}
		st.Rows = append(st.Rows[:drop], st.Rows[drop+1:]...)
		st.More++
	}
	return st
}

// diskPathType is the type of a stored path: a UNC share or a folder on a drive letter.
func diskPathType(p string) string {
	if strings.HasPrefix(p, `\\`) {
		return DiskTypeShare
	}
	return DiskTypeFolder
}

// diskStatus is the "disks" document of /status: the rows of the local drives (last good read) and of the shares (each at its own
// pace). Nil when Config.DiskDrives is absent. Safe to call from the HTTP goroutine.
func (r *Recorder) diskStatus(now time.Time) *DiskStatus {
	if !r.sel.active {
		return nil
	}
	var shares []DiskRow
	if r.shares != nil {
		shares = r.shares.rows(now)
	}
	return composeDiskStatus(r.sel.mode, r.vols.snapshot(), shares)
}
