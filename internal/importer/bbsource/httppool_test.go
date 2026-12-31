package bbsource

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/importer"
)

// BL-AUD-077: queue figures name their app pool by the case's label only, the same label the watched programs have.
func TestHTTPQueuePoolIsLabelledNeverNamed(t *testing.T) {
	var l line
	l.HTTP = []byte(`{"queues":[{"pool":"AcmeShopPool","currentQueueSize":7,"rejectedRequests":1},{"pool":"","currentQueueSize":2}]}`)
	opts := importer.Options{Pseudonymize: func(kind, value string) string {
		if value == "pool:AcmeShopPool" {
			return kind + "-1a2b3c4d"
		}
		return kind + "-ffffffff"
	}}
	var nt notes
	evs, reason := buildEvents(&l, time.Unix(0, 0).UTC(), 1, opts, "h", &nt)
	if reason != "" {
		t.Fatal(reason)
	}
	marks, labelled, unlabelled := 0, 0, 0
	for _, e := range evs {
		for _, v := range e.Attrs {
			if strings.Contains(v, "Acme") {
				t.Fatalf("pool name in %v", e.Attrs)
			}
		}
		switch {
		case e.Kind == KindHTTPPool:
			marks++
			if e.Attrs["instance"] != "pool-1a2b3c4d" {
				t.Fatalf("mark %v", e.Attrs)
			}
		case e.Attrs["instance"] == "queue-2": // "AcmeShopPool" sorts after the unnamed queue
			if e.Attrs["pool"] != "pool-1a2b3c4d" {
				t.Fatalf("queue %v", e.Attrs)
			}
			labelled++
		case e.Attrs["instance"] == "queue-1":
			if e.Attrs["pool"] != "" {
				t.Fatalf("a queue with no pool name got a label: %v", e.Attrs)
			}
			unlabelled++
		}
	}
	if marks != 1 || labelled != 2 || unlabelled != 1 {
		t.Fatalf("marks %d labelled %d unlabelled %d", marks, labelled, unlabelled)
	}
	// The next sample of the same file marks nothing again, and a case with no key labels nothing.
	again, _ := buildEvents(&l, time.Unix(15, 0).UTC(), 2, opts, "h", &nt)
	none, _ := buildEvents(&l, time.Unix(0, 0).UTC(), 1, importer.Options{}, "h", &notes{})
	for _, e := range append(again, none...) {
		if e.Kind == KindHTTPPool {
			t.Fatalf("unexpected mark %v", e.Attrs)
		}
	}
}
