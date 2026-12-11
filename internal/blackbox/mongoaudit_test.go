package blackbox

import (
	"path/filepath"
	"testing"
)

type mongoAuditTestEnv struct {
	Env
	events []string
}

func (e *mongoAuditTestEnv) writeAdminEvent(message string) error {
	e.events = append(e.events, message)
	return nil
}

// BL-1040: a busy settings audit uses the service event source once, with only the required fields.
func TestBL1040MongoAuditFallsBackWhenHistoryIsBusy(t *testing.T) {
	r := newSvcRig(t)
	env := &mongoAuditTestEnv{Env: r.env}
	r.m.Env = env
	dir := filepath.Join(r.prog, ConfigChangeDir)
	if err := r.m.prepareChangeDir(dir); err != nil {
		t.Fatal(err)
	}
	release, err := acquireChangeLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if err := r.m.AuditMongoRemoteAcceptance("db.example.test:27019", "custom"); err != nil {
		t.Fatal(err)
	}
	const want = "other-server warning accepted source=mongo host=db.example.test encryption=custom"
	if len(env.events) != 1 || env.events[0] != want {
		t.Fatalf("fallback events: %q", env.events)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil || problem != "" || len(lines) != 0 {
		t.Fatal("the fallback also wrote to the administrator history")
	}
}
