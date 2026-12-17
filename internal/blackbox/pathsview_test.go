package blackbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuildPathsViewNamesFixedPathsAndNeverRepeatsAnAddedOne(t *testing.T) {
	if v, at := BuildPathsView([]Sample{{}}); v != nil || at != nil {
		t.Fatalf("no paths reading gave %v %v", v, at)
	}
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	views, at := BuildPathsView([]Sample{
		{T: t0, Paths: &PathsGroup{Paths: []PathFact{{Path: `D:\OLD`, Exists: true}}}}, // winok: a recorded string the view never opens
		{T: t0.Add(time.Hour), Paths: &PathsGroup{Paths: []PathFact{
			{Path: FixedPaths()[0], Exists: true, Dir: true, ModT: t0.Unix()},
			{Path: `D:\PLANTED-CLIENT\app.log`, Err: "Access is denied for PLANTED-USER."}, // winok: a recorded string the view never opens
			{Path: `D:\PLANTED-CLIENT\link`, Err: "link"},                                  // winok: a recorded string the view never opens
		}}},
		{T: t0.Add(2 * time.Hour)},
	})
	if at == nil || !at.Equal(t0.Add(time.Hour)) || len(views) != 3 {
		t.Fatalf("at %v views %+v", at, views)
	}
	if views[0].Name != FixedPaths()[0] || !views[0].Folder || views[0].ModTime == nil {
		t.Errorf("fixed path: %+v", views[0])
	}
	if views[1].Name != "added path 1" || views[1].Problem != "unreadable" || views[2].Name != "added path 2" || views[2].Problem != "link" {
		t.Errorf("added paths: %+v", views[1:])
	}
	raw, _ := json.Marshal(views)
	if strings.Contains(string(raw), "PLANTED") {
		t.Errorf("host text kept: %s", raw)
	}
}
