package history

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// winok: t.TempDir and filepath only, no sleeps.
//
// R6: the cap went from 20 to 40 saved connections. The sealed file is still limited to 1 MiB, so a full list of generously sized
// records (long label, long address, a PEM-sized CA certificate, a password) has to fit and read back.
func TestFullListOfLargeRecordsStaysInsideTheFileLimit(t *testing.T) {
	service, path := testService(t)
	v := vault{Version: 1}
	for i := 0; i < MaxRecords; i++ {
		v.Records = append(v.Records, storedRecord{
			Recent: Recent{
				ID:             fmt.Sprintf("%032d", i),
				Label:          strings.Repeat("l", maxLabelLength),
				URI:            "mongodb://db" + strconv.Itoa(i) + ".example/?appName=" + strings.Repeat("a", 1800),
				Username:       strings.Repeat("u", 200),
				AuthSource:     "admin",
				TLSMode:        "custom",
				CACertificate:  strings.Repeat("c", 8192),
				Collection:     strings.Repeat("k", 200),
				HasCredentials: true,
			},
			Password: strings.Repeat("p", 200),
		})
	}
	if err := service.writeLocked(v); err != nil {
		t.Fatalf("a full list of large records could not be written: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxFileSize {
		t.Fatalf("sealed file size=%v err=%v, want at most %d", info, err, maxFileSize)
	}
	items, err := service.List()
	if err != nil || len(items) != MaxRecords {
		t.Fatalf("records=%d err=%v", len(items), err)
	}
}
