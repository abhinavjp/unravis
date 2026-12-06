package iislog

import (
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

	scan      *os.File
	scanStamp time.Time
	candidate string
}

func (r *Reader) discover() (pending bool, err error) {
	if r.scan == nil {
		info, err := os.Stat(r.folder)
		if err != nil {
			return false, err
		}
		if !info.IsDir() {
			return false, os.ErrInvalid
		}
		r.unchanged++
		if r.current.name != "" && r.scanned && r.unchanged < rescanInterval && info.ModTime().Equal(r.dirStamp) {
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
		r.scan, err = os.Open(r.folder)
		if err != nil {
			return false, err
		}
		r.scanStamp, r.candidate = info.ModTime(), ""
	}
	entries, err := r.scan.ReadDir(maxDirEntries)
	if err != nil && err != io.EOF {
		_ = r.closeScan()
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
		return true, nil
	}
	r.next, r.dirStamp = r.candidate, r.scanStamp
	r.unchanged, r.scanned = 0, true
	return false, r.closeScan()
}

func (d *dailyDiscovery) closeScan() error {
	if d.scan == nil {
		return nil
	}
	err := d.scan.Close()
	d.scan, d.candidate = nil, ""
	return err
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
