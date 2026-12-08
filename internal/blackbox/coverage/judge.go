package coverage

import "time"

type Input struct {
	Type                        string
	Class                       Class
	Last, Heartbeat, LastSample *time.Time
	Now                         time.Time
	Truncated                   bool
	StaleAfter                  time.Duration
	PulledThrough               *time.Time
	SQLVerdict                  string
}
type Verdict struct {
	Status            Status
	Stale             bool
	BehindHostSeconds *int
	Say               string
}

func SQLStatus(v string) Status {
	switch v {
	case "too-many-rights", "needs-grant", "denied":
		return NotAllowed
	case "not-installed", "not-recording":
		return NotRecorded
	case "not-reported":
		return CannotTell
	}
	return ""
}
func ClockAhead(heartbeat, now time.Time) bool { return heartbeat.Sub(now) > 5*time.Minute }
func Judge(in Input) Verdict {
	threshold := in.StaleAfter
	if threshold <= 0 {
		threshold = 5 * time.Minute
	}
	now := in.Now
	if in.PulledThrough != nil {
		now = *in.PulledThrough
	}
	hb := in.Heartbeat
	if hb == nil {
		hb = in.LastSample
	}
	class := in.Class
	if class == "" {
		class = ClassOf(in.Type)
	}
	var lag *int
	if in.Type != TypeHost && in.Last != nil && hb != nil {
		n := int(hb.Sub(*in.Last) / time.Second)
		if n < 0 {
			n = 0
		}
		lag = &n
	}
	status := Recording
	switch {
	case hb == nil:
		if in.Truncated {
			status = CannotTell
		} else {
			status = NotRecorded
		}
	case now.Sub(*hb) > threshold:
		status = Stopped
	case in.Truncated && in.Last == nil:
		status = CannotTell
	case in.Type == TypeSQL && SQLStatus(in.SQLVerdict) == NotAllowed:
		status = NotAllowed
	case in.Type == TypeSQL && in.Last == nil && SQLStatus(in.SQLVerdict) != "":
		status = SQLStatus(in.SQLVerdict)
	case in.Last == nil:
		if class == Sparse {
			status = Quiet
		} else {
			status = NotRecorded
		}
	case class == Steady && hb.Sub(*in.Last) > threshold:
		status = Behind
	case class == Sparse && now.Sub(*in.Last) > threshold:
		status = Quiet
	}
	return Verdict{status, status != Recording && status != Quiet, lag, Say(status, in.Type)}
}
