package capture

import (
	"fmt"
	"strings"
)

// HumanBytes writes a byte count with a binary unit.
func HumanBytes(n uint64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	f, i := float64(n), 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// known writes a number, or "unknown" for one that was not told.
func known[T int | uint64](n *T) string {
	if n == nil {
		return "unknown"
	}
	return fmt.Sprint(*n)
}

// FormatText is the console form of a result.
func FormatText(r SavedCapture) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Capture %s (%s, asked for %d s)\nState: %s\n%s\n", r.ID, r.StartedUTC, r.Seconds, r.State, r.Say)
	if n := r.Network; n != nil {
		fmt.Fprintf(&b, "\nSent %s, received %s in %d events (layout %s). Lost events: %s, lost buffers: %s, not counted: %d.\n",
			HumanBytes(n.SentBytes), HumanBytes(n.ReceivedBytes), n.Events, n.Layout, known(n.LostEvents), known(n.LostBuffers), n.NotCounted)
		if n.OrphanStopped {
			b.WriteString("A capture session left behind by an earlier run was stopped first.\n")
		}
		if len(n.Programs) == 0 {
			b.WriteString("No program sent or received anything in this time.\n")
		} else {
			fmt.Fprintf(&b, "\n%-40s %12s %12s %12s %12s\n", "Program", "Sent", "Received", "TCP", "UDP")
		}
		for _, p := range n.Programs {
			fmt.Fprintf(&b, "%-40s %12s %12s %12s %12s\n", p.Name, HumanBytes(p.SentBytes), HumanBytes(p.ReceivedBytes), HumanBytes(p.TCPBytes), HumanBytes(p.UDPBytes))
		}
	}
	if d := r.Defender; d != nil && (r.State == StateOK || r.State == StateIncomplete) {
		if d.RunningMode != "" {
			fmt.Fprintf(&b, "\nDefender running mode: %s. Scans listed: %s.\n", d.RunningMode, known(d.Scans))
		}
		for _, sec := range []struct {
			title string
			rows  []ScanCost
		}{{"By program", d.Processes}, {"By file extension", d.Extensions}, {"By scan type", d.ScanTypes}} {
			fmt.Fprintf(&b, "\n%-40s %10s %14s\n", sec.title, "Scans", "Total ms")
			if len(sec.rows) == 0 && sec.title == "By scan type" && d.Scans == nil {
				b.WriteString("(could not be read)\n")
			} else if len(sec.rows) == 0 {
				b.WriteString("(nothing was scanned in this time)\n")
			}
			for _, c := range sec.rows {
				ms := "unknown"
				if c.TotalMs != nil {
					ms = fmt.Sprintf("%.1f", *c.TotalMs)
				}
				fmt.Fprintf(&b, "%-40s %10d %14s\n", c.Name, c.Count, ms)
			}
		}
	}
	return b.String()
}

// FormatList is the console form of the list of results.
func FormatList(list []SavedSummary) string {
	if len(list) == 0 {
		return "No capture has been saved on this PC.\n" + HowToStart + "\n"
	}
	var b strings.Builder
	for _, s := range list {
		fmt.Fprintf(&b, "%-28s %-11s %4d s  %s\n", s.ID, s.State, s.Seconds, s.StartedUTC)
	}
	return b.String()
}
