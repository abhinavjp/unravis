package matrix

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// BL-1382: every unfinished Blackbox item has a line in docs/blackbox/COMPLETION-PLAN.md (owner, next action, dependency,
// recovery), so none of it lives only in a chat.
func TestBL1382CompletionPlanCoversEveryUnfinishedItem(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	read := func(p string) []byte {
		b, err := os.ReadFile(filepath.Join(root, p)) //nolint:gosec // G304: fixed repository paths
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var covers []string
	for _, line := range strings.Split(string(read("docs/blackbox/COMPLETION-PLAN.md")), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) != 8 || strings.TrimSpace(cells[1]) == "Work" || strings.HasPrefix(cells[1], "---") {
			continue
		}
		for i := 1; i <= 6; i++ {
			if strings.TrimSpace(cells[i]) == "" {
				t.Errorf("empty cell in %q", line)
			}
		}
		for _, c := range strings.Split(cells[2], ",") {
			covers = append(covers, strings.TrimSpace(c))
		}
	}
	covered := func(id string) bool {
		for _, c := range covers {
			if c == id || (strings.HasSuffix(c, "*") && strings.HasPrefix(id, strings.TrimSuffix(c, "*"))) {
				return true
			}
		}
		return false
	}
	var live struct {
		Verified, Blocked []struct{ ID string }
	}
	if err := json.Unmarshal(read("docs/blackbox/live-verified.json"), &live); err != nil {
		t.Fatal(err)
	}
	proven := map[string]bool{}
	for _, v := range live.Verified {
		proven[v.ID] = true
	}
	var m struct {
		Rows []struct {
			ID          string
			Implemented bool
		}
	}
	if err := json.Unmarshal(read("docs/blackbox/collection-matrix.json"), &m); err != nil {
		t.Fatal(err)
	}
	for _, r := range m.Rows {
		if r.Implemented && !proven[r.ID] && !covered(r.ID) {
			t.Errorf("%s is not proven on a real recording and has no line in the completion plan", r.ID)
		}
	}
	for _, p := range plannedCollections {
		if id := "planned:" + strconv.Itoa(p.Row); !covered(id) {
			t.Errorf("%s (%s) has no line in the completion plan", id, p.Title)
		}
	}
	var exp struct {
		Classes []struct {
			Stages map[string]struct{ State, Backlog string }
		}
	}
	if err := json.Unmarshal(read("docs/blackbox/collection-expectations.json"), &exp); err != nil {
		t.Fatal(err)
	}
	for _, c := range exp.Classes {
		for stage, s := range c.Stages {
			if s.State == "gap" && !covered(s.Backlog) {
				t.Errorf("stage %s gap (%s) has no line in the completion plan", stage, s.Backlog)
			}
		}
	}
}
