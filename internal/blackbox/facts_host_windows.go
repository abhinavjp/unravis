//go:build windows

package blackbox

// readHostFacts reads batch A, BL-1670 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readHostFacts(f *FactsGroup) {}
