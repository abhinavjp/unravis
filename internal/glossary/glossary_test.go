package glossary

import "testing"

func TestFind(t *testing.T) {
	all := Find("")
	if len(all) < 40 {
		t.Fatalf("every term expected, got %d", len(all))
	}
	for _, q := range []string{"p95", "P95", "percentile", " Slower-end time (P95) "} {
		if got := Find(q); len(got) != 1 || got[0].ID != "p95" {
			t.Fatalf("%q: want p95 alone, got %+v", q, got)
		}
	}
	if got := Find("slowest requests"); len(got) < 2 {
		t.Fatalf("a word search gives every match, got %d", len(got))
	}
	if got := Find("zzzz-not-a-word"); got == nil || len(got) != 0 {
		t.Fatalf("no match is an empty list, got %#v", got)
	}
}
