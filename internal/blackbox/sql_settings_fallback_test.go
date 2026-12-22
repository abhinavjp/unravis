package blackbox

import (
	"testing"
	"time"
)

func TestDoctorSQLReaderShowsSettingsFallback(t *testing.T) {
	now := time.Now()
	run := SQLStatus{Enabled: true, State: "on", LastOK: &now, SettingsFallback: true}
	c := evalSQLReader(nil, false, true, false, "", SvcRunning, nil, SQLStatus{State: "auto-off", SettingsFallback: true}, SQLFacts{}, 0, true, now)
	if c.Reason != DoctorReasonTurnedOff {
		t.Fatalf("a failing reader must keep its own reason, got %+v", c)
	}
	env := &fakeDoctorEnv{}
	c = evalSQLReader(env, false, true, false, "", SvcRunning, nil, run, SQLFacts{}, 0, true, now)
	if c.State != DoctorWarn || c.Reason != DoctorReasonSettingsFallback {
		t.Fatalf("check = %+v, want the settings-fallback warning", c)
	}
}
