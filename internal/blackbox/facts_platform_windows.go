//go:build windows

package blackbox

// readPlatformFacts reads batch D, BL-1673 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readPlatformFacts(f *FactsGroup) {}
