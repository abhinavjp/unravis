package blackbox

import "errors"

// pathCounterSource is a counter source that can also say which counters it
// really holds (PDHSource does). Groups whose counters are independent use it
// to see what a tolerant open actually added.
type pathCounterSource interface {
	CounterSource
	Paths() []string
}

// The two tolerant opens as seams: tests replace them to script what a host
// has without a live PDH. Production code never reassigns them. Both return a
// nil interface on error (never a typed nil).
var (
	// openTolerantPDH leaves out a plain counter this host does not have.
	openTolerantPDH = func(paths []string) (pathCounterSource, error) {
		p, err := NewPDHSourceTolerant(paths)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	// openTolerantWildPDH also leaves out a wildcard whose whole object is missing.
	openTolerantWildPDH = func(paths []string) (pathCounterSource, error) {
		p, err := NewPDHSourceTolerantWild(paths)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
)

// notApplicableWhy is errNotApplicable with the plain reason attached. It is
// still errNotApplicable to errors.Is, so every existing "not applicable" rule
// (silent in Missing, no strike, a slow recheck) holds; the reason is kept for
// the diagnostics line written once when the recorder starts.
type notApplicableWhy struct{ why string }

func (e *notApplicableWhy) Error() string        { return errNotApplicable.Error() + ": " + e.why }
func (e *notApplicableWhy) Is(target error) bool { return target == errNotApplicable }

// notApplicableBecause builds the not-applicable answer with its reason.
func notApplicableBecause(why string) error { return &notApplicableWhy{why: why} }

// notApplicableReason returns the reason carried by err, or "" when there is none.
func notApplicableReason(err error) string {
	var w *notApplicableWhy
	if errors.As(err, &w) {
		return w.why
	}
	return ""
}

// iisAbsentFn says whether this PC positively has no IIS. A seam so tests need no registry; real recorders use the platform answer (BL-1230).
var iisAbsentFn = platformIISAbsent
