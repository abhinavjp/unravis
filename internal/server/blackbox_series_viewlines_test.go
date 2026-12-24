package server

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// The What happened answer asks only for the lines its views read, so even a full answer stays far inside the reply limit (BL-1067).
func TestViewLinesKeepsAFullAnswerInsideTheReplyLimit(t *testing.T) {
	point := bbSeriesPointM4{1767348000000, 12345678901.234568, 12345678901.234568, 12345678901.234568, 12345678901.234568, 12345678901.234568}
	points := make([]bbSeriesPointM4, bbSeriesMaxPoints)
	for i := range points {
		points[i] = point
	}
	ans := bbSeriesAnswer{Start: time.Now(), End: time.Now()}
	for _, k := range []string{"cpu", "memAvail", "diskMs", "diskQueue", "events.level1", "events.level2", "events.level3"} {
		ans.Lines = append(ans.Lines, bbSeriesLine{Key: k, M4: points})
	}
	for i := len(ans.Lines); i < bbSeriesMaxKeys; i++ {
		ans.Lines = append(ans.Lines, bbSeriesLine{Key: fmt.Sprintf("group.instance%d", i), M4: points})
	}
	full, err := json.Marshal(ans)
	if err != nil {
		t.Fatal(err)
	}
	if len(full) <= maxResponseBytes {
		t.Fatalf("the unbounded worst case is %d bytes: the bound is no longer needed", len(full))
	}
	bbKeepViewLines(&ans)
	cut, err := json.Marshal(ans)
	if err != nil {
		t.Fatal(err)
	}
	if len(ans.Lines) != 7 || len(cut) > maxResponseBytes/4 {
		t.Fatalf("kept %d lines, %d bytes", len(ans.Lines), len(cut))
	}
}
