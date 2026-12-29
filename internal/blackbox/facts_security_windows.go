//go:build windows

package blackbox

// readSecurityFacts reads batch E, BL-1674 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readSecurityFacts(f *FactsGroup) {}
