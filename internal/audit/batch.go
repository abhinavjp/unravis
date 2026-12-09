package audit

import (
	"errors"
	"strings"
)

// BatchIssue identifies an input that could not be resolved. Position is zero-based.
type BatchIssue struct {
	Position int    `json:"position"`
	Name     string `json:"name"`
	Code     string `json:"code"`
}

// BatchPlan contains ordered source ID batches and unresolved inputs.
type BatchPlan struct {
	Batches [][]string   `json:"batches"`
	Issues  []BatchIssue `json:"issues"`
}

// PlanBatches resolves IDs first, then unambiguous labels, without making queries.
func PlanBatches(names []string, sources []Source) (BatchPlan, error) {
	if len(names) == 0 || len(names) > 40 {
		return BatchPlan{}, errors.New("Give between 1 and 40 sources at a time; split the list.") //nolint:staticcheck // ST1005: this sentence is shown to a person as written
	}
	var plan BatchPlan
	seen := make(map[string]bool)
	for pos, raw := range names {
		name := strings.TrimSpace(raw)
		var matches []string
		for _, source := range sources {
			if strings.EqualFold(name, source.ID) {
				matches = append(matches, source.ID)
			}
		}
		if len(matches) == 0 {
			for _, source := range sources {
				if strings.EqualFold(name, source.Label) {
					matches = append(matches, source.ID)
				}
			}
		}
		if len(matches) != 1 {
			code := "unknown-name"
			if len(matches) > 1 {
				code = "ambiguous-name"
			}
			plan.Issues = append(plan.Issues, BatchIssue{Position: pos, Name: name, Code: code})
			continue
		}
		id := matches[0]
		if seen[id] {
			continue
		}
		seen[id] = true
		if len(plan.Batches) == 0 || len(plan.Batches[len(plan.Batches)-1]) == MaxSources {
			plan.Batches = append(plan.Batches, []string{})
		}
		i := len(plan.Batches) - 1
		plan.Batches[i] = append(plan.Batches[i], id)
	}
	return plan, nil
}
