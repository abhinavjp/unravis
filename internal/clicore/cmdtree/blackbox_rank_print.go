package cmdtree

import (
	"io"
	"strconv"
	"strings"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/clicore"
)

var bbRankHeader = []string{"SINCE", "FIGURE", "WENT", "NORMAL", "FURTHEST", "UNIT", "LINE"}

// bbRankTables prints the two lists of --rank (BL-1012), or the note that says why both are empty.
func bbRankTables(w io.Writer, r *bbrank.Ranked) error {
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	for _, l := range []struct {
		head string
		list bbrank.List
	}{{"Figures that changed first, in time order:", r.ChangedFirst}, {"Figures that changed most:", r.ChangedMost}} {
		if len(l.list.Items) == 0 {
			continue
		}
		if err := writeLine(w, "\n"+l.head); err != nil {
			return err
		}
		rows := make([][]string, len(l.list.Items))
		for i, it := range l.list.Items {
			rows[i] = []string{it.At, it.Label, it.Direction, num(it.Normal), num(it.Peak), it.Unit, it.Key}
		}
		if err := clicore.WriteTable(w, bbRankHeader, rows); err != nil {
			return err
		}
		if err := writeLine(w, l.list.Items[0].Says); err != nil {
			return err
		}
		if l.list.Omitted > 0 {
			if err := writeLine(w, itoa(l.list.Omitted)+" more figures changed and are not in this table."); err != nil {
				return err
			}
		}
	}
	if r.NotTestable > 0 {
		var names []string
		for _, u := range r.Unranked {
			if u.Reason == bbrank.ReasonLowNormal || u.Reason == bbrank.ReasonHighNormal {
				names = append(names, u.Key)
			}
		}
		line := "\nChanged, but could not be judged by this rule: " + itoa(r.NotTestable)
		if len(names) > 0 {
			line += " (" + strings.Join(names, ", ") + ")"
		}
		if err := writeLine(w, line+"."); err != nil {
			return err
		}
	}
	if len(r.NotLookedAt) > 0 {
		if err := writeLine(w, "\nNot looked at: "+strings.Join(r.NotLookedAt, "; ")+"."); err != nil {
			return err
		}
	}
	return writeLine(w, r.Note+"\n")
}
