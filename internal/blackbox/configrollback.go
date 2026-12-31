package blackbox

// BL-1073: the roll-back the app screen asks for. It differs from RollbackConfig (typed by an administrator on the
// server) in two ways: it undoes only the change the person was shown, and it never switches query text back on
// without the same yes that switching it on needs. Both are decided under the change lock, on the settings and the
// snapshot that are then applied.

// ReasonConfirmQueryText: going back would keep query text again, and the person has not said yes to that.
const ReasonConfirmQueryText Reason = "confirm-query-text"

const (
	staleRollbackText   = "The settings have changed since this list was read, so nothing was changed. Read the changes again."
	confirmRollbackText = "Going back would keep the text of the heaviest queries again. Nothing was changed. Say yes to query text to go back."
)

// RollbackConfigAt undoes change number seq. It refuses, changing nothing, unless seq is the change whose earlier
// settings would be put back and the installed settings are still the ones that change left.
func (m *Manager) RollbackConfigAt(seq int, confirmQueryText bool) (ChangeResult, error) {
	op := ChangeOp{Verb: OpRollback}
	return m.change(op, func(cur Config, dir string) (Config, error) {
		lines, problem, err := ReadAudit(dir)
		if err != nil {
			return cur, applySaveError(err)
		}
		if problem != "" {
			return cur, auditBroken(problem)
		}
		line, found := auditLineAt(lines, seq)
		name, snap, err := latestSnapshot(dir)
		if err != nil {
			return cur, &ApplyError{Reason: ReasonNothingToRollBack, Message: "There is no earlier change to go back to."}
		}
		if seq < 1 || !found || (line.Result != "applied" && line.Result != "rollback") || name != snapName(seq) || line.After != hashConfig(cur) {
			return cur, refused(staleRollbackText)
		}
		want, terr := tunables(cur, snap)
		if terr != nil {
			return cur, refused("The earlier settings no longer fit the settings now in force.")
		}
		if !confirmQueryText && startsQueryText(cur, want) {
			return cur, &ApplyError{Reason: ReasonConfirmQueryText, Message: confirmRollbackText}
		}
		return want, nil
	})
}

// undoable is the change RollbackConfigAt would accept now, so a list never offers an undo that is then refused.
// A save that wrote no line in the list (from the app) leaves nothing to undo.
func (m *Manager) undoable(h ConfigHistory, dir string) int {
	if !h.Verified || h.Pending {
		return 0
	}
	progDir, _, err := m.changeDir()
	if err != nil {
		return 0
	}
	cur, err := LoadConfig(installedPaths(progDir).ConfigPath)
	if err != nil {
		return 0
	}
	name, snap, err := latestSnapshot(dir)
	if err != nil {
		return 0
	}
	if _, err := tunables(cur, snap); err != nil {
		return 0
	}
	for _, l := range h.Lines {
		if name == snapName(l.Seq) && (l.Result == "applied" || l.Result == "rollback") && l.After == hashConfig(cur) {
			return l.Seq
		}
	}
	return 0
}

// startsQueryText says whether going from cur to want switches query text on: the stored switch (which a later check
// could bring to life), or text actually being kept, or a larger size for one kept statement.
func startsQueryText(cur, want Config) bool {
	flag := func(c Config) bool { return c.SQL != nil && c.SQL.QueryText }
	wasOn, wasMax := cur.SQLQueryText()
	on, max := want.SQLQueryText()
	return (flag(want) && !flag(cur)) || (on && (!wasOn || max > wasMax))
}
