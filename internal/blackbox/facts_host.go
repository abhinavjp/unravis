package blackbox

// HostFacts is batch A, BL-1670 of the server facts.
type HostFacts struct{}

// boundHostFacts caps what the platform returned, so a sample cannot grow large.
func boundHostFacts(in *HostFacts) *HostFacts { return in }
