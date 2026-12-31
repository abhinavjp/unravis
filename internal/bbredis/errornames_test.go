package bbredis

import (
	"testing"

	"api-audit-explorer/internal/blackbox/figures"
)

// TestBL1381EveryErrorKindHasAPlainName: a kind added to errorKinds needs its words.
func TestBL1381EveryErrorKindHasAPlainName(t *testing.T) {
	kinds := []string{"other"}
	for k := range errorKinds {
		kinds = append(kinds, k)
	}
	for _, k := range kinds {
		key := "redis.numbers.errors_" + k
		label, ok := figures.FieldLabel(key)
		if !ok || label == "" || figures.Short(key, false) != label {
			t.Errorf("%s: label %q, ok %v, short %q", key, label, ok, figures.Short(key, false))
		}
	}
	if _, ok := figures.FieldLabel("redis.numbers.errors_PLANTED"); ok {
		t.Error("an unknown kind must have no label")
	}
}
