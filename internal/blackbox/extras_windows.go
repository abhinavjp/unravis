//go:build windows

package blackbox

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/sampler"
)

// OSCollector is the collector of the real machine: the sampler's Windows
// Source plus disk queue (PDH) and network totals (GetIfTable2Ex).
func OSCollector(processes bool) (*HostCollector, error) {
	src, err := sampler.OSSource()
	if err != nil {
		return nil, err
	}
	return NewHostCollector(src, newWinExtras(), processes), nil
}

var (
	pdh                         = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQuery            = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounter    = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData     = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCtrValue = pdh.NewProc("PdhGetFormattedCounterValue")
	procPdhCloseQuery           = pdh.NewProc("PdhCloseQuery")
)

const (
	pdhFmtDouble = 0x00000200
	// pdhFmtNoCap100 is PDH_FMT_NOCAP100: without it PDH caps percentage
	// counters at 100 before the engine ever sees them (W2-02). Value verified
	// against pdh.h (Windows SDK 10.0.22621): 0x8000. Note 0x1000 is
	// PDH_FMT_NOSCALE, a different flag.
	pdhFmtNoCap100    = 0x00008000
	diskQueuePath     = `\PhysicalDisk(_Total)\Current Disk Queue Length`
	diskLatencyPath   = `\PhysicalDisk(_Total)\Avg. Disk sec/Transfer`
	ifTypeLoopback    = 24
	ifOperStatusUp    = 1
	ifFlagHardwareBit = 0x01
)

// pdhFmtCounterValue is PDH_FMT_COUNTERVALUE with the double member.
type pdhFmtCounterValue struct {
	CStatus uint32
	_       uint32
	Double  float64
}

type winExtras struct {
	net            netTotals
	query, counter uintptr
	latency        uintptr
	latencyOK      bool
	lastCollect    error
	opened         bool
	err            error
}

func newWinExtras() *winExtras {
	w := &winExtras{}
	if err := pdh.Load(); err != nil {
		w.err = err
		return w
	}
	if r, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&w.query))); r != 0 {
		w.err = fmt.Errorf("PdhOpenQuery: 0x%x", r)
		return w
	}
	p, _ := windows.UTF16PtrFromString(diskQueuePath)
	if r, _, _ := procPdhAddEnglishCounter.Call(w.query, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&w.counter))); r != 0 {
		procPdhCloseQuery.Call(w.query)
		w.err = fmt.Errorf("PdhAddEnglishCounter: 0x%x", r)
		return w
	}
	lp, _ := windows.UTF16PtrFromString(diskLatencyPath)
	if r, _, _ := procPdhAddEnglishCounter.Call(w.query, uintptr(unsafe.Pointer(lp)), 0, uintptr(unsafe.Pointer(&w.latency))); r == 0 {
		w.latencyOK = true
	}
	w.opened = true
	procPdhCollectQueryData.Call(w.query)
	return w
}

func (w *winExtras) DiskQueue() (float64, error) {
	if !w.opened {
		return 0, w.err
	}
	r, _, _ := procPdhCollectQueryData.Call(w.query)
	if r != 0 {
		w.lastCollect = fmt.Errorf("PdhCollectQueryData: 0x%x", r)
		return 0, w.lastCollect
	}
	w.lastCollect = nil
	var v pdhFmtCounterValue
	if r, _, _ := procPdhGetFormattedCtrValue.Call(w.counter, pdhFmtDouble, 0, uintptr(unsafe.Pointer(&v))); r != 0 {
		return 0, fmt.Errorf("PdhGetFormattedCounterValue: 0x%x", r)
	}
	if v.CStatus != 0 {
		return 0, fmt.Errorf("disk queue counter status 0x%x", v.CStatus)
	}
	return v.Double, nil
}

// DiskLatencyMs reads the latency counter from the collect DiskQueue just made;
// it never collects again, so the two readings share one interval.
func (w *winExtras) DiskLatencyMs() (float64, error) {
	if !w.opened {
		return 0, w.err
	}
	if !w.latencyOK {
		return 0, errors.New("disk latency counter not available")
	}
	if w.lastCollect != nil {
		return 0, w.lastCollect
	}
	var v pdhFmtCounterValue
	if r, _, _ := procPdhGetFormattedCtrValue.Call(w.latency, pdhFmtDouble, 0, uintptr(unsafe.Pointer(&v))); r != 0 {
		return 0, fmt.Errorf("PdhGetFormattedCounterValue: 0x%x", r)
	}
	if v.CStatus != 0 {
		return 0, fmt.Errorf("disk latency counter status 0x%x", v.CStatus)
	}
	return v.Double * 1000, nil
}

// Network returns running byte totals of the physical interfaces that are up. When
// the machine reports none as physical, every interface that is up and not the
// loopback counts. netTotals keeps an interface that comes and goes from showing as traffic.
func (w *winExtras) Network() (uint64, uint64, error) {
	var tbl *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &tbl); err != nil {
		return 0, 0, err
	}
	if tbl == nil {
		return 0, 0, errors.New("no interface table")
	}
	defer windows.FreeMibTable(unsafe.Pointer(tbl))
	rows := unsafe.Slice(&tbl.Table[0], tbl.NumEntries)
	up := make([]netRow, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		if r.OperStatus != ifOperStatusUp || r.Type == ifTypeLoopback {
			continue
		}
		up = append(up, netRow{id: r.InterfaceLuid, in: r.InOctets, out: r.OutOctets, hardware: r.InterfaceAndOperStatusFlags&ifFlagHardwareBit != 0})
	}
	in, out := w.net.add(up)
	return in, out, nil
}

func (w *winExtras) Close() error {
	if w.opened {
		procPdhCloseQuery.Call(w.query)
		w.opened = false
	}
	return nil
}
