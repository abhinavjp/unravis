package audit

import (
	"fmt"
	"reflect"
	"testing"
)

func batchSources(n int) ([]string, []Source) {
	var names []string
	var sources []Source
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("id-%d", i)
		names = append(names, id)
		sources = append(sources, Source{ID: id, Label: fmt.Sprintf("label-%d", i)})
	}
	return names, sources
}

func TestBL1009BatchPlan(t *testing.T) {
	for _, tc := range []struct {
		count int
		sizes []int
	}{{40, []int{8, 8, 8, 8, 8}}, {17, []int{8, 8, 1}}} {
		names, sources := batchSources(tc.count)
		plan, err := PlanBatches(names, sources)
		if err != nil {
			t.Fatal(err)
		}
		var sizes []int
		for _, batch := range plan.Batches {
			sizes = append(sizes, len(batch))
		}
		if !reflect.DeepEqual(sizes, tc.sizes) {
			t.Fatalf("sizes: %v", sizes)
		}
	}
	plan, err := PlanBatches([]string{"id-0", "label-0", "missing"}, []Source{{ID: "id-0", Label: "label-0"}})
	if err != nil || !reflect.DeepEqual(plan.Batches, [][]string{{"id-0"}}) || !reflect.DeepEqual(plan.Issues, []BatchIssue{{Position: 2, Name: "missing", Code: "unknown-name"}}) {
		t.Fatalf("plan: %+v, error: %v", plan, err)
	}
	if _, err := PlanBatches(nil, nil); err == nil || err.Error() != "Give between 1 and 40 sources at a time; split the list." {
		t.Fatalf("empty error: %v", err)
	}
}

func TestBL1009BatchOrder(t *testing.T) {
	names, sources := batchSources(17)
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	plan, err := PlanBatches(names, sources)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, batch := range plan.Batches {
		got = append(got, batch...)
	}
	if !reflect.DeepEqual(got, names) {
		t.Fatalf("order: %v", got)
	}
}

func TestBL1009BatchAmbiguous(t *testing.T) {
	sources := []Source{{ID: "one", Label: "shared"}, {ID: "two", Label: "shared"}, {ID: "shared", Label: "other"}}
	plan, err := PlanBatches([]string{"shared", "one"}, sources[:2])
	if err != nil || !reflect.DeepEqual(plan.Issues, []BatchIssue{{Position: 0, Name: "shared", Code: "ambiguous-name"}}) || !reflect.DeepEqual(plan.Batches, [][]string{{"one"}}) {
		t.Fatalf("plan: %+v, error: %v", plan, err)
	}
	plan, err = PlanBatches([]string{"shared"}, sources)
	if err != nil || !reflect.DeepEqual(plan.Batches, [][]string{{"shared"}}) {
		t.Fatalf("ID precedence: %+v, %v", plan, err)
	}
}

func TestBL1009BatchPlanOver40Refused(t *testing.T) {
	for _, n := range []int{41, 5000} {
		names, sources := batchSources(n)
		plan, err := PlanBatches(names, sources)
		if err == nil || err.Error() != "Give between 1 and 40 sources at a time; split the list." || len(plan.Batches) != 0 || len(plan.Issues) != 0 {
			t.Fatalf("%d: %+v, %v", n, plan, err)
		}
	}
}

func TestBL1009BatchNamesTrimmed(t *testing.T) {
	plan, err := PlanBatches([]string{"  LABEL-0\t", " Id-0 "}, []Source{{ID: "id-0", Label: "label-0"}})
	if err != nil || !reflect.DeepEqual(plan.Batches, [][]string{{"id-0"}}) || len(plan.Issues) != 0 {
		t.Fatalf("plan: %+v, error: %v", plan, err)
	}
}
