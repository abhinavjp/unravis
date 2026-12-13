package tracingview

import "time"

// Answer is what POST /api/cases/{id}/suspects sends: the verdict of every suspect in catalogue order, and how the rail ranks them. The bars and the
// events of the lanes are not repeated; the lane states (with the plain reason for each) are, so a reader can see what the verdicts stand on.
type Answer struct {
	CaseID         string         `json:"caseId"`
	AsOf           time.Time      `json:"asOf"`
	Window         Window         `json:"window"`
	Suspects       []Suspect      `json:"suspects"`
	Ranking        Ranking        `json:"ranking"`
	Counts         map[string]int `json:"counts"`
	CatalogueTotal int            `json:"catalogueTotal"`
	AnyLaneRead    bool           `json:"anyLaneRead"`
	Lanes          []LaneBrief    `json:"lanes"`
	Warnings       []string       `json:"warnings"`
	Truncated      bool           `json:"truncated"`
}

// Ranking lists suspect ids as the rail does: the data checks pinned first, then the top of the list, then the rest, and last the ones ruled out.
type Ranking struct {
	Pinned   []string `json:"pinned"`
	Top      []string `json:"top"`
	Rest     []string `json:"rest"`
	RuledOut []string `json:"ruledOut"`
	// AnyRanked is false when no suspect rose to orange or red, so nothing is ranked.
	AnyRanked bool `json:"anyRanked"`
}

// LaneBrief is a lane without its bars: its state, what it counted, and why it is empty or partial.
type LaneBrief struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	State      string `json:"state"`
	Total      int64  `json:"total"`
	Why        string `json:"why"`
	ReasonCode string `json:"reasonCode"`
}

// AnswerFor works out the verdicts and the ranking of one tracing answer.
func AnswerFor(r Response) Answer {
	list := EvaluateSuspects(r)
	top := SuspectsView(list, false)
	all := SuspectsView(list, true)
	rest := []Suspect{}
	topIDs := map[string]bool{}
	for _, s := range top.Shown {
		topIDs[s.ID] = true
	}
	for _, s := range all.Shown {
		if !topIDs[s.ID] {
			rest = append(rest, s)
		}
	}
	lanes := make([]LaneBrief, 0, len(r.Lanes))
	for _, l := range r.Lanes {
		var total int64
		for _, b := range l.Buckets {
			total += b.Count
		}
		code, why := Why(l, r.Window)
		lanes = append(lanes, LaneBrief{Key: l.Key, Label: LaneName(l.Key), State: l.State, Total: total, Why: why, ReasonCode: code})
	}
	warnings := r.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	return Answer{CaseID: r.CaseID, AsOf: r.AsOf, Window: r.Window, Suspects: list, CatalogueTotal: CatalogueTotal, AnyLaneRead: AnyLaneRead(r),
		Counts: all.Counts, Lanes: lanes, Warnings: warnings, Truncated: r.Truncated,
		Ranking: Ranking{Pinned: idsOf(all.Pinned), Top: idsOf(top.Shown), Rest: idsOf(rest), RuledOut: idsOf(all.Green), AnyRanked: all.AnyRanked}}
}

func idsOf(list []Suspect) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, s.ID)
	}
	return out
}
