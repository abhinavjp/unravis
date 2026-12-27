package clioffline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// This file is the part of the offline reader that the one-shot ops reader (`unravis ops blackbox`, `unravis ops coverage`) uses: the
// samples of a window [from, to) cut to groups, read one hourly file at a time under a row budget and a byte budget, and the figure
// summary of a group over a window. It opens nothing itself: the Source it is given decides how files are opened (the ops reader gives
// one that opens with FILE_SHARE_DELETE). Nothing here writes.

// HoldsCaseData says whether the recordings folder dir holds case data (a case store, a sealed case file, a case key). The ops reader
// refuses such a folder; it does not take the folder from the caller, but it still keeps this rule. A folder that cannot be listed is
// not case data here: the reader reports that later.
func HoldsCaseData(dir string) bool {
	f, err := os.Open(dir) //nolint:gosec // the recordings folder of this server; only its names are read
	if err != nil {
		return false
	}
	entries, _ := f.ReadDir(maxEntries)
	_ = f.Close()
	return holdsCaseData(dir, entries)
}

// ValidGroup says whether name is a group of a sample (see GroupNames).
func ValidGroup(name string) bool {
	_, ok := groupCopiers[name]
	return ok
}

// CutGroups keeps the header of each sample (version, run, sequence, time, the groups that could not be read) and the figures of the
// named groups. Names that are not groups are ignored (check them with ValidGroup first).
func CutGroups(in []blackbox.Sample, groups []string) []blackbox.Sample {
	out := make([]blackbox.Sample, len(in))
	for i := range in {
		out[i] = blackbox.Sample{V: in[i].V, Run: in[i].Run, Seq: in[i].Seq, T: in[i].T, Missing: in[i].Missing}
		for _, g := range groups {
			if cp := groupCopiers[g]; cp != nil {
				cp(&in[i], &out[i]) //nolint:gosec // G602: out has the same length as in
			}
		}
	}
	return out
}

// GroupValues is the figures of one group of one sample as a JSON object: the group's own fields only, never the header. A group the
// sample does not hold gives an empty map (a missing reading is absent, never 0). Numbers keep their exact text (json.Number).
func GroupValues(s *blackbox.Sample, group string) map[string]any {
	cp := groupCopiers[group]
	if cp == nil {
		return map[string]any{}
	}
	var d blackbox.Sample
	cp(s, &d)
	raw, err := json.Marshal(d)
	if err != nil {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil || doc == nil {
		return map[string]any{}
	}
	for _, k := range []string{"v", "run", "seq", "t", "missing"} {
		delete(doc, k)
	}
	return doc
}

// groupPresent says, per group, whether a sample holds any reading of it.
var groupPresent = map[string]func(s *blackbox.Sample) bool{
	"cpu":                 func(s *blackbox.Sample) bool { return s.CPU != nil },
	"memory":              func(s *blackbox.Sample) bool { return s.MemAvail != nil || s.MemCommit != nil },
	"disk":                func(s *blackbox.Sample) bool { return s.DiskQueue != nil || s.DiskMs != nil || s.DiskFreePct != nil },
	"network":             func(s *blackbox.Sample) bool { return s.NetIn != nil || s.NetOut != nil },
	"volumes":             func(s *blackbox.Sample) bool { return len(s.Volumes) > 0 },
	"procs":               func(s *blackbox.Sample) bool { return len(s.Procs) > 0 || s.ProcStarts != nil || s.ProcBaseline },
	"logs":                func(s *blackbox.Sample) bool { return len(s.Logs) > 0 },
	"http":                func(s *blackbox.Sample) bool { return s.HTTP != nil },
	"iis":                 func(s *blackbox.Sample) bool { return s.IIS != nil },
	"iisLog":              func(s *blackbox.Sample) bool { return s.IISLog != nil },
	"diskCpu":             func(s *blackbox.Sample) bool { return s.DiskCPU != nil },
	"sqlHost":             func(s *blackbox.Sample) bool { return s.SQLHost != nil },
	"clr":                 func(s *blackbox.Sample) bool { return s.CLR != nil },
	"proc10":              func(s *blackbox.Sample) bool { return s.Proc10 != nil },
	"procIO":              func(s *blackbox.Sample) bool { return s.ProcIO != nil },
	"events":              func(s *blackbox.Sample) bool { return s.Events != nil },
	"tcp":                 func(s *blackbox.Sample) bool { return s.TCP != nil },
	"aspnet":              func(s *blackbox.Sample) bool { return s.ASPNET != nil },
	"memPressure":         func(s *blackbox.Sample) bool { return s.MemPressure != nil },
	"vm":                  func(s *blackbox.Sample) bool { return s.VM != nil },
	"httpErr":             func(s *blackbox.Sample) bool { return s.HTTPErr != nil },
	"netCore":             func(s *blackbox.Sample) bool { return s.NetCore != nil },
	"iisSites":            func(s *blackbox.Sample) bool { return s.IISSites != nil },
	"services":            func(s *blackbox.Sample) bool { return s.Services != nil },
	"dumps":               func(s *blackbox.Sample) bool { return s.Dumps != nil },
	"sqlLog":              func(s *blackbox.Sample) bool { return s.SQLLog != nil },
	"extraCounters":       func(s *blackbox.Sample) bool { return s.ExtraCounters != nil },
	"paths":               func(s *blackbox.Sample) bool { return s.Paths != nil },
	"facts":               func(s *blackbox.Sample) bool { return s.Facts != nil },
	"redis":               func(s *blackbox.Sample) bool { return s.Redis != nil },
	"mongo":               func(s *blackbox.Sample) bool { return s.Mongo != nil },
	"mongoOps":            func(s *blackbox.Sample) bool { return s.MongoOps != nil },
	blackbox.RedisLogName: func(s *blackbox.Sample) bool { return s.RedisLog != nil },
	blackbox.MongoLogName: func(s *blackbox.Sample) bool { return s.MongoLog != nil },
	blackbox.SaltLogName:  func(s *blackbox.Sample) bool { return s.SaltLog != nil },
}

// GroupsPresent lists, sorted, the groups that a sample holds a reading of.
func GroupsPresent(s *blackbox.Sample) []string {
	var out []string
	for name, has := range groupPresent {
		if has(s) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// WindowOptions says what ReadWindow reads and what it may spend.
type WindowOptions struct {
	// From and To are the window: From is included, To is not.
	From, To time.Time
	// AddRead is asked for every chunk of bytes taken from a recording file. False means the byte budget is spent: that chunk is dropped
	// and the read stops. Nil means no limit.
	AddRead func(n int64) bool
	// Each gets the samples of the window from one hourly file, in time order, oldest file first. False stops the read (a row budget is
	// spent). The slice is only valid during the call.
	Each func(samples []blackbox.Sample) bool
}

// WindowRead is what a ReadWindow got and what stopped it.
type WindowRead struct {
	Report blackbox.ReadReport
	// BytesCut: the byte budget was spent before the window was read to its end.
	BytesCut bool
	// Stopped: Each asked to stop.
	Stopped bool
	// Interrupted: the context ended (the wall cap or a cancel) before the window was read to its end.
	Interrupted bool
}

// Complete is true when nothing cut the read: no budget, no stop, no interruption, no file that could not be read.
func (w WindowRead) Complete() bool {
	return !w.BytesCut && !w.Stopped && !w.Interrupted && !w.Report.CoverageIncomplete()
}

// ReadWindow reads the hourly files of the manifest that overlap [From, To), one file at a time, and hands the samples of each to Each.
// Only one hour is held in memory at once. It stops, and says why, when a budget is spent or the context ends; what was read before is
// kept. A file that cannot be read is told in the report and the next one is tried (an hour that was not read is a gap, never zeros).
//
// An error is returned only for a read that cannot start (too many Blackbox reads in this process); a cap or a context that ends is
// not an error.
func ReadWindow(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt WindowOptions) (WindowRead, *clicore.Error) {
	var out WindowRead
	files := windowFiles(m, opt.From, opt.To)
	cs := &countSource{Source: src, add: opt.AddRead}
	for _, f := range files {
		if ctx.Err() != nil {
			out.Interrupted = true
			break
		}
		samples, rep, err := blackbox.ReadSamples(ctx, cs, blackbox.Manifest{Files: []blackbox.FileEntry{f}}, opt.From, opt.To)
		out.Report.Files += rep.Files
		out.Report.Samples += rep.Samples
		out.Report.Torn = append(out.Report.Torn, rep.Torn...)
		out.Report.Dropped = append(out.Report.Dropped, rep.Dropped...)
		out.Report.Missing = append(out.Report.Missing, rep.Missing...)
		out.Report.Corrupt = append(out.Report.Corrupt, rep.Corrupt...)
		out.Report.Newer = out.Report.Newer || rep.Newer
		out.Report.Capped = out.Report.Capped || rep.Capped
		out.Report.Limited = out.Report.Limited || rep.Limited
		if err != nil {
			switch {
			case ctx.Err() != nil:
				out.Interrupted = true
			case blackbox.KindOf(err) == blackbox.ReadBusy:
				return out, clicore.NewError(clicore.CodeIncomplete, "Too many Blackbox reads are running in this process.", "")
			}
		}
		if len(samples) > 0 && opt.Each != nil && !opt.Each(samples) {
			out.Stopped = true
			break
		}
		if cs.cut {
			out.BytesCut = true
			break
		}
		if out.Interrupted || rep.Limited {
			break
		}
	}
	return out, nil
}

// windowFiles is the files of the manifest that can hold a sample of [from, to): valid names only, each once, oldest first.
func windowFiles(m blackbox.Manifest, from, to time.Time) []blackbox.FileEntry {
	var out []blackbox.FileEntry
	for _, f := range uniqueFiles(m.Files) {
		if !blackbox.ValidFileName(f.Name) {
			continue
		}
		if !f.Hour.Before(to) || !f.Hour.Add(time.Hour).After(from) {
			continue
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hour.Before(out[j].Hour) })
	return out
}

// countChunk is the most that one read of a file takes at once, so a byte budget is judged in small steps.
const countChunk = 64 << 10

var errBytesCut = errors.New("the byte budget is spent")

// countSource counts the bytes the reader takes from the files, through add, and fails the read once add says no. After that it opens
// nothing more.
type countSource struct {
	blackbox.Source
	add func(int64) bool
	cut bool
}

func (c *countSource) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if c.cut {
		return nil, errBytesCut
	}
	rc, err := c.Source.OpenFile(ctx, name)
	if err != nil {
		return nil, err
	}
	return &countReader{rc: rc, c: c}, nil
}

type countReader struct {
	rc io.ReadCloser
	c  *countSource
}

func (r *countReader) Read(p []byte) (int, error) {
	if r.c.cut {
		return 0, errBytesCut
	}
	if len(p) > countChunk {
		p = p[:countChunk]
	}
	n, err := r.rc.Read(p)
	if n > 0 && r.c.add != nil && !r.c.add(int64(n)) {
		r.c.cut = true // these bytes were not paid for: they are dropped
		return 0, errBytesCut
	}
	return n, err
}

func (r *countReader) Close() error { return r.rc.Close() }

// SamplesInGroups reads the samples of [From, To) cut to groups. Each sample is one row: addRow is asked once per sample, and false
// stops the read (the row budget is spent; that sample is not returned). The result is in time order.
func SamplesInGroups(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt WindowOptions, groups []string, addRow func() bool) ([]blackbox.Sample, WindowRead, *clicore.Error) {
	var rows []blackbox.Sample
	opt.Each = func(samples []blackbox.Sample) bool {
		for i := range samples {
			if addRow != nil && !addRow() {
				return false
			}
			rows = append(rows, CutGroups(samples[i:i+1], groups)[0])
		}
		return true
	}
	wr, e := ReadWindow(ctx, src, m, opt)
	return rows, wr, e
}

// GroupSummary is the figure summary of one group over a window.
type GroupSummary struct {
	Group   string
	Figures []Figure
	// Capped: the group has more figures than one summary lists; the first ones are kept.
	Capped bool
}

// SummarizeGroups reads [From, To) and gives, per group, count, min, max and mean of each numeric figure. No sample is kept. The samples
// seen are also given to seen (when not nil) so the caller can find gaps without a second read; false from seen stops the read.
func SummarizeGroups(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt WindowOptions, groups []string, seen func(samples []blackbox.Sample) bool) ([]GroupSummary, WindowRead, *clicore.Error) {
	sums := make([]*summarizer, len(groups))
	for i := range groups {
		sums[i] = newSummarizer()
	}
	opt.Each = func(samples []blackbox.Sample) bool {
		for i, g := range groups {
			sums[i].add(CutGroups(samples, []string{g}))
		}
		return seen == nil || seen(samples)
	}
	wr, e := ReadWindow(ctx, src, m, opt)
	out := make([]GroupSummary, len(groups))
	for i, g := range groups {
		out[i] = GroupSummary{Group: g, Figures: sums[i].figures(), Capped: sums[i].capped}
	}
	return out, wr, e
}
