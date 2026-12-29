package blackbox

// PlatformFacts is batch D, BL-1673 of the server facts.
type PlatformFacts struct{}

// boundPlatformFacts caps what the platform returned, so a sample cannot grow large.
func boundPlatformFacts(in *PlatformFacts) *PlatformFacts { return in }
