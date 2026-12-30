package server

import (
	"context"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
)

// BL-821: network bytes a second as a percent of the link. The recorder reads the speed of the connected physical adapters once an
// hour (facts.links) and counts the bytes of the interfaces together, so the percent is of all those links together. It is worked
// out here, in the one series route, so the page, CLI, MCP and Code mode all get the same two lines.

// bbLinkLookBack is how far before the asked time the newest hourly facts reading is looked for.
const bbLinkLookBack = 2 * time.Hour

// bbLinkSum is the speed of the links of one facts reading, in megabits per second; 0 when there is none.
func bbLinkSum(f *blackbox.FactsGroup) int64 {
	if f == nil {
		return 0
	}
	var sum int64
	for _, l := range f.LinkMbps {
		if l.Mbps > 0 {
			sum += l.Mbps
		}
	}
	return sum
}

// linkMbpsBefore is the link speed of the newest facts reading shortly before t; 0 when none was recorded or it cannot be read.
// Only the hourly lines are decoded (bbFactsReadOptions).
func (b *blackboxHub) linkMbpsBefore(ctx context.Context, e bbsaved.Entry, t time.Time) int64 {
	_, samples, _, err := b.readSamplesWith(ctx, e, bbFactsReadOptions(), bbWindow{Start: t.Add(-bbLinkLookBack), End: t}.engine())
	if err != nil {
		return 0
	}
	var mbps int64
	var at time.Time
	for _, s := range samples {
		if n := bbLinkSum(s.Facts); n > 0 && !s.T.Before(at) {
			mbps, at = n, s.T
		}
	}
	return mbps
}

// addLinkPercent adds netInLinkPct and netOutLinkPct after the byte lines they come from. inWindow is the link speed read in the
// window itself; with 0 the reading shortly before t is used. With no known speed, or no network line, nothing is added: a percent
// is never guessed.
func (b *blackboxHub) addLinkPercent(ctx context.Context, e bbsaved.Entry, ans *bbSeriesAnswer, inWindow int64, t time.Time) {
	names := map[string][2]string{
		"netInBps":  {"netInLinkPct", "Network data in (percent of link speed)"},
		"netOutBps": {"netOutLinkPct", "Network data out (percent of link speed)"},
	}
	found := false
	for _, l := range ans.Lines {
		_, ok := names[l.Key]
		found = found || ok
	}
	if !found {
		return
	}
	mbps := inWindow
	if mbps <= 0 {
		mbps = b.linkMbpsBefore(ctx, e, t)
	}
	if mbps <= 0 {
		return
	}
	// Mbps * 1e6 / 8 bytes a second is 100 percent.
	div := float64(mbps) * 1250
	out := make([]bbSeriesLine, 0, len(ans.Lines)+len(names))
	for _, l := range ans.Lines {
		out = append(out, l)
		n, ok := names[l.Key]
		if !ok {
			continue
		}
		p := bbSeriesLine{Key: n[0], Group: l.Group, Label: n[1], Unit: "pct"}
		for _, v := range l.Points {
			for i := 1; i < len(v); i++ {
				v[i] /= div
			}
			p.Points = append(p.Points, v)
		}
		for _, v := range l.M4 {
			for i := 1; i < len(v); i++ {
				v[i] /= div
			}
			p.M4 = append(p.M4, v)
		}
		out = append(out, p)
	}
	ans.Lines = out
}
