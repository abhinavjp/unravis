package statuscards

import (
	"math"
	"strconv"
	"strings"
)

// The Disk space card when more than one drive or path is watched (FID-22, BL-1083). It follows the window's rule
// (diskSummary in web/src/lib/blackboxDisks.ts): the recording drive leads; when that one is fine, any other watched drive or
// path under 20% free makes the card "Low on space", else one that cannot be read makes it "Could not read".
// A share or folder is named by its last part only: the status never gives a folder or a network address.

// Disks is what the recorder reported about the watched drives and paths ("disks" of its status).
type Disks struct {
	Rows []DiskRow `json:"rows"`
}

// DiskRow is one watched drive (Letter) or share or folder (Path).
type DiskRow struct {
	Letter      string   `json:"letter"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Recording   bool     `json:"recording"`
	State       string   `json:"state"`
	FreePercent *float64 `json:"freePercent"`
	FreeBytes   *uint64  `json:"freeBytes"`
	TotalBytes  *uint64  `json:"totalBytes"`
}

const (
	diskRowWaiting     = "waiting"
	diskRowUnreachable = "unreachable"
	diskRowSkipped     = "skipped"
)

// nameable says whether a row may be named in a card. The recorder is another machine's text: a letter must be one drive
// letter and nothing else, and a row with no letter needs a path.
func (r DiskRow) nameable() bool {
	if r.Letter == "" {
		return r.Path != ""
	}
	if len(r.Letter) != 1 {
		return false
	}
	c := r.Letter[0] | 0x20
	return c >= 'a' && c <= 'z'
}

// percent is the whole percent free of the last good reading; ok is false with none.
func (r DiskRow) percent() (int, bool) {
	switch {
	case r.FreePercent != nil:
		return int(math.Floor(*r.FreePercent)), true
	case r.FreeBytes != nil && r.TotalBytes != nil && *r.TotalBytes > 0:
		return int(math.Floor(float64(*r.FreeBytes) / float64(*r.TotalBytes) * 100)), true
	}
	return 0, false
}

// name is how the card names a row: "E:", or the last part of a share or folder.
func (r DiskRow) name() string {
	if r.Letter != "" {
		return strings.ToUpper(r.Letter) + ":"
	}
	last := strings.TrimRight(r.Path, `\/`)
	last = last[strings.LastIndexAny(last, `\/`)+1:]
	if r.Type == "folder" && len(r.Path) > 1 && r.Path[1] == ':' {
		return `folder "` + last + `" on drive ` + strings.ToUpper(r.Path[:1]) + ":"
	}
	return `share "` + last + `"`
}

// recordingLook is the tone and chip word of the recording drive's own row.
func recordingLook(r DiskRow, floor int) (string, string) {
	pct, read := r.percent()
	switch {
	case r.State == diskRowUnreachable:
		return ToneWarn, wordCantRead
	case r.State == diskRowWaiting:
		return ToneIdle, wordStillWaiting
	case r.State == diskRowSkipped || !read:
		return ToneIdle, wordNotRead
	}
	exact := float64(pct)
	if r.FreePercent != nil {
		exact = *r.FreePercent
	}
	switch {
	case floor > 0 && exact < float64(floor):
		return ToneBad, wordTooFull
	case pct < diskWarnPercent:
		return ToneWarn, wordGettingFull
	}
	return ToneGood, wordAllFine
}

// manyDisksCard is the card for two or more watched places. It returns nil (use the one-drive card) with fewer rows, or when
// nothing says how full the recording drive is.
func manyDisksCard(it Item, floor int) *Card {
	f, disks := it.Facts, it.Disks
	if f == nil || disks == nil {
		return nil
	}
	rows := make([]DiskRow, 0, len(disks.Rows))
	for _, r := range disks.Rows {
		if r.nameable() {
			rows = append(rows, r)
		}
	}
	if len(rows) < 2 {
		return nil
	}
	var rec *DiskRow
	var low, unreadable []string
	var waiting []DiskRow
	for i, r := range rows {
		if r.Recording && rec == nil {
			rec = &rows[i]
			continue
		}
		pct, read := r.percent()
		switch {
		case r.State == diskRowUnreachable:
			unreadable = append(unreadable, r.name())
		case r.State == diskRowWaiting:
			waiting = append(waiting, r)
		case r.State != diskRowSkipped && read && pct < diskWarnPercent:
			name := r.name()
			if r.Letter != "" {
				name = "Drive " + name
			}
			low = append(low, name)
		}
	}

	letter, recPct, havePct := "", 0, false
	recTone, recWord := ToneGood, wordAllFine
	switch {
	case rec != nil:
		letter = strings.ToUpper(rec.Letter)
		recPct, havePct = rec.percent()
		recTone, recWord = recordingLook(*rec, floor)
	case f.FreePercent != nil:
		recPct, havePct = int(*f.FreePercent+0.5), true
		if recPct < diskWarnPercent {
			recTone, recWord = ToneWarn, wordGettingFull
		}
	default:
		return nil
	}
	if it.State.State == "disk-low" || (rec == nil && floor > 0 && recPct < floor) {
		recTone, recWord = ToneBad, wordTooFull
	}

	c := &Card{ID: AreaDisk, Title: titleDisk, Tone: recTone, State: recWord}
	if recTone == ToneGood {
		switch {
		case len(low) > 0:
			c.Tone, c.State = ToneWarn, wordLowOnSpace
		case len(unreadable) > 0:
			c.Tone, c.State = ToneWarn, wordCouldNotRead
		}
	}

	parts := []string{strconv.Itoa(len(rows)) + " drives and paths watched."}
	if letter != "" && havePct {
		parts = append(parts, letter+": "+noteDisk(recPct))
	}
	if recTone == ToneBad {
		parts = append(parts, "Recording stopped.")
	}
	if len(low) > 0 {
		verb := " is"
		if len(low) > 1 {
			verb = " are"
		}
		said := listNames(low)
		parts = append(parts, strings.ToUpper(said[:1])+said[1:]+verb+" low on space.")
	}
	if len(unreadable) > 0 {
		parts = append(parts, "Could not read "+listNames(unreadable)+".")
	}
	if len(waiting) > 0 {
		line := strconv.Itoa(len(waiting)) + " still waiting"
		if pct, read := waiting[0].percent(); read {
			line += " (last read " + strconv.Itoa(pct) + "% free)"
		}
		parts = append(parts, line+".")
	}
	c.Note = strings.Join(parts, " ")
	return c
}

// listNames joins names the way the window does: "a and b", or "a, b, c".
func listNames(n []string) string {
	if len(n) > 2 {
		return strings.Join(n, ", ")
	}
	return strings.Join(n, " and ")
}
