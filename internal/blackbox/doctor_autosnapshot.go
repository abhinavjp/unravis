package blackbox

import "fmt"

// The automatic snapshots in the doctor (BL-697). Like the collections it is beside the checks and never changes the verdict, and
// every text comes from the reason, so a door believes the reason and nothing else.

// DoctorAutoSnapshots says whether the automatic snapshots a person switched on can and do work. A report has none when no
// trigger is on.
type DoctorAutoSnapshots struct {
	State  DoctorState `json:"state"`
	Reason string      `json:"reason"`
	Say    string      `json:"say"`
	Fix    []string    `json:"fix,omitempty"`
}

// Reasons of the automatic snapshots, a closed set.
const (
	autoDoctorReady      = "ready"
	autoDoctorUnreadable = "list-unreadable"
	autoDoctorNotWatched = "cannot-fire"
	autoDoctorFailed     = "last-one-failed"
	autoDoctorSkipped    = "last-one-skipped"
	autoDoctorDisk       = "no-space-for-one"
)

const autoDoctorLook = "See the list and the reason of each one: unravis-blackbox status"

var autoDoctorEntries = map[string]DoctorAutoSnapshots{
	autoDoctorReady:      {State: DoctorOK, Say: "Automatic snapshots are on, and nothing stops them."},
	autoDoctorUnreadable: {State: DoctorUnknown, Say: "Automatic snapshots are on, but their list could not be read, so it is not known whether one was made.", Fix: []string{"Run this again as an administrator."}},
	autoDoctorNotWatched: {State: DoctorWarn, Say: "A trigger of the automatic snapshots is on but can never fire, because the collector it reads is off.",
		Fix: []string{"See which one: unravis-blackbox status", "Switch its collector on: unravis-blackbox config set host.dumps on (crash dumps), host.services on (service restarts) or sql.host on (SQL blocking)"}},
	autoDoctorFailed:  {State: DoctorWarn, Say: "The last automatic snapshot could not be made.", Fix: []string{autoDoctorLook, "Make one now: unravis-blackbox bundle"}},
	autoDoctorSkipped: {State: DoctorWarn, Say: "The last automatic snapshot was left out on purpose.", Fix: []string{autoDoctorLook}},
	autoDoctorDisk:    {State: DoctorWarn, Say: "The last automatic snapshot was not made, so that the recordings drive does not run out of space.", Fix: []string{"Free some space on the recordings drive.", autoDoctorLook}},
}

// RebuildAutoDoctor writes the entry of a reason, or nil for a reason this build does not know.
func RebuildAutoDoctor(in *DoctorAutoSnapshots) *DoctorAutoSnapshots {
	if in == nil {
		return nil
	}
	e, ok := autoDoctorEntries[in.Reason]
	if !ok {
		return nil
	}
	e.Reason, e.Fix = in.Reason, append([]string(nil), e.Fix...)
	return &e
}

// judgeAutoSnapshots gives the first thing that is wrong. s is nil when no trigger is on and none was ever made.
func judgeAutoSnapshots(s *AutoSnapshotStatus) *DoctorAutoSnapshots {
	if s == nil || len(s.On) == 0 {
		return nil
	}
	reason := autoDoctorReady
	switch {
	case s.Unreadable:
		reason = autoDoctorUnreadable
	case len(s.NotWatched) > 0:
		reason = autoDoctorNotWatched
	case len(s.Items) == 0:
	case s.Items[0].Result == AutoFailed && s.Items[0].Reason != string(SnapStopped):
		reason = autoDoctorFailed
	case s.Items[0].Reason == string(SnapDriveFull) || s.Items[0].Reason == string(SnapNoReading):
		reason = autoDoctorDisk
	case s.Items[0].Result == AutoSkipped:
		reason = autoDoctorSkipped
	}
	return RebuildAutoDoctor(&DoctorAutoSnapshots{Reason: reason})
}

// AutoDoctorLines is the one text form of the entry for every door.
func AutoDoctorLines(d *DoctorAutoSnapshots) []string {
	if d == nil {
		return nil
	}
	out := []string{"Automatic snapshots (not counted in the verdict): " + d.Say}
	for i, f := range d.Fix {
		out = append(out, fmt.Sprintf("  %d. %s", i+1, f))
	}
	return out
}
