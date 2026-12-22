package mongoversion

import "testing"

func TestFromWireNamesEveryGenerationAndItsDriverPath(t *testing.T) {
	cases := []struct {
		wire     int
		gen      string
		path     string
		readable bool
		warns    bool
	}{
		{5, "3.4", PathMongo34, false, true},
		{6, "3.6", PathNone, false, true},
		{7, "4.0", PathNone, false, true},
		{8, "4.2", PathNone, false, true},
		{9, "4.4", PathModern, true, false},
		{13, "5.0", PathModern, true, false},
		{17, "6.0", PathModern, true, false},
		{21, "7.0", PathModern, true, false},
		{25, "8.0", PathModern, true, false},
		{14, "newer than 5.0", PathModern, true, false},
		{30, "newer than 8.0", PathModern, true, true},
		{4, "3.2", PathNone, false, true},
	}
	for _, c := range cases {
		f := FromWire(c.wire)
		if f.Generation != c.gen || f.DriverPath != c.path || f.Readable != c.readable || (f.Warning != "") != c.warns || f.Note == "" {
			t.Errorf("FromWire(%d) = %+v; want generation %q path %q readable %v warns %v and a note", c.wire, f, c.gen, c.path, c.readable, c.warns)
		}
	}
}

func TestFromWireUnknownIsReadByTheModernDriverWithoutAWarning(t *testing.T) {
	for _, w := range []int{0, -1, 1 << 20} {
		f := FromWire(w)
		if f.Generation != "unknown" || f.DriverPath != PathModern || !f.Readable || f.Warning != "" || f.Note == "" {
			t.Errorf("FromWire(%d) = %+v; want unknown, modern, readable, no warning", w, f)
		}
	}
}

func TestFromVersionUsesBuildInfoAndKeepsTheWireVersion(t *testing.T) {
	cases := []struct {
		version string
		wire    int
		gen     string
		path    string
		outWire int
	}{
		{"3.4.24", 0, "3.4", PathMongo34, 5},
		{"4.2.25", 0, "4.2", PathNone, 8},
		{"7.0.14", 21, "7.0", PathModern, 21},
		{"8.2.1", 0, "8.2", PathModern, 26},
		{"6.0.3-rc1", 0, "6.0", PathModern, 17},
		{"nonsense", 9, "4.4", PathModern, 9},
	}
	for _, c := range cases {
		f := FromVersion(c.version, c.wire)
		if f.Generation != c.gen || f.DriverPath != c.path || f.WireVersion != c.outWire {
			t.Errorf("FromVersion(%q, %d) = %+v; want generation %q path %q wire %d", c.version, c.wire, f, c.gen, c.path, c.outWire)
		}
	}
	if f := FromVersion("7.0.1\x00<script>", 0); f.Version != "7.0.1script" {
		t.Errorf("version text not cleaned: %q", f.Version)
	}
}
