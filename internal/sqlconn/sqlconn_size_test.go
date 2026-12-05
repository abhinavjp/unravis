package sqlconn

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// winok: t.TempDir and filepath only, no sleeps.
//
// R6: the cap went from 20 to 40 saved connections. A full list of records with every text field at its limit must still fit in the
// 1 MiB sealed file and read back.
func TestFullListOfLargeRecordsStaysInsideTheFileLimit(t *testing.T) {
	s, path := service(t)
	v := vault{Version: 1}
	for i := 0; i < MaxRecords; i++ {
		v.Records = append(v.Records, stored{
			Recent: Recent{
				ID:       strings.Repeat("i", 32),
				Label:    strings.Repeat("l", maxText),
				Server:   strings.Repeat("s", maxText),
				Host:     strings.Repeat("h", maxText),
				Port:     1433,
				Auth:     AuthSQL,
				Username: strings.Repeat("u", maxText),
				Database: strings.Repeat("d", maxText),
				Encrypt:  EncryptStrict,

				HasPassword: true,
			},
			Password: strings.Repeat("p", maxText),
		})
		v.Records[i].ID = strings.Repeat("i", 30) + strconv.Itoa(10+i)
	}
	if err := s.write(v); err != nil {
		t.Fatalf("a full list of large records could not be written: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxFileSize {
		t.Fatalf("sealed file size=%v err=%v, want at most %d", info, err, maxFileSize)
	}
	items, err := s.List()
	if err != nil || len(items) != MaxRecords {
		t.Fatalf("records=%d err=%v", len(items), err)
	}
}
