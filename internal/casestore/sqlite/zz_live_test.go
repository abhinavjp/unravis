package sqlite

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
)

func TestZZLive(t *testing.T) {
	root := os.Getenv("UNRAVIS_LIVE_CASES")
	if root == "" {
		t.Skip("no live folder")
	}
	ctx := context.Background()
	r, err := NewReadOnly(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	before := roSnapshot(t, root)
	infos, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Now().Add(24*time.Hour)
	for _, info := range infos {
		id := info.ID
		k, _ := r.Kinds(id)
		start := time.Now()
		ser, serr := r.ReadEvents(ctx, id, EventsRead{From: from, To: to, BucketMs: 1 << 40})
		var total, errs int64
		for _, c := range ser.Series {
			total, errs = total+c.Count, errs+c.Errors
		}
		rows, rerr := r.ReadEvents(ctx, id, EventsRead{From: from, To: to, Limit: 5000})
		fmt.Printf("case %s kind=%s series: total=%d errors=%d cells=%d err=%v | rows: n=%d more=%v err=%v | fileBytes=%d | %v\n",
			string(id)[:6], k, total, errs, len(ser.Series), serr, len(rows.Rows), rows.More, rerr, ser.FileBytes, time.Since(start).Round(time.Millisecond))
		if serr == nil && rerr == nil && !rows.More && int64(len(rows.Rows)) != total {
			t.Errorf("case %s: rows %d != series total %d", id, len(rows.Rows), total)
		}
		_ = casestore.ErrCaseLocked
	}
	after := roSnapshot(t, root)
	if d := roDiff(before, after); len(d) > 0 {
		t.Fatalf("the live tree changed: %s", strings.Join(d, "; "))
	}
	fmt.Println("tree unchanged:", len(before), "entries")
}
