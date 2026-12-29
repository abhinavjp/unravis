//go:build windows

package blackbox

// readExpiryFacts reads batch C, BL-1672 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readExpiryFacts(f *FactsGroup) {}
