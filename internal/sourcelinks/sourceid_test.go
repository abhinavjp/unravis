package sourcelinks

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// BL-892: the chosen name of a source is saved in its link, so it comes back after a restart.
func TestChosenSourceNamePersistsAcrossReopen(t *testing.T) {
	s, path := newStore(t)
	l := link("saved-1", "norfolk")
	l.SourceID = "norfolk-live"
	if err := s.Add(l); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(link("saved-1", "legacy")); err != nil { // a source that never had a name
		t.Fatal(err)
	}
	reopened, _ := New(path, testProtector{})
	got, err := reopened.List()
	if err != nil || len(got) != 2 {
		t.Fatalf("links = %+v err %v", got, err)
	}
	if got[0].SourceID != "norfolk-live" || got[1].SourceID != "" {
		t.Fatalf("source ids = %q and %q, want norfolk-live and empty", got[0].SourceID, got[1].SourceID)
	}
}

func TestLinksFileWithoutSourceIDStillLoads(t *testing.T) {
	s, path := newStore(t)
	old := `{"version":1,"links":[{"savedConnectionId":"saved-1","database":"orders","collection":"audit","label":"Orders","selectionKey":"k"}]}`
	sealed, _ := testProtector{}.Protect([]byte(old))
	if err := os.MkdirAll(strings.TrimSuffix(path, "sourcelinks.dat"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil || len(got) != 1 || got[0].Database != "orders" || got[0].SourceID != "" {
		t.Fatalf("old file: %+v err %v", got, err)
	}
	// A link without a name does not write the field at all, so the file an older Unravis wrote is byte-for-byte what it reads.
	raw, _ := json.Marshal(got[0])
	if strings.Contains(string(raw), "sourceId") {
		t.Fatalf("empty source id was written: %s", raw)
	}
}

func TestInvalidSourceNameIsNotSaved(t *testing.T) {
	s, _ := newStore(t)
	for _, id := range []string{"X", "Bad Name", "schema", strings.Repeat("a", 49)} {
		l := link("saved-1", "orders")
		l.SourceID = id
		if err := s.Add(l); !errors.Is(err, ErrInvalid) {
			t.Errorf("name %q: err = %v, want ErrInvalid", id, err)
		}
	}
	if got, _ := s.List(); len(got) != 0 {
		t.Fatalf("links = %+v", got)
	}
}
