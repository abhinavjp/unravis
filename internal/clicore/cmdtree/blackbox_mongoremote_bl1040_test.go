package cmdtree

import (
	"strings"
	"testing"
)

// BL-1040: `unravis blackbox status` says which other Mongo server this PC reads, with the same words as the app, and -o json carries the
// same object as the AI tool. A local Mongo has neither the line nor the field.

func TestBL1040BlackboxStatusShowsOtherMongoServer(t *testing.T) {
	d := newBBDash()
	d.mongoRemote = map[string]any{"address": "db.example.test:27017", "tlsMode": "system", "acceptedAt": "2026-12-10T09:00:00Z"}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status")
	if r.code != 0 || !strings.HasPrefix(r.out, "This PC reads db.example.test:27017 over the network (encryption: system). Accepted on 2026-12-10.\n") {
		t.Fatalf("%+v", r)
	}
	got := data(t, o.run("blackbox", "status", "-o", "json"))
	m, _ := got["mongoAcceptedRemote"].(map[string]any)
	if m["address"] != "db.example.test:27017" || m["tlsMode"] != "system" || m["acceptedAt"] != "2026-12-10T09:00:00Z" {
		t.Fatalf("json = %v", got["mongoAcceptedRemote"])
	}
}

func TestBL1040BlackboxStatusLocalMongoHasNoLine(t *testing.T) {
	o := newBBOwner(t, newBBDash())
	for _, args := range [][]string{{"blackbox", "status"}, {"blackbox", "status", "-o", "json"}} {
		if r := o.run(args...); strings.Contains(r.out, "over the network") || strings.Contains(r.out, "mongoAcceptedRemote") {
			t.Fatalf("%v: %s", args, r.out)
		}
	}
}
