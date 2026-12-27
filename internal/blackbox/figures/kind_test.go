package figures

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/bbredis"
)

// TestBL1012RedisKinds: every Redis figure is said to be a level or not. A new field of bbredis.InfoNumbers fails here until it is.
func TestBL1012RedisKinds(t *testing.T) {
	for _, f := range bbredis.InfoNumbers {
		if _, said := kinds["redis."+f]; !said {
			t.Errorf("%s: say in kinds whether it is a level (Gauge), a Total or a Setting", f)
		}
	}
}

// TestBL1012TotalsByLabel: a label that calls a figure a total since something started, and the kind, say the same.
func TestBL1012TotalsByLabel(t *testing.T) {
	n := 0
	for group, g := range FieldLabels {
		for field, l := range g.Fields {
			total := strings.HasPrefix(l[1], "total since")
			if total {
				n++
			}
			if got := KindOf(group + ".some name." + field); total != (got == Total) {
				t.Errorf("%s.%s: kind %d, label %q", group, field, got, l[1])
			}
		}
	}
	if n < 5 {
		t.Errorf("only %d labels say total since", n)
	}
}

func TestBL1012KindOf(t *testing.T) {
	for key, want := range map[string]Kind{
		"cpu": Gauge, "diskQueue": Gauge, "redis.numbers.used_memory": Gauge, "redis.clients.blocked": Gauge, "http.Pool.rejectedRequests": Gauge,
		"redis.numbers.total_net_input_bytes": Total, "redis.numbers.rdb_last_save_age_sec": Total, "redis.GET.calls": Total,
		"http.My.Pool.poolRecycles": Total, "netCore.App.requestsFailedTotal": Total, "aspnet.applicationRestarts": Total,
		"mongo.repl.electionCount": Total, "mongo.status.asserts": Total, "services.W3SVC.restarts": Total,
		"services.W3SVC.exitCode": Setting, "http.Pool.poolState": Setting, "mongo.repl.db1:27017.state": Setting, "facts.dotNetRelease": Setting,
		"tcp.dynamicPorts.v4.rangePorts": Setting,
		"iisLog.W3SVC1.skipped":          Reading, "iisLog.W3SVC1.behindBytes": Reading, "iisLog.omitted": Reading, "sqlLog.lost": Reading,
		"sqlLog.unreadable": Reading, "procsMore": Reading, "mongo.serverStatusMs": Reading, "events.lost": Reading,
		"iisLog.W3SVC1.requests":                 Gauge,
		"sqlHost.MSSQLSERVER.pageLifeExpectancy": FallsOnly, "sqlHost.MSSQLSERVER.batchRequestsPerSec": Gauge,
		// An app pool that is called like a field is still its own count.
		"httpErr.pools.restarts": Gauge, "httpErr.pools.App.state": Gauge,
	} {
		if got := KindOf(key); got != want {
			t.Errorf("KindOf(%q) = %d, want %d", key, got, want)
		}
	}
}
