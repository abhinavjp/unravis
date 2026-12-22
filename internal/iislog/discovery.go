package iislog

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxDirEntries  = 256
	rescanInterval = 20 // 5 minutes at the proposed 15-second cadence.
)

type dailyDiscovery struct {
	next      string
	tomorrow  string
	unchanged int
	scanned   bool
	dirStamp  time.Time

	// A listing that needs more than one round (more than maxDirEntries
	// entries) is kept as a position, never as an open handle: the folder is
	// opened and closed inside each round, so it can be renamed or deleted
	// between rounds. If the folder's write time changes in between, the
	// listing starts again, because entries may have moved.
	scanning  bool
	scanPos   int // entries already looked at
	scanStamp time.Time
	candidate string
}

// errFolderIsLink: the site log folder is a link (a symbolic link, or on
// Windows a junction or other reparse point). It is refused as a linked log
// file is: nothing behind it is listed or read (SWP-1206-4).
var errFolderIsLink = errors.New("the IIS log folder is a link")

func (r *Reader) discover() (pending bool, err error) {
	// Lstat, not Stat: the folder itself is looked at, never what a link at its
	// name points to. Since Go 1.23 a Windows junction is ModeIrregular here.
	info, err := os.Lstat(r.folder)
	if err != nil {
		r.resetScan()
		return false, err
	}
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		r.resetScan()
		return false, errFolderIsLink
	}
	if !info.IsDir() {
		r.resetScan()
		return false, os.ErrInvalid
	}
	if r.scanning && !info.ModTime().Equal(r.scanStamp) {
		r.resetScan() // the folder changed between rounds: list it again from the start
	}
	if !r.scanning {
		r.unchanged++
		// A folder that has a file, or that was empty when the cursor attached
		// and still has nothing readable, is looked at again only when its write
		// time changes or every rescanInterval rounds, not by listing it every
		// round.
		if (r.current.name != "" || r.started) && r.scanned && r.unchanged < rescanInterval && info.ModTime().Equal(r.dirStamp) {
			// Windows directory write times can lag file creation. Probe the
			// immediate daily successor while the directory stamp is unchanged.
			if r.next == "" && r.tomorrow != "" {
				entry, err := os.Lstat(filepath.Join(r.folder, r.tomorrow))
				if err == nil && entry.Mode().IsRegular() {
					r.next = r.tomorrow
				} else if err != nil && !os.IsNotExist(err) {
					return false, err
				}
			}
			return false, nil
		}
		r.scanning, r.scanPos, r.scanStamp, r.candidate = true, 0, info.ModTime(), ""
	}
	dir, err := openDirShared(r.folder)
	if err != nil {
		r.resetScan()
		return false, err
	}
	defer func() { _ = dir.Close() }() // read-only: nothing to flush
	if r.scanPos != 0 {
		// Step over what an earlier round already looked at (names only, in
		// batches, so the memory stays bounded).
		for skipped := 0; skipped < r.scanPos; {
			names, err := dir.Readdirnames(min(maxDirEntries, r.scanPos-skipped))
			skipped += len(names)
			if err != nil || len(names) == 0 {
				if err != nil && err != io.EOF {
					r.resetScan()
					return false, err
				}
				break
			}
		}
	}
	entries, err := dir.ReadDir(maxDirEntries)
	if err != nil && err != io.EOF {
		r.resetScan()
		return false, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !dailyName(name) {
			continue
		}
		if r.current.name != "" && dailyKey(name) <= dailyKey(r.current.name) {
			continue
		}
		if r.candidate == "" || preferDay(name, r.candidate, !r.started) {
			r.candidate = name
		}
	}
	if len(entries) == maxDirEntries {
		r.scanPos += len(entries)
		return true, nil
	}
	r.next, r.dirStamp = r.candidate, r.scanStamp
	r.unchanged, r.scanned = 0, true
	r.resetScan()
	return false, nil
}

func (d *dailyDiscovery) resetScan() {
	d.scanning, d.scanPos, d.candidate = false, 0, ""
}

func dailyName(name string) bool {
	if len(name) != len("u_exYYMMDD.log") || !strings.EqualFold(name[:4], "u_ex") || !strings.EqualFold(name[10:], ".log") {
		return false
	}
	_, year := decimal([]byte(name[4:6]), 99)
	month, mok := decimal([]byte(name[6:8]), 12)
	day, dok := decimal([]byte(name[8:10]), 31)
	return year && mok && month != 0 && dok && day != 0
}

func dailyKey(name string) string { return name[4:10] }

func nextDayName(name string) string {
	day, err := time.Parse("060102", dailyKey(name))
	if err != nil {
		return ""
	}
	return "u_ex" + day.AddDate(0, 0, 1).Format("060102") + ".log"
}

func preferDay(name, candidate string, newest bool) bool {
	day, chosen := dailyKey(name), dailyKey(candidate)
	if day == chosen {
		return name < candidate
	}
	if newest {
		return day > chosen
	}
	return day < chosen
}
