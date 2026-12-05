package blackbox

// Target-only metric reads for the per-process groups (procIO, proc10).
//
// PDH charges per formatted counter, and a host runs hundreds of processes while
// the owner follows a handful. A scoped source reads the identity counters (ID
// Process, Elapsed Time) for every process, because PDH names instances by
// enumeration order (name#N) and the (PID, creation) join needs them, and the
// metric counters only for the instances that joined a selected target. The join
// is unchanged: it still runs on the identity readings of the same collect.

// procScoper is implemented by PDHSource (and by fakes).
type procScoper interface {
	Scoped() bool
	SetScoped(on bool)
	SetMetricInstances(set map[string]bool) (bool, error)
}

// procScope is a group's side of the scope: which instances currently have
// metric handles, and whether the scope is on (it is off after a failed change,
// when the group reads every instance as before).
type procScope struct {
	src     procScoper // nil: the source cannot scope
	on      bool
	current map[string]bool
	// force makes the next apply set the handles even when the chosen set looks unchanged: after a
	// fallback every instance still holds metric handles, so an empty choice must still remove them.
	force bool
	// retryNext is set when the fallback's own refresh failed: the next round tries the target-only
	// read again without waiting for a process-set change (which on a quiet host may be far away).
	retryNext bool
}

func newProcScope(src CounterSource) *procScope {
	s, ok := src.(procScoper)
	if !ok || !s.Scoped() {
		return &procScope{}
	}
	return &procScope{src: s, on: true, current: map[string]bool{}}
}

// specPaths returns the paths the engine specs are built from. Under the scope the
// source lists metric handles for the chosen instances only, so every metric
// counter is generated for every instance that has an ID Process path: the spec
// set is the one the all-instance read gives, and Reconcile behaves the same.
func (s *procScope) specPaths(paths, metrics []string) []string {
	if s.src == nil || !s.on {
		return paths
	}
	have := make(map[string]bool, len(paths))
	out := append([]string(nil), paths...)
	for _, p := range paths {
		have[p] = true
	}
	for _, p := range paths {
		inst, counter, ok := parseProcIOPath(p)
		if !ok || counter != "ID Process" {
			continue
		}
		for _, m := range metrics {
			mp := procIOPrefix + inst + `)\` + m
			if !have[mp] {
				have[mp] = true
				out = append(out, mp)
			}
		}
	}
	return out
}

// apply makes the metric handles follow the instances that joined a target. It
// does nothing while the set is the same, so a stable target keeps its handles.
// After a fallback it tries the target-only read again when the process set
// changed (retry); that round has already been read with every instance.
func (s *procScope) apply(selected map[string]bool, retry bool) error {
	if retry || s.retryNext {
		s.retryNext = false
		s.rescope()
	}
	if s.src == nil || !s.on || (!s.force && sameSet(s.current, selected)) {
		return nil
	}
	if _, err := s.src.SetMetricInstances(selected); err != nil {
		return err
	}
	s.current = make(map[string]bool, len(selected))
	for k := range selected {
		s.current[k] = true
	}
	s.force = false
	return nil
}

// fallback returns to the all-instance read: the source re-expands and adds every
// metric counter. The error is the refresh's, so a failure is never silent.
func (s *procScope) fallback(refresh func() error) error {
	s.on = false
	s.src.SetScoped(false)
	err := refresh()
	s.retryNext = err != nil
	return err
}

// rescope turns the target-only read on again after a fallback.
func (s *procScope) rescope() {
	if s.src != nil && !s.on {
		s.src.SetScoped(true)
		s.on = true
		s.current = map[string]bool{}
		s.force = true
	}
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}
