//go:build windows

package blackbox

// readChangeFacts reads batch B, BL-1671 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readChangeFacts(f *FactsGroup) {}
