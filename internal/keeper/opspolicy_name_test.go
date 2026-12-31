package keeper

import "testing"

// The object and replacement characters stand in for something that is not there, so a name holding one is refused (BL-1007).
func TestOpsNamesRefuseObjectAndReplacementCharacters(t *testing.T) {
	for _, r := range []rune{0xFFF9, 0xFFFA, 0xFFFB, 0xFFFC, 0xFFFD} {
		name := "pay" + string(r) + "roll"
		if OpsDatabaseNameOK(name) || OpsCollectionNameOK(name) {
			t.Errorf("U+%04X was accepted in a name", r)
		}
	}
	if !OpsDatabaseNameOK("payroll") || !OpsCollectionNameOK("api audit") {
		t.Error("an ordinary name was refused")
	}
}
