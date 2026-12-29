package blackbox

// SecurityFacts is batch E, BL-1674 of the server facts.
type SecurityFacts struct{}

// boundSecurityFacts caps what the platform returned, so a sample cannot grow large.
func boundSecurityFacts(in *SecurityFacts) *SecurityFacts { return in }
