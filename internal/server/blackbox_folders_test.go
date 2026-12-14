package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeRec(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanBlackboxFoldersRanksNewestAndRecommends(t *testing.T) {
	root := t.TempDir()
	writeRec(t, filepath.Join(root, "OldBlackbox"), "bb-20250101-10.ndjson")
	writeRec(t, filepath.Join(root, "NewBlackbox"), "bb-20250301-09.ndjson")
	writeRec(t, filepath.Join(root, "NewBlackbox"), "bb-20250301-11.ndjson")
	writeRec(t, filepath.Join(root, "Unravis", "recordings"), "bb-20240101-00.ndjson") // one level down
	writeRec(t, filepath.Join(root, "Other"), "bb-20260101-00.ndjson")                 // name does not match: not searched
	writeRec(t, filepath.Join(root, "EmptyBlackbox"), "notes.txt")                     // no recordings: not offered

	got, complete := scanBlackboxFolders(context.Background(), []string{root}, "")
	if !complete || len(got) != 3 {
		t.Fatalf("complete=%v folders=%v", complete, got)
	}
	if filepath.Base(got[0].Path) != "NewBlackbox" || !got[0].Recommended || got[0].Recordings != 2 {
		t.Fatalf("first = %+v", got[0])
	}
	if want := time.Date(2025, 3, 1, 11, 0, 0, 0, time.UTC); got[0].Newest == nil || !got[0].Newest.Equal(want) {
		t.Fatalf("newest = %v", got[0].Newest)
	}
	if got[1].Recommended || got[2].Recommended {
		t.Fatalf("only one is recommended: %+v", got)
	}
}

func TestScanBlackboxFoldersServiceFolderLeadsAndCancelStops(t *testing.T) {
	root := t.TempDir()
	svc := filepath.Join(t.TempDir(), "svc")
	writeRec(t, svc, "bb-20240101-00.ndjson")
	writeRec(t, filepath.Join(root, "NewBlackbox"), "bb-20250301-09.ndjson")
	got, _ := scanBlackboxFolders(context.Background(), []string{root}, svc)
	if len(got) != 2 || !got[0].FromService || !got[0].Recommended {
		t.Fatalf("service folder should lead: %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, complete := scanBlackboxFolders(ctx, []string{root}, "")
	if complete || len(got) != 0 {
		t.Fatalf("cancelled scan: complete=%v %v", complete, got)
	}
}

// The service's folder is offered first even when twelve other folders hold newer recordings (WO18-F02): it was cut off with the
// rest before it was moved to the front.
func TestScanBlackboxFoldersKeepsAnOlderServiceFolderWhenTheListIsFull(t *testing.T) {
	root := t.TempDir()
	svc := filepath.Join(t.TempDir(), "svc")
	writeRec(t, svc, "bb-20240101-00.ndjson")
	for i := 0; i < bbFoldersMax+2; i++ {
		writeRec(t, filepath.Join(root, fmt.Sprintf("Blackbox%02d", i)), fmt.Sprintf("bb-202503%02d-09.ndjson", i+1))
	}
	got, complete := scanBlackboxFolders(context.Background(), []string{root}, svc)
	if !complete || len(got) != bbFoldersMax {
		t.Fatalf("complete=%v, %d folders", complete, len(got))
	}
	if !got[0].FromService || !got[0].Recommended {
		t.Fatalf("the service folder was not offered first: %+v", got[0])
	}
	// The others keep newest-first order.
	for i := 2; i < len(got); i++ {
		if got[i].Newest.After(*got[i-1].Newest) {
			t.Fatalf("folders %d and %d are out of order", i-1, i)
		}
	}
}
