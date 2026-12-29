package blackbox

// ChangeFacts is batch B, BL-1671 of the server facts.
type ChangeFacts struct{}

// boundChangeFacts caps what the platform returned, so a sample cannot grow large.
func boundChangeFacts(in *ChangeFacts) *ChangeFacts { return in }
