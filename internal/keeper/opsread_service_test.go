package keeper

import "testing"

func TestSystemCallerCoversTheServiceAccountsBySID(t *testing.T) {
	cases := map[string]struct {
		c    Caller
		want bool
	}{
		"SYSTEM":                       {Caller{SID: "S-1-5-18", Session: 1}, true},
		"session 0":                    {Caller{SID: "S-1-5-21-1-2-3-1001", Session: 0}, true},
		"LocalService in a session":    {Caller{SID: "S-1-5-19", Session: 2}, true},
		"NetworkService in a session":  {Caller{SID: "S-1-5-20", Session: 2}, true},
		"a service account in session": {Caller{SID: "S-1-5-80-1-2-3-4-5", Session: 2}, true},
		"lower-case service SID":       {Caller{SID: "s-1-5-80-1-2", Session: 2}, true},
		"a person":                     {Caller{SID: "S-1-5-21-1-2-3-1001", Session: 2}, false},
		"a person whose RID is 19":     {Caller{SID: "S-1-5-21-1-2-3-19", Session: 2}, false},
		"a SID that only starts alike": {Caller{SID: "S-1-5-800-1", Session: 2}, false},
	}
	for name, c := range cases {
		if got := systemCaller(c.c); got != c.want {
			t.Errorf("%s: systemCaller = %v, want %v", name, got, c.want)
		}
	}
}
