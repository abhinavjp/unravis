package blackbox

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// One plain sentence per card, for the doors that have no screen (the command line, the AI tools, Code mode). The Charts screen writes the
// same facts in the approved prototype's own words, in the time zone the person chose (web/src/lib/blackboxSqlChecks.ts).

var sqlCardTitles = map[string]string{
	SQLCardCPU: "SQL Server processor share", SQLCardBackups: "Backups", SQLCardChecks: "Consistency checks and damaged pages",
	SQLCardJobs: "Agent jobs", SQLCardQueryStore: "Slowest query plans (Query Store)",
}

// SQLCardTitle is the title of a card.
func SQLCardTitle(id string) string { return sqlCardTitles[id] }

var sqlCardStateSay = map[string]string{
	SQLCardNotTicked:    "Not recorded: this check is not ticked in What to record.",
	SQLCardNoPermission: "The recorder may not read this. An administrator runs the script in fix, then restarts the Blackbox SQL service.",
	SQLCardRefused:      "SQL Server refuses the recorder: the sign-in failed, or the login holds more rights than the recorder accepts.",
	SQLCardOff:          "The recorder stopped asking after 10 failures. It asks again when the Blackbox SQL service restarts.",
	SQLCardFailing:      "The last tries to read this failed. The recorder tries again by itself.",
	SQLCardNotSupported: "This SQL Server does not have what this check reads.",
	SQLCardNoDatabases:  "No database has Query Store on.",
	SQLCardNoReading:    "No reading yet in this window.",
	SQLCardUnknown:      "No reading in this window, and the recorder does not say why. A newer recorder does.",
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// SQLCardSay is the card in one sentence.
func SQLCardSay(c SQLCheckCard) string {
	if c.State == SQLCardNotTicked && c.ID == SQLCardQueryStore {
		return "Query Store reading is off. Turn it on, on the server: unravis-blackbox config set sql.queryStore on"
	}
	if c.State != SQLCardReading {
		return sqlCardStateSay[c.State]
	}
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	switch {
	case c.CPU != nil:
		add("SQL Server used %.0f%% of the processors on average and %d%% at most.", c.CPU.AvgPct, c.CPU.MaxPct)
		if c.CPU.HighSec >= SQLCPUHighSec {
			add("It held %d%% or more for %s.", SQLCPUHighPct, plural(c.CPU.HighSec/60, "minute", "minutes"))
		}
	case c.Backups != nil:
		b := c.Backups
		add("%s read.", plural(b.Databases, "database", "databases"))
		if b.NoFull > 0 {
			add("%s without a full backup in 35 days.", plural(b.NoFull, "database", "databases"))
		}
		if b.LogLate > 0 {
			add("%s without a log backup in the last 24 hours.", plural(b.LogLate, "database", "databases"))
		}
		if b.Bad == 0 && b.Databases > 0 && !b.Cut {
			add("Every database has a recent backup.")
		}
	case c.Checks != nil:
		k := c.Checks
		if k.Pages {
			add("%s.", plural(k.Damaged, "damaged page", "damaged pages"))
		}
		if k.Dates {
			add("%s without a clean consistency check in 14 days (%d never).", plural(k.Late, "database", "databases"), k.Never)
		}
	case c.Jobs != nil:
		if c.Jobs.Failed != nil {
			add("%s in the last day.", plural(*c.Jobs.Failed, "failed job run", "failed job runs"))
		}
		if c.Jobs.Running != nil {
			add("%s now.", plural(*c.Jobs.Running, "job running", "jobs running"))
		}
	case c.QueryStore != nil:
		q := c.QueryStore
		if q.Changed > 0 {
			add("%s with one plan at least %d times slower than another. Look at %s first.", plural(q.Changed, "query", "queries"), SQLPlanSlowRatio, q.Query)
		} else {
			add("No query has a plan that is much slower than another.")
		}
		if q.Uncompared > 0 {
			add("%s with a faster plan that is not among the longest plans the Blackbox keeps, so the two were not compared.", plural(q.Uncompared, "query", "queries"))
		}
		if q.LongestMs != nil {
			add("Longest run %.0f ms.", *q.LongestMs)
		}
		if q.Unread > 0 {
			add("%s could not be read.", plural(q.Unread, "database", "databases"))
		}
	}
	for _, w := range c.Without {
		add("No reading of %s (%s).", w.Check, w.State)
	}
	return strings.Join(out, " ")
}

// SQLCheckDoor is a card as the doors without a screen give it: with its title and its sentence.
type SQLCheckDoor struct {
	Title string `json:"title"`
	Say   string `json:"say"`
	SQLCheckCard
}

// SQLCheckDoors gives the cards of the asked sub-selectors for a door without a screen. Always a list, never nil.
func SQLCheckDoors(cards []SQLCheckCard, selectors []string) []SQLCheckDoor {
	out := []SQLCheckDoor{}
	for _, c := range SQLCardsFor(cards, selectors) {
		out = append(out, SQLCheckDoor{Title: SQLCardTitle(c.ID), Say: SQLCardSay(c), SQLCheckCard: c})
	}
	return out
}

// IsSQLCardSelector says whether a sub-selector has a card.
func IsSQLCardSelector(sel string) bool {
	for _, k := range sqlCardKinds {
		if slices.Contains(SQLExtraKindsOf(sel), k.kinds[0]) {
			return true
		}
	}
	return false
}
