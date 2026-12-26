package blackbox

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// The busiest processes of an hour (BL-1009, owner decision D-6). A per-minute summary holds no per-process lines: they
// would be most of the file. Instead each hourly summary keeps one small list: the programs with the highest CPU reading
// of the hour and those with the most memory. It follows the rules of the raw process rows it is folded from: a program
// is named by its image base name only (never a path, a command line, a user or a process id), and the numbers are the
// ones the recorder read. A name that is not a plain base name is left out, not cleaned up.
const (
	// BusyByCPU and BusyByMemory are how many programs the list keeps by highest CPU reading and by highest working set.
	// A program in both is listed once, so the list holds at most their sum.
	BusyByCPU    = 8
	BusyByMemory = 5
	// busyMaxNames bounds the names one hour's fold remembers (the "all" process scope keeps at most MaxAllProcRows rows a
	// sample; names come and go over an hour). A name first seen past the bound is not ranked.
	busyMaxNames = 4096
	// busyMaxNameLen is the longest image name the list takes.
	busyMaxNameLen = 128
)

// BusyProcess is one program of a busiest-processes list. All processes with the same image name count as one program:
// in each reading their CPU percentages and their memory are added, and the peak is the highest such total of the hour.
type BusyProcess struct {
	Name string `json:"name"`
	// PeakCPUPct is the highest CPU reading (percent of the whole machine). Absent when CPU was never read for it.
	PeakCPUPct *float64 `json:"peakCpuPct,omitempty"`
	// PeakWorkingSet and PeakPrivateBytes are the highest memory readings, in bytes. Absent when never read.
	PeakWorkingSet   *uint64 `json:"peakWorkingSet,omitempty"`
	PeakPrivateBytes *uint64 `json:"peakPrivateBytes,omitempty"`
	// Readings is in how many readings the program was listed.
	Readings int `json:"readings"`
	// PeakCPUHour is the start of the hour that held PeakCPUPct. Only in a list merged over several hours.
	PeakCPUHour *time.Time `json:"peakCpuHour,omitempty"`
}

// busyFold collects the peaks of one hour, by image name.
type busyFold map[string]*BusyProcess

// busyNameOK says whether name is a plain image base name the list may carry.
func busyNameOK(name string) bool {
	if name == "" || len(name) > busyMaxNameLen || strings.ContainsAny(name, `/\:"<>|?*`) {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// add takes the process rows of one reading.
func (b busyFold) add(rows []ProcRow) {
	if len(rows) == 0 {
		return
	}
	type total struct {
		cpu             float64
		ws, priv        uint64
		hasCPU, hasWS   bool
		hasPriv, listed bool
	}
	// A reading holds few distinct names; rows of one name are usually next to nothing apart.
	sums := make(map[string]*total, len(rows))
	for i := range rows {
		p := &rows[i]
		if !busyNameOK(p.Name) {
			continue
		}
		t := sums[p.Name]
		if t == nil {
			t = &total{}
			sums[p.Name] = t
		}
		if p.CPUPct != nil {
			t.cpu, t.hasCPU = t.cpu+*p.CPUPct, true
		}
		if p.WS != nil {
			t.ws, t.hasWS = t.ws+*p.WS, true
		}
		if p.Private != nil {
			t.priv, t.hasPriv = t.priv+*p.Private, true
		}
	}
	for name, t := range sums {
		e := b[name]
		if e == nil {
			if len(b) >= busyMaxNames {
				continue
			}
			e = &BusyProcess{Name: name}
			b[name] = e
		}
		e.Readings++
		if t.hasCPU && (e.PeakCPUPct == nil || t.cpu > *e.PeakCPUPct) {
			v := t.cpu
			e.PeakCPUPct = &v
		}
		if t.hasWS && (e.PeakWorkingSet == nil || t.ws > *e.PeakWorkingSet) {
			v := t.ws
			e.PeakWorkingSet = &v
		}
		if t.hasPriv && (e.PeakPrivateBytes == nil || t.priv > *e.PeakPrivateBytes) {
			v := t.priv
			e.PeakPrivateBytes = &v
		}
	}
}

// top is the list of the hour: the BusyByCPU programs with the highest CPU peak, then the BusyByMemory with the highest
// working set that are not already in it. The order is fixed (peak, then name), so the same hour gives the same list.
func (b busyFold) top() []BusyProcess {
	all := make([]BusyProcess, 0, len(b))
	for _, e := range b {
		all = append(all, *e)
	}
	return busyTop(all)
}

// busyTop picks the list out of any set of programs (one hour's, or the merged lists of several hours).
func busyTop(all []BusyProcess) []BusyProcess {
	if len(all) == 0 {
		return nil
	}
	slices.SortFunc(all, func(x, y BusyProcess) int {
		if c := cmp.Compare(deref(y.PeakCPUPct, -1), deref(x.PeakCPUPct, -1)); c != 0 {
			return c
		}
		return cmp.Compare(x.Name, y.Name)
	})
	var out []BusyProcess
	picked := map[string]bool{}
	for _, e := range all {
		if len(out) >= BusyByCPU || e.PeakCPUPct == nil {
			break
		}
		out, picked[e.Name] = append(out, e), true
	}
	byMem := slices.Clone(all)
	slices.SortFunc(byMem, func(x, y BusyProcess) int {
		var xm, ym int64 = -1, -1
		if x.PeakWorkingSet != nil {
			xm = int64(min(*x.PeakWorkingSet, 1<<62)) //nolint:gosec // capped below the int64 range
		}
		if y.PeakWorkingSet != nil {
			ym = int64(min(*y.PeakWorkingSet, 1<<62)) //nolint:gosec // capped below the int64 range
		}
		if c := cmp.Compare(ym, xm); c != 0 {
			return c
		}
		return cmp.Compare(x.Name, y.Name)
	})
	for i, e := range byMem {
		if i >= BusyByMemory || e.PeakWorkingSet == nil {
			break
		}
		if !picked[e.Name] {
			out, picked[e.Name] = append(out, e), true
		}
	}
	return out
}

func deref(p *float64, absent float64) float64 {
	if p == nil {
		return absent
	}
	return *p
}

// busyMerge adds the list of one hour to the programs of a read over several hours.
func busyMerge(into map[string]*BusyProcess, hour time.Time, list []BusyProcess) {
	for _, p := range list {
		if !busyNameOK(p.Name) {
			continue // a summary file is read from a monitored host: the same rule as the fold
		}
		e := into[p.Name]
		if e == nil {
			e = &BusyProcess{Name: p.Name}
			into[p.Name] = e
		}
		e.Readings += max(p.Readings, 0)
		if p.PeakCPUPct != nil && (e.PeakCPUPct == nil || *p.PeakCPUPct > *e.PeakCPUPct) {
			v, h := *p.PeakCPUPct, hour.UTC()
			e.PeakCPUPct, e.PeakCPUHour = &v, &h
		}
		if p.PeakWorkingSet != nil && (e.PeakWorkingSet == nil || *p.PeakWorkingSet > *e.PeakWorkingSet) {
			v := *p.PeakWorkingSet
			e.PeakWorkingSet = &v
		}
		if p.PeakPrivateBytes != nil && (e.PeakPrivateBytes == nil || *p.PeakPrivateBytes > *e.PeakPrivateBytes) {
			v := *p.PeakPrivateBytes
			e.PeakPrivateBytes = &v
		}
	}
}

// busyMerged is the list of a read: the top of the merged hours.
func busyMerged(into map[string]*BusyProcess) []BusyProcess {
	all := make([]BusyProcess, 0, len(into))
	for _, e := range into {
		all = append(all, *e)
	}
	return busyTop(all)
}
