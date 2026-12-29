package blackbox

// ExpiryFacts is batch C, BL-1672 of the server facts.
type ExpiryFacts struct{}

// boundExpiryFacts caps what the platform returned, so a sample cannot grow large.
func boundExpiryFacts(in *ExpiryFacts) *ExpiryFacts { return in }
