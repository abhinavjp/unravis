package server

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// The What happened answer asks only for the lines its views read, so even a full answer stays far inside the reply limit (BL-1067).
func TestViewLinesKeepsAFullAnswerInsideTheReplyLimit(t *testing.T) {
	point := bbSeriesPoint{1767348000000, 1234567.8901234567, 1234567.8901234567, 1234567.8901234567}
	points := make([]bbSeriesPoint, bbSeriesMaxPoints)
	for i := range points {
		points[i] = point
	}
	ans := bbSeriesAnswer{Start: time.Now(), End: time.Now()}
	for _, k := range []string{"cpu", "memAvail", "diskMs", "diskQueue", "events.level1", "events.level2", "events.level3"} {
		ans.Lines = append(ans.Lines, bbSeriesLine{Key: k, Points: points})
	}
	for i := len(ans.Lines); i < bbSeriesMaxKeys; i++ {
		ans.Lines = append(ans.Lines, bbSeriesLine{Key: fmt.Sprintf("group.instance%d", i), Points: points})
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
