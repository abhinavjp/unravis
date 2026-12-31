package blackbox

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"sort"
	"strings"
	"time"
)

// Per-minute summaries (BL-1009). Beside each finished hourly recording bb-<hour>.ndjson the recorder may keep
// bb-<hour>.minute: the count, sum, lowest, highest, first and last of every figure for each minute of that hour, so a long
// window is answered from about 60 rows a figure and hour instead of every sample. A summary is only ever a faster copy of
// what the recording says: it is built by the same fold as a read of the raw samples (rollupFolder), it names the exact
// version of the recording it was built from, and a reader that finds it missing, damaged or older than its recording folds
// the raw samples and says so (summary_read.go). It is on unless blackbox.json switches it off ("summaries": {"minute": false});
// when the folder is full the summaries go first and the recordings last (housekeeping.go), so they never cost a day of recordings.
//
// Every fixed number of the feature is in this block. The measured cost behind them is in docs/blackbox/BL-1009-footprint.md.
const (
	// summaryFormat is the version in the first line of a summary file. A reader refuses any other.
	summaryFormat = 1
	// summarySuffix follows the hour in the file name. It is not ".ndjson": nothing that lists or matches recording files
	// (ValidFileName, the "bb-*.ndjson" source pattern) can take a summary for a recording.
	summarySuffix = ".minute"
	// SummaryGrace is how long after an hour ended its summary is first built: a late sample still lands in the hour file.
	SummaryGrace = 2 * time.Minute
	// summaryPassEvery is how often the recorder looks for hours that need a summary, and summaryFirstDelay how long after
	// its start the first look waits, so a start is never made heavier.
	summaryPassEvery = 5 * time.Minute
	// The first four minutes after a start are the recorder's most expensive (BL-1676), so the first pass comes after them.
	summaryFirstDelay = 4 * time.Minute
	// summaryMaxWait is how long a due pass waits for the budget to have room before it runs anyway, so summaries are never starved.
	summaryMaxWait = 10 * time.Minute
	// summaryMaxPerPass is how many hours one pass builds at most, newest first; summaryPassWork usually ends it sooner. After
	// a long stop or a first switch-on the backlog goes in steps of 1 to 4 hours every 5 minutes: 30 days (720 hours) are
	// caught up in 15 to 60 hours.
	summaryMaxPerPass = 4
	// summaryMaxFigures is how many figures one summary holds. An hour with more is not summarized (the file says why) and
	// is read from the raw samples.
	summaryMaxFigures = 4000
	// summaryMaxBytes is the largest summary a writer stores and a reader accepts.
	summaryMaxBytes = 8 << 20
	// summaryMaxSourceBytes is the largest hourly recording a pass folds.
	summaryMaxSourceBytes = 512 << 20
	// summaryWorkSlice and summaryRestFactor are the load limit of a build: after each slice of work it rests that many
	// times as long, so a build uses at most about a fifth of one core however large the hour is. It has no timeout.
	summaryWorkSlice  = 10 * time.Millisecond
	summaryRestFactor = 4
	// summaryPassWork is the work one pass does at the pace above. Past it the pass starts no further hour, and what is left
	// of the one in hand goes at summarySlowRestFactor (0.4 % of one core). So in any 60 seconds a pass works at most about
	// 0.4 seconds, 0.65 % of one core, and stays inside the recorder's own budget (budgetMaxCPUPct, 1 % over a window of 60 s).
	summaryPassWork       = 150 * time.Millisecond
	summarySlowRestFactor = 250
	// summaryMaxWork is the most one call of rest counts as work. Work is measured on the wall clock, which also counts a
	// wait for the disk or for a processor: one stall of a few seconds on a busy server would otherwise rest 250 times as
	// long, many minutes with the pass still in flight. Ten slices is far above what one step of a build really computes.
	summaryMaxWork = 10 * summaryWorkSlice
	// summaryMaxShare: a summary larger than its recording divided by this (a quarter) is not kept (SummaryOverQuarter).
	summaryMaxShare = 4
	// summarySlowInterval: at this sampling interval or a slower one a minute holds one or two samples, so a summary saves
	// little and would take a quarter to more than half of the recording. None is built (SummarySlow).
	summarySlowInterval = 30 * time.Second
	// summaryMaxRest caps one sleep, so a stop is noticed quickly.
	summaryMaxRest = 200 * time.Millisecond
	// summaryRetryFirst and summaryRetryMax: a build that failed on a read or a write is tried again after the first, then
	// twice as long after each failure in a row, at most the last.
	summaryRetryFirst = 5 * time.Minute
	summaryRetryMax   = 6 * time.Hour
	// summaryFreeMargin: no summary is built while the drive's free space is less than this many percent points above the
	// recorder's free-space limit, so a summary is not built just to be removed.
	summaryFreeMargin = 1.0
	// MaxMinuteRawHours is how many hours one minute-resolution read folds from raw samples when their summaries cannot be
	// used. Older hours are left out and the answer says from when it is complete (MinuteReport.CoveredFrom).
	MaxMinuteRawHours = 26
)

// CapMinuteSummaries is the capability a recorder reports when it reads "summaries" from blackbox.json. An older recorder
// refuses the key, so a caller must not write it for one.
const CapMinuteSummaries = "summaries.minute"

// SummarySettings is the "summaries" key of blackbox.json. The summaries are on unless it says "minute": false (owner
// decision D-1 A, 23 Dec 2026: the recorder builds them); an absent key, an empty object and "minute": true all keep them.
type SummarySettings struct {
	// Minute keeps a per-minute summary beside each finished hourly recording. Absent means yes; false switches them off:
	// no new summary is built, and the ones in the folder go with their recordings or when the folder needs the room.
	Minute *bool `json:"minute,omitempty"`
}

// MinuteSummaries says whether this recorder keeps per-minute summaries: yes unless blackbox.json switches them off.
func (c Config) MinuteSummaries() bool {
	return c.Summaries == nil || c.Summaries.Minute == nil || *c.Summaries.Minute
}

// SummariesOnOff is the "summaries" setting that switches the per-minute summaries on or off.
func SummariesOnOff(on bool) *SummarySettings { return &SummarySettings{Minute: &on} }

// Why an hour has no usable summary. The words are fixed: doors print them as they are.
const (
	SummaryMissing      = "missing"          // no summary file (not built yet, summaries off, or an older recorder)
	SummaryNotFinished  = "not-finished"     // the hour is still being written
	SummaryDamaged      = "damaged"          // the file does not check out
	SummaryStale        = "stale"            // the recording (or the hour before it) changed after the summary was built
	SummaryUnordered    = "unordered"        // the hour's samples are not in time order (a clock that stepped back)
	SummaryTooMany      = "too-many-figures" // more figures than summaryMaxFigures
	SummaryTooLarge     = "too-large"        // the recording or the summary is over its size limit
	SummarySourceBad    = "source-damaged"   // a line of the recording did not read
	SummarySourceNewer  = "source-newer"     // a line was written by a newer recorder
	SummarySlow         = "slow-sampling"    // sampled every 30 s or slower: no summary is kept (it would save little)
	SummaryOverQuarter  = "over-quarter"     // the summary would take more than a quarter of its recording
	SummaryUnreadable   = "unreadable"       // the summary could not be read (a share that dropped)
	summarySamplesKey   = "#samples"         // the row that counts the samples of each minute; never a figure key
	summaryNameTimeForm = "bb-20060102-15"
)

// SummaryNameFor is the summary file of the hour that holds t.
func SummaryNameFor(t time.Time) string { return t.UTC().Format(summaryNameTimeForm) + summarySuffix }

// SummaryNameOf is the summary file of a recording file ("" when name is not one).
func SummaryNameOf(recording string) string {
	h, ok := HourOfName(recording)
	if !ok {
		return ""
	}
	return SummaryNameFor(h)
}

// SummaryHourOfName reads the hour a summary file name stands for.
func SummaryHourOfName(name string) (time.Time, bool) {
	base, ok := strings.CutSuffix(name, summarySuffix)
	if !ok {
		return time.Time{}, false
	}
	return HourOfName(base + ".ndjson")
}

// ValidSummaryName says whether name is a per-minute summary file. It is never true for a recording file.
func ValidSummaryName(name string) bool {
	_, ok := SummaryHourOfName(name)
	return ok
}

// summarySrc names one version of a recording file: files are append-only, so name and size say exactly what was read.
type summarySrc struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// summaryHeader is the first line of a summary file.
type summaryHeader struct {
	Summary int        `json:"summary"`
	Hour    time.Time  `json:"hour"`
	Src     summarySrc `json:"src"`
	// Prev is the recording before this one, whose last sample seeded the rates of this hour's first. Absent when there was none.
	Prev    *summarySrc `json:"prev,omitempty"`
	Samples int         `json:"samples"`
	Figures int         `json:"figures"`
	// Skipped, when set, says why this hour has no figures (one of the Summary* words). The file then only stops the
	// recorder from trying again every pass.
	Skipped string `json:"skipped,omitempty"`
	// Tail is the seed the next hour starts from: this hour's newest sample. Absent when the hour could not be read.
	Tail *rollupSeed `json:"tail,omitempty"`
	// Procs is the busiest-processes list of the hour (summary_procs.go): image names and peaks only. Absent when the hour
	// holds no process rows.
	Procs []BusyProcess `json:"procs,omitempty"`
}

// summaryFigure is one figure line: columns, one entry per populated minute.
type summaryFigure struct {
	K string `json:"k"`
	P bool   `json:"p,omitempty"` // a percentile: no sum and no first
	E bool   `json:"e,omitempty"` // RollupFigure.Entity
	// C: every minute held one value only, so Hi, F and L equal Lo and are left out.
	C  bool      `json:"c,omitempty"`
	M  []int     `json:"m"` // minute of the hour, 0 to 59, ascending
	N  []uint64  `json:"n"`
	S  []float64 `json:"s,omitempty"`
	Lo []float64 `json:"lo,omitempty"`
	Hi []float64 `json:"hi,omitempty"`
	F  []float64 `json:"f,omitempty"`
	L  []float64 `json:"l,omitempty"`
}

type summaryTrailer struct {
	End bool   `json:"end"`
	CRC uint32 `json:"crc"` // IEEE CRC-32 of every byte before this line
}

// errSummaryDamaged is any reason a summary file does not check out.
var errSummaryDamaged = errors.New("blackbox: the per-minute summary is damaged")

// hourSummary is one decoded summary.
type hourSummary struct {
	Header  summaryHeader
	Rollup  Rollup
	Samples []MinuteBin // T and Count only: the samples of each minute
}

// encodeSummary writes the file. The figures are in key order, so the same hour always gives the same bytes.
func encodeSummary(h summaryHeader, r Rollup, samples []MinuteBin) ([]byte, error) {
	keys := make([]string, 0, len(r))
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h.Summary, h.Figures = summaryFormat, len(keys)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(h); err != nil {
		return nil, err
	}
	minuteOf := func(t time.Time) int { return int(t.Sub(h.Hour) / time.Minute) }
	if h.Skipped == "" {
		row := summaryFigure{K: summarySamplesKey}
		for _, b := range samples {
			row.M, row.N = append(row.M, minuteOf(b.T)), append(row.N, b.Count)
		}
		if err := enc.Encode(row); err != nil {
			return nil, err
		}
		for _, k := range keys {
			fig := r[k]
			row := summaryFigure{K: k, P: fig.Percentile, E: fig.Entity, C: true}
			for _, b := range fig.Bins {
				if b.Min != b.Max || b.Last != b.Min || (!fig.Percentile && b.First != b.Min) {
					row.C = false
					break
				}
			}
			for _, b := range fig.Bins {
				row.M, row.N, row.Lo = append(row.M, minuteOf(b.T)), append(row.N, b.Count), append(row.Lo, b.Min)
				if !fig.Percentile {
					row.S = append(row.S, b.Sum)
				}
				if !row.C {
					row.Hi, row.L = append(row.Hi, b.Max), append(row.L, b.Last)
					if !fig.Percentile {
						row.F = append(row.F, b.First)
					}
				}
			}
			if err := enc.Encode(row); err != nil {
				return nil, err
			}
		}
	}
	sum := crc32.ChecksumIEEE(buf.Bytes())
	if err := enc.Encode(summaryTrailer{End: true, CRC: sum}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// readSummaryHeader checks a whole summary file (its end line and checksum) and decodes only its first line.
func readSummaryHeader(data []byte) (summaryHeader, error) {
	body, err := summaryBody(data)
	if err != nil {
		return summaryHeader{}, err
	}
	line, _, _ := bytes.Cut(body, []byte("\n"))
	var h summaryHeader
	if json.Unmarshal(line, &h) != nil || h.Summary != summaryFormat || h.Src.Name == "" || h.Hour.IsZero() || len(h.Procs) > BusyByCPU+BusyByMemory {
		return summaryHeader{}, errSummaryDamaged
	}
	h.Hour = h.Hour.UTC()
	return h, nil
}

// summaryBody checks the last line and the checksum and returns the bytes before the last line.
func summaryBody(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > summaryMaxBytes || data[len(data)-1] != '\n' {
		return nil, errSummaryDamaged
	}
	cut := bytes.LastIndexByte(data[:len(data)-1], '\n') + 1
	var t summaryTrailer
	if cut == 0 || json.Unmarshal(data[cut:], &t) != nil || !t.End || crc32.ChecksumIEEE(data[:cut]) != t.CRC {
		return nil, errSummaryDamaged
	}
	return data[:cut], nil
}

// decodeSummary reads a whole summary file. Anything that does not check out is errSummaryDamaged: a reader then folds the
// raw samples, it never uses part of a summary.
func decodeSummary(data []byte) (*hourSummary, error) {
	h, err := readSummaryHeader(data)
	if err != nil {
		return nil, err
	}
	body, _ := summaryBody(data)
	out := &hourSummary{Header: h, Rollup: make(Rollup)}
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64<<10), summaryMaxBytes)
	sc.Scan() // the header
	rows := 0
	for sc.Scan() {
		var row summaryFigure
		if json.Unmarshal(sc.Bytes(), &row) != nil || row.K == "" || len(row.N) != len(row.M) {
			return nil, errSummaryDamaged
		}
		n := len(row.M)
		for i, m := range row.M {
			if m < 0 || m > 59 || i > 0 && m <= row.M[i-1] || row.N[i] == 0 {
				return nil, errSummaryDamaged
			}
		}
		at := func(i int) time.Time { return h.Hour.Add(time.Duration(row.M[i]) * time.Minute) }
		if row.K == summarySamplesKey {
			if rows != 0 {
				return nil, errSummaryDamaged
			}
			rows++
			for i := range row.M {
				out.Samples = append(out.Samples, MinuteBin{T: at(i), Count: row.N[i]})
			}
			continue
		}
		rows++
		wantHi, wantS, wantF := 0, n, 0
		if !row.C {
			wantHi = n
			wantF = n
		}
		if row.P {
			wantS, wantF = 0, 0
		}
		if len(row.Lo) != n || len(row.Hi) != wantHi || len(row.L) != wantHi || len(row.S) != wantS || len(row.F) != wantF || out.Rollup[row.K] != nil {
			return nil, errSummaryDamaged
		}
		fig := &RollupFigure{Percentile: row.P, Entity: row.E, Bins: make([]MinuteBin, n)}
		for i := range row.M {
			b := MinuteBin{T: at(i), Count: row.N[i], Min: row.Lo[i], Max: row.Lo[i], Last: row.Lo[i]}
			if !row.C {
				b.Max, b.Last = row.Hi[i], row.L[i]
			}
			if !row.P {
				b.Sum, b.First = row.S[i], row.Lo[i]
				if !row.C {
					b.First = row.F[i]
				}
			}
			fig.Bins[i] = b
		}
		out.Rollup[row.K] = fig
	}
	if sc.Err() != nil || (h.Skipped == "" && rows != h.Figures+1) || (h.Skipped != "" && rows != 0) {
		return nil, errSummaryDamaged
	}
	return out, nil
}

// sampleSpacing tells how densely an hour was sampled from the hour itself: the setting may have changed since.
type sampleSpacing struct {
	last       time.Time
	gaps, slow int
}

func (g *sampleSpacing) add(t time.Time) {
	if !g.last.IsZero() {
		g.gaps++
		if t.Sub(g.last) >= summarySlowInterval-time.Second { // a second for a tick that came a little early
			g.slow++
		}
	}
	g.last = t
}

// isSlow says whether most samples came summarySlowInterval or more after the one before. A hole is one gap, so a short stop
// does not make an hour slow; an hour with one sample has no spacing and is not slow.
func (g *sampleSpacing) isSlow() bool { return g.slow*2 > g.gaps }

// summaryUsable says whether a summary speaks for the recording file f as the manifest has it now, with prev the recording
// before it (nil when there is none). "" means yes; else the reason it does not.
func summaryUsable(h summaryHeader, f FileEntry, prev *FileEntry) string {
	switch {
	case !h.Hour.Equal(f.Hour) || h.Src.Name != f.Name:
		return SummaryDamaged
	case !summaryCurrent(h, f, prev):
		return SummaryStale
	}
	switch h.Skipped {
	case "", SummaryUnordered, SummaryTooMany, SummaryTooLarge, SummarySourceBad, SummarySourceNewer, SummarySlow, SummaryOverQuarter:
		return h.Skipped
	}
	return SummaryDamaged // a reason this version does not write: the word in the file is never passed on
}

// summaryCurrent says whether a summary was built from the recording f, and the recording before it, as they are now. The
// recording before matters because its last sample gave this hour's first network rate. When that recording has since been
// removed (housekeeping takes the oldest hour) the summary stays good: it holds a rate worked out while the sample was there.
func summaryCurrent(h summaryHeader, f FileEntry, prev *FileEntry) bool {
	if !h.Hour.Equal(f.Hour) || h.Src.Name != f.Name || h.Src.Bytes != f.Bytes {
		return false
	}
	switch {
	case h.Prev == nil:
		return prev == nil // a recording that turned up before this one since (a clock that stepped back) makes it stale
	case prev == nil:
		return true
	case prev.Name == h.Prev.Name:
		return prev.Bytes == h.Prev.Bytes
	}
	was, ok := HourOfName(h.Prev.Name)
	return ok && prev.Hour.Before(was)
}

// foldHour folds the lines of one hourly recording. It reads at most size bytes of in (the size the summary will name). rest
// is called with the time each piece of work took, so the caller can pace the build; stop ends it early (io.ErrClosedPipe).
// A recording the fold cannot speak for comes back with skipped set and no figures; tail is still the newest sample read.
func foldHour(in io.Reader, hour time.Time, seed *rollupSeed, rest func(time.Duration), stop func() bool) (r Rollup, samples []MinuteBin, n int, tail *rollupSeed, skipped string, err error) {
	r, samples, _, n, tail, skipped, err = foldHourBusy(in, hour, seed, rest, stop)
	return r, samples, n, tail, skipped, err
}

// foldHourBusy is foldHour that also gives the busiest-processes list of the hour (nil when the hour was skipped).
func foldHourBusy(in io.Reader, hour time.Time, seed *rollupSeed, rest func(time.Duration), stop func() bool) (r Rollup, samples []MinuteBin, busy []BusyProcess, n int, tail *rollupSeed, skipped string, err error) {
	br := bufio.NewReaderSize(in, 64<<10)
	folder := newRollupFolder(seed)
	var scratch []byte
	var last *rollupSeed
	var spacing sampleSpacing
	skip := func(why string) {
		if skipped == "" {
			skipped, folder.rollup, samples = why, nil, nil
		}
	}
	started := time.Now()
	for {
		line, rerr := readLine(br, scratch[:0])
		if cap(line) > cap(scratch) {
			scratch = line
		}
		if rerr != nil && rerr != io.EOF {
			return nil, nil, nil, 0, nil, "", rerr
		}
		if len(bytes.TrimSpace(line)) > 0 {
			var s Sample
			switch jerr := json.Unmarshal(line, &s); {
			case jerr != nil:
				skip(SummarySourceBad)
			case s.V > FormatVersion:
				skip(SummarySourceNewer)
			default:
				s.T = s.T.UTC()
				if s.T.Before(hour) || !s.T.Before(hour.Add(time.Hour)) {
					skip(SummarySourceBad)
				} else if last != nil && (s.T.Before(last.T) || s.T.Equal(last.T) && s.Run == last.Run) {
					// A reader sorts the samples and drops a repeat; a one-pass fold cannot, so it does not guess.
					skip(SummaryUnordered)
				}
				if tail == nil || !s.T.Before(tail.T) {
					tail = &rollupSeed{T: s.T, Run: s.Run, NetIn: s.NetIn, NetOut: s.NetOut}
				}
				last = &rollupSeed{T: s.T, Run: s.Run}
				spacing.add(s.T)
				n++
				if skipped == "" {
					folder.add(&s)
					minute := s.T.Truncate(time.Minute)
					if k := len(samples); k > 0 && samples[k-1].T.Equal(minute) {
						samples[k-1].Count++
					} else {
						samples = append(samples, MinuteBin{T: minute, Count: 1})
					}
					if len(folder.rollup) > summaryMaxFigures {
						skip(SummaryTooMany)
					}
				}
			}
		}
		if rerr == io.EOF {
			if spacing.isSlow() {
				skip(SummarySlow)
			}
			if skipped == "" {
				busy = folder.busy.top()
			}
			return folder.rollup, samples, busy, n, tail, skipped, nil
		}
		if stop != nil && stop() {
			return nil, nil, nil, 0, nil, "", io.ErrClosedPipe
		}
		if rest != nil {
			if worked := time.Since(started); worked >= summaryWorkSlice {
				rest(worked)
				started = time.Now()
			}
		}
	}
}
