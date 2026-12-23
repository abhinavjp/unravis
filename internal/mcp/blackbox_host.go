package mcp

import (
	"api-audit-explorer/internal/timewin"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RC wish list R2 and R7: an AI host reads recorded Blackbox data by host name and UTC window, with citable record ids and explicit
// gaps. This file holds the shared parts: the id-or-host choice, the UTC rule for a window, the record ids and the gap arithmetic.
// Nothing here reaches the dashboard except through bbRequest, so the allow-list, the rate counter and the scope refusal still apply.

const (
	bbMaxHostChoices = 20 // names listed in an unknown-host or ambiguous-host error
	bbMaxLineGaps    = 20 // missing stretches reported for one line
	bbStaleAfter     = 5 * time.Minute
	bbTailWindow     = 10 * time.Minute
)

const bbUTCNote = "Every time in the answer is RFC3339 UTC (ends in Z)."

// bbParseStamp reads one window edge. A time without a zone is refused, never read as UTC: the person and the host may be in different
// zones, and a silent guess would move the window. An offset is accepted and converted to UTC.
func bbParseStamp(name, v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, coded(CodeInvalidArguments, name+" is required: an RFC3339 time with a zone, for example 2026-12-01T09:00:00Z")
	}
	t, ok := timewin.ParseStamp(v)
	if !ok {
		return time.Time{}, coded(CodeInvalidArguments, name+" must be an RFC3339 time with a zone, for example 2026-12-01T09:00:00Z (Z means UTC; +04:00 style offsets are converted to UTC). A time without a zone is refused, not read as UTC")
	}
	return t, nil
}

// bbParseWindow reads and checks a start and end given as text.
// bbParseRange is bbParseWindow without the 24 hour cap, for blackbox_get_series: the app bounds each read and says in coveredFrom
// how far it got.
func bbParseRange(start, end string) (time.Time, time.Time, error) {
	s, err := bbParseStamp("start", start)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	e, err := bbParseStamp("end", end)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !e.After(s) || s.Year() < 1970 || e.Year() > 9999 {
		return time.Time{}, time.Time{}, coded(CodeInvalidArguments, "start and end are required RFC3339 times, from 1970 on, with end after start")
	}
	if s.After(time.Now()) {
		return time.Time{}, time.Time{}, coded(CodeInvalidArguments, "start is in the future: nothing is recorded there yet")
	}
	return s, e, nil
}

func bbParseWindow(start, end string) (time.Time, time.Time, error) {
	s, err := bbParseStamp("start", start)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	e, err := bbParseStamp("end", end)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if err := bbWindow(s, e); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return s, e, nil
}

// bbItems returns the list of saved Blackboxes: the 30 second cache when it is fresh, else one list call (which counts against the
// rate limit like any other).
func (b *Bridge) bbItems(ctx context.Context) ([]BlackboxItem, bool, error) {
	items, _, cached, err := b.bbStatusList(ctx, true)
	return items, cached, err
}

// bbTarget is the Blackbox a call is about: its id, and its list entry when the list was read to find it.
type bbTarget struct {
	ID   string
	Item *BlackboxItem
}

// bbResolve turns the id or host argument into one Blackbox. need says that one of the two is required. An unknown or ambiguous host
// is a plain error that lists the choices, so the caller can pick an id.
func (b *Bridge) bbResolve(ctx context.Context, id, host *string, need bool) (bbTarget, error) {
	switch {
	case id != nil && host != nil:
		return bbTarget{}, coded(CodeInvalidArguments, "give exactly one of id or host, not both")
	case id != nil:
		if err := bbParseID(*id); err != nil {
			return bbTarget{}, err
		}
		return bbTarget{ID: *id}, nil
	case host == nil:
		if need {
			return bbTarget{}, coded(CodeInvalidArguments, "give exactly one of id (from blackbox_get_status) or host (the name of the Blackbox, which is the Salt minion id)")
		}
		return bbTarget{}, nil
	}
	want := strings.TrimSpace(*host)
	if want == "" {
		return bbTarget{}, coded(CodeInvalidArguments, "host must be the name of a Blackbox as blackbox_get_status shows it")
	}
	items, _, err := b.bbItems(ctx)
	if err != nil {
		return bbTarget{}, err
	}
	var hits []int
	for i := range items {
		if strings.EqualFold(strings.TrimSpace(items[i].Name), want) {
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 1:
		it := items[hits[0]]
		return bbTarget{ID: it.ID, Item: &it}, nil
	case 0:
		return bbTarget{}, coded(CodeInvalidArguments, "no saved Blackbox has that host name. "+bbChoices(items, false))
	default:
		sub := make([]BlackboxItem, len(hits))
		for i, h := range hits {
			sub[i] = items[h]
		}
		return bbTarget{}, coded(CodeInvalidArguments, "more than one saved Blackbox has that host name; use the id of the one you mean. "+bbChoices(sub, true))
	}
}

// bbChoices lists host names (and ids when withID) for an error text. Names come from the monitored side, so they pass cleanText.
func bbChoices(items []BlackboxItem, withID bool) string {
	if len(items) == 0 {
		return "No Blackbox is saved yet."
	}
	parts := make([]string, 0, len(items))
	for i, it := range items {
		if i == bbMaxHostChoices {
			parts = append(parts, "and "+strconv.Itoa(len(items)-bbMaxHostChoices)+" more")
			break
		}
		name := cleanText(it.Name)
		if withID {
			name += " (" + it.ID + ")"
		}
		parts = append(parts, name)
	}
	return "Choices: " + strings.Join(parts, ", ") + "."
}

// bbNameOf is the host name of a Blackbox for the answer: from the list entry that was read, else from the cached list. It never makes a
// call, so a name can be missing.
func (b *Bridge) bbNameOf(t bbTarget) string {
	if t.Item != nil {
		return cleanText(t.Item.Name)
	}
	if items, _, ok := b.bbCachedList(); ok {
		for _, it := range items {
			if it.ID == t.ID {
				return cleanText(it.Name)
			}
		}
	}
	return ""
}

// ---- citable record ids ----

// bbRecID is the stable id of one returned record: the Blackbox id, a kind and the record's UTC time, plus a short hash of text that tells
// two records of the same kind and time apart. The same recording read again gives the same ids. It holds no path, address or key.
func bbRecID(id, kind string, t time.Time, disc string) string {
	out := id + ":" + kind
	if !t.IsZero() {
		out += ":" + t.UTC().Format(time.RFC3339)
	}
	if disc != "" {
		sum := sha256.Sum256([]byte(disc))
		out += ":" + hex.EncodeToString(sum[:3])
	}
	return out
}

// ---- gaps ----

// BlackboxStretch is a stretch of the window in which a line has no reading. It is a gap, never a run of zeros.
type BlackboxStretch struct {
	RecordID string    `json:"recordId"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Seconds  int       `json:"seconds"`
}

// bbStretches finds the stretches of [start,end] that no bucket covers. times are bucket start times in milliseconds. A neighbour more
// than one and a half buckets away means at least one whole bucket has no reading. At the start of the window one whole bucket is enough:
// the first bucket sits at the window start, so the first reading a whole bucket or more after it means the first bucket is missing.
// With no times at all the whole window is one stretch.
//
// The id of a stretch is keyed on a time that does not move with the window asked for: the start of the missing run for a middle or a
// trailing stretch, and the end of the run (the first reading after it) for a leading one, because its start is the window start.
func bbStretches(id, kind, disc string, times []int64, start, end time.Time, bucketSeconds int) []BlackboxStretch {
	bucket := int64(max(bucketSeconds, 1)) * 1000
	startMs, endMs := start.UnixMilli(), end.UnixMilli()
	mk := func(from, to, idAt int64) BlackboxStretch {
		f, t := time.UnixMilli(from).UTC(), time.UnixMilli(to).UTC()
		return BlackboxStretch{RecordID: bbRecID(id, kind, time.UnixMilli(idAt).UTC(), disc), From: f, To: t, Seconds: int((to - from) / 1000)}
	}
	if len(times) == 0 {
		return []BlackboxStretch{mk(startMs, endMs, startMs)}
	}
	ts := slices.Clone(times)
	slices.Sort(ts)
	var out []BlackboxStretch
	if ts[0]-startMs >= bucket {
		out = append(out, mk(startMs, ts[0], ts[0]))
	}
	for i := 1; i < len(ts); i++ {
		if (ts[i]-ts[i-1])*2 >= bucket*3 {
			out = append(out, mk(ts[i-1]+bucket, ts[i], ts[i-1]+bucket))
		}
	}
	if last := ts[len(ts)-1]; (endMs-last)*2 >= bucket*3 {
		out = append(out, mk(last+bucket, endMs, last+bucket))
	}
	return out
}

// bbEventRecID is the id of one event id count. It has no time (the count covers the whole window) and is made from the Blackbox id, the
// channel, the event id, the level and (when recorded) the provider code, which are what the recorder counts by.
func bbEventRecID(id string, e BlackboxEventID) string {
	disc := strconv.Itoa(e.Channel) + "/" + strconv.FormatUint(uint64(e.EventID), 10) + "/" + strconv.Itoa(e.Level)
	if e.Provider != 0 {
		disc += "/p" + strconv.Itoa(e.Provider) // two providers' same id stay apart; old recordings keep their ids
	}
	return bbRecID(id, "event", time.Time{}, disc)
}

// pointTimes is the time in milliseconds of each [time, average, low, high] point.
func pointTimes(points [][]float64) []int64 {
	out := make([]int64, 0, len(points))
	for _, p := range points {
		if len(p) > 0 {
			out = append(out, int64(p[0]))
		}
	}
	return out
}
