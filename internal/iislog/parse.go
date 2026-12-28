package iislog

import (
	"bytes"
	"math"
	"math/bits"
)

// Markers describe conditions observed while reading a folder.
type Markers uint32

const (
	Reset            Markers = 1 << iota // The active file shrank, disappeared, or was replaced.
	Rollover                             // The reader advanced to a newer daily file.
	NoTimeTaken                          // An observed valid layout omits time-taken.
	DiscoveryPending                     // Directory discovery will continue next round.
	LayoutUnverified                     // The layout could not be proved at attach; requests count but time-taken does not, until a #Fields: line is seen.
)

// Stats contains only aggregate counts, millisecond durations and reader health.
// An empty duration histogram has zero percentiles and maximum.
type Stats struct {
	Requests                   uint64
	Status2xx, Status3xx       uint64
	Status4xx, Status5xx       uint64
	Status500, Status502       uint64
	Status503, Status504       uint64
	TimedRequests              uint64
	Over1s, Over5s, Over30s    uint64
	Histogram                  [33]uint64
	P50Ms, P95Ms, P99Ms, MaxMs uint32
	LinesSkipped               uint64
	BytesRead, BehindBytes     uint64
	Markers                    Markers
}

// BucketUpperMs returns the inclusive upper edge of a Histogram bucket. Pass
// an index from the histogram. Bucket 0 contains only zero and bucket 32 ends
// at the largest duration representable by the IIS time-taken field.
func BucketUpperMs(index int) uint32 { return uint32(1<<uint(index) - 1) }

func (s *Stats) observe(status, ms uint32, timed bool) {
	s.Requests++
	switch status / 100 {
	case 2:
		s.Status2xx++
	case 3:
		s.Status3xx++
	case 4:
		s.Status4xx++
	case 5:
		s.Status5xx++
		switch status {
		case 500:
			s.Status500++
		case 502:
			s.Status502++
		case 503:
			s.Status503++
		case 504:
			s.Status504++
		}
	}
	if !timed {
		return
	}
	s.TimedRequests++
	s.Histogram[bits.Len32(ms)]++
	s.MaxMs = max(s.MaxMs, ms)
	if ms > 1000 {
		s.Over1s++
	}
	if ms > 5000 {
		s.Over5s++
	}
	if ms > 30000 {
		s.Over30s++
	}
}

func (s *Stats) percentile(p uint64) uint32 {
	if s.TimedRequests == 0 {
		return 0
	}
	rank := (s.TimedRequests*p + 99) / 100
	var seen uint64
	for index, count := range s.Histogram {
		seen += count
		if seen >= rank {
			return min(BucketUpperMs(index), s.MaxMs)
		}
	}
	return s.MaxMs
}

// Like the IIS importer, use the #Fields directive's case-insensitive names
// and original column positions. Retain only positions for aggregate inputs.
type layout struct {
	width                         int
	date, clock, status, duration int
	// method and path are read only when a RouteTable counts the rows. -1 is absent; path is -2 when it is declared twice.
	method, path int
}

const fieldsDirective = "#Fields:"

func stripBOM(line []byte) []byte { return bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")) }

func isFields(line []byte) bool {
	return len(line) >= len(fieldsDirective) && bytes.EqualFold(line[:len(fieldsDirective)], []byte(fieldsDirective))
}

func fieldLayout(line []byte) layout {
	cols := layout{date: -1, clock: -1, status: -1, duration: -1, method: -1, path: -1}
	for fields := line[len(fieldsDirective):]; ; {
		var name []byte
		name, fields = nextField(fields)
		if len(name) == 0 {
			break
		}
		var position *int
		switch {
		case bytes.EqualFold(name, []byte("date")):
			position = &cols.date
		case bytes.EqualFold(name, []byte("time")):
			position = &cols.clock
		case bytes.EqualFold(name, []byte("sc-status")):
			position = &cols.status
		case bytes.EqualFold(name, []byte("time-taken")):
			position = &cols.duration
		case bytes.EqualFold(name, []byte("cs-method")):
			cols.method = cols.width
		case bytes.EqualFold(name, []byte("cs-uri-stem")):
			if cols.path != -1 {
				cols.path = -2
			} else {
				cols.path = cols.width
			}
		}
		if position != nil {
			if *position >= 0 {
				return layout{}
			}
			*position = cols.width
		}
		cols.width++
	}
	if cols.date < 0 || cols.clock < 0 || cols.status < 0 {
		return layout{}
	}
	return cols
}

func (l layout) noTimeTaken() bool { return l.width > 0 && l.duration < 0 }

func (l layout) readRow(row []byte, s *Stats) bool { return l.readRowWith(row, s, true, nil) }

// readRowWith is readRow that can leave the duration out of the aggregate
// (record false): the row is still checked, including a duration that has to
// be a number, and counted as a request with its status class, but it adds no
// time-taken to the histogram. A cursor that could not prove its layout uses it,
// because then the duration column may be some other number. routes, when not
// nil, counts the same row per route; the path column is not trusted either
// while record is false.
func (l layout) readRowWith(row []byte, s *Stats, record bool, routes *RouteTable) bool {
	if l.width == 0 || bytes.IndexByte(row, 0) >= 0 {
		return false
	}
	var status, ms uint32
	var timed bool
	var method, path []byte
	for index := 0; index < l.width; index++ {
		var field []byte
		field, row = nextField(row)
		if len(field) == 0 {
			return false
		}
		switch index {
		case l.date:
			if !validDate(field) {
				return false
			}
		case l.clock:
			if !validClock(field) {
				return false
			}
		case l.status:
			var ok bool
			status, ok = decimal(field, 599)
			if len(field) != 3 || !ok || status < 100 {
				return false
			}
		case l.duration:
			if len(field) == 1 && field[0] == '-' {
				continue
			}
			ms, timed = decimal(field, math.MaxUint32)
			if !timed {
				return false
			}
		case l.method:
			method = field
		case l.path:
			path = field
		}
	}
	if extra, _ := nextField(row); len(extra) != 0 {
		return false
	}
	s.observe(status, ms, timed && record)
	if routes != nil {
		routes.noPath = routes.noPath || l.path < 0
		routes.observe(method, path, record && l.path >= 0, status, ms, timed && record)
	}
	return true
}

func nextField(row []byte) (field, rest []byte) {
	for len(row) != 0 && fieldSpace(row[0]) {
		row = row[1:]
	}
	for i, c := range row {
		if fieldSpace(c) {
			return row[:i], row[i+1:]
		}
	}
	return row, nil
}

func fieldSpace(c byte) bool { return c == ' ' || c == '\t' }

func decimal(field []byte, limit uint32) (uint32, bool) {
	if len(field) == 0 || len(field) > 10 {
		return 0, false
	}
	var n uint64
	for _, c := range field {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	return uint32(n), n <= uint64(limit)
}

var daysPerMonth = [...]uint32{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// W3C uses UTC. Validate the calendar and clock without materializing or
// retaining per-request timestamps.
func validDate(field []byte) bool {
	if len(field) != 10 || field[4] != '-' || field[7] != '-' {
		return false
	}
	year, yok := decimal(field[:4], 9999)
	month, mok := decimal(field[5:7], 12)
	if !yok || year == 0 || !mok || month == 0 {
		return false
	}
	days := daysPerMonth[month-1]
	if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		days++
	}
	day, ok := decimal(field[8:], days)
	return ok && day != 0
}

func validClock(field []byte) bool {
	if len(field) != 8 || field[2] != ':' || field[5] != ':' {
		return false
	}
	_, hour := decimal(field[:2], 23)
	_, minute := decimal(field[3:5], 59)
	_, second := decimal(field[6:], 59)
	return hour && minute && second
}

// Add folds the counts of a later round of the same folder into s, so one
// round's byte limit can be spent in two goes. Counts, bytes and the duration
// histogram are summed, BehindBytes and the markers are those of the later
// round (markers also keep what s had), and the percentiles are worked out
// again from the summed histogram.
func (s *Stats) Add(o Stats) {
	s.Requests += o.Requests
	s.Status2xx += o.Status2xx
	s.Status3xx += o.Status3xx
	s.Status4xx += o.Status4xx
	s.Status5xx += o.Status5xx
	s.Status500 += o.Status500
	s.Status502 += o.Status502
	s.Status503 += o.Status503
	s.Status504 += o.Status504
	s.TimedRequests += o.TimedRequests
	s.Over1s += o.Over1s
	s.Over5s += o.Over5s
	s.Over30s += o.Over30s
	for i := range s.Histogram {
		s.Histogram[i] += o.Histogram[i]
	}
	s.MaxMs = max(s.MaxMs, o.MaxMs)
	s.LinesSkipped += o.LinesSkipped
	s.BytesRead += o.BytesRead
	s.BehindBytes = o.BehindBytes
	s.Markers |= o.Markers
	s.P50Ms, s.P95Ms, s.P99Ms = s.percentile(50), s.percentile(95), s.percentile(99)
}
