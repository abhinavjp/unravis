package sourcelinks

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// winok: t.TempDir and filepath only, no sleeps.
//
// R6 raised MaxLinks from 32 to 64. A full file with every text field at its limit must still fit the file limit and read back.
func TestFullFileOfLargeLinksStaysInsideTheFileLimit(t *testing.T) {
	s, path := newStore(t)
	long := func(c string) string { return strings.Repeat(c, maxName-4) }
	for i := 0; i < MaxLinks; i++ {
		n := strconv.Itoa(1000 + i)
		err := s.Add(Link{
			SavedConnectionID: long("i") + n,
			Database:          long("d") + n,
			Collection:        long("c") + n,
			Label:             long("l") + n,
			ConnectionLabel:   long("k") + n,
			SelectionKey:      long("s") + n,
			SourceID:          "src-" + n,
		})
		if err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxFileSize {
		t.Fatalf("sealed file size=%v err=%v, want at most %d", info, err, maxFileSize)
	}
	got, err := s.List()
	if err != nil || len(got) != MaxLinks {
		t.Fatalf("%d links, err %v", len(got), err)
	}
}
