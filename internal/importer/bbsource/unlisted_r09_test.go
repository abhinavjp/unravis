package bbsource

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer"
)

// R-09: a 129 from a storage driver the recorder does not list arrives as the fixed unlisted code. It is imported as a
// plain event with the code's meaning, no provider attribute (no name was kept), and its own gap, not the
// "older recording" gap.
func TestR09_UnlistedProviderImportsWithMeaningAndItsOwnGap(t *testing.T) {
	m := `"events":{"events":[{"channel":1,"provider":` + itoa(int64(blackbox.EventProviderUnlisted)) + `,"eventId":129,"level":3,"count":3,"t":"2001-09-09T01:47:10Z"}]}`
	evs, rep, err := parse(t, groupSample(1, "2001-09-09T01:47:15Z", m), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w := ofKind(evs, KindWinEvent)
	if len(w) != 1 || w[0].Attrs["provider"] != "" || !strings.Contains(w[0].Attrs["meaning"], "storage driver") {
		t.Fatalf("win events %+v", w)
	}
	if contains(rep.KnownGaps, GapNoProvider) || !contains(rep.KnownGaps, GapUnnamedSource) {
		t.Fatalf("gaps %v", rep.KnownGaps)
	}
}
