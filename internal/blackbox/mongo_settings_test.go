package blackbox

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMongoSettingsValidation(t *testing.T) {
	cases := []struct {
		name string
		set  *MongoSettings
		want string // "" = valid
	}{
		{"absent", nil, ""},
		{"empty", &MongoSettings{}, ""},
		{"port low edge", &MongoSettings{Port: 1}, ""},
		{"port high edge", &MongoSettings{Port: 65535}, ""},
		{"port negative", &MongoSettings{Port: -1}, `"mongo.port"`},
		{"port too high", &MongoSettings{Port: 65536}, `"mongo.port"`},
		{"profile everything", &MongoSettings{Profile: MongoProfileEverything}, ""},
		{"profile unknown", &MongoSettings{Profile: "all"}, `"mongo.profile"`},
	}
	for _, tc := range cases {
		c := testConfig(t)
		c.Mongo = tc.set
		err := c.Validate()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: want error containing %q, got %v", tc.name, tc.want, err)
		}
	}
}

func TestMongoSettingsUnknownFieldRefusedAndRoundTrip(t *testing.T) {
	c := testConfig(t)
	for _, field := range []string{"password", "user", "uri"} {
		raw := `{"name":"bb","folder":` + jsonString(c.Folder) + `,"mongo":{"` + field + `":"x"}}`
		if _, err := ParseConfig([]byte(raw)); err == nil {
			t.Errorf("a %q field in the mongo block was accepted", field)
		}
	}
	c.Mongo = &MongoSettings{Port: 27018, Ops: boolp(true), Profile: MongoProfileStandard}
	data, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.MongoPort() != 27018 || !back.MongoOps() || back.MongoSlow() {
		t.Errorf("round trip lost the settings: %+v", back.Mongo)
	}
	d := testConfig(t)
	out, _ := d.Marshal()
	if strings.Contains(string(out), "mongo") {
		t.Error("a default config writes a mongo key")
	}
}

func TestMongoRowDefaultsAndProfile(t *testing.T) {
	var c Config
	if c.MongoPort() != 27017 || c.MongoOps() || c.MongoSlow() {
		t.Error("defaults must be port 27017 with both optional rows off")
	}
	c.Mongo = &MongoSettings{Profile: MongoProfileEverything, Slow: boolp(false)}
	if !c.MongoOps() || c.MongoSlow() {
		t.Error("everything turns ops on, an explicit off wins for slow")
	}
	c.Mongo = &MongoSettings{Ops: boolp(true)}
	if !c.MongoOps() || c.MongoSlow() {
		t.Error("an explicit on works under the standard profile")
	}
}

func TestMongoDataDir(t *testing.T) {
	if got := MongoDataDir("x"); got != filepath.Join("x", "mongo") {
		t.Errorf("MongoDataDir = %q", got)
	}
}

func TestMongoCatalogueRowsAndOffSwitch(t *testing.T) {
	byID := map[string]CollectorInfo{}
	for _, c := range Catalogue() {
		byID[c.ID] = c
	}
	for _, id := range []string{"mongo.status", "mongo.ops", "mongo.slow"} {
		if byID[id].Kind != KindCommand {
			t.Errorf("%s missing or not a command row", id)
		}
	}
	c := testConfig(t)
	c.Collectors = map[string]CollectorSetting{"mongo.ops": {On: boolp(false)}}
	if err := c.Validate(); err != nil {
		t.Errorf("switching mongo.ops off: %v", err)
	}
}

func TestMongoSampleJSONRoundTrip(t *testing.T) {
	s := Sample{
		Mongo:    &MongoGroup{State: MongoOK, Numbers: map[string]float64{"connections_current": 12}, Words: map[string]string{"version": "7.0.5"}},
		MongoOps: &MongoOpsGroup{State: MongoOK, Ops: 3, LongestMs: 40, ProfileLevel: 1, SlowCount: 2, SlowMaxMs: 900},
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var back Sample
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Mongo == nil || back.Mongo.Numbers["connections_current"] != 12 || back.Mongo.Words["version"] != "7.0.5" {
		t.Errorf("mongo block lost: %+v", back.Mongo)
	}
	if back.MongoOps == nil || !reflect.DeepEqual(back.MongoOps, s.MongoOps) {
		t.Errorf("mongoOps block lost: %+v", back.MongoOps)
	}
	if out, _ := json.Marshal(Sample{}); strings.Contains(string(out), "mongo") {
		t.Error("an empty sample writes a mongo key")
	}
}

func TestApplyGroupAssignsMongoBlocks(t *testing.T) {
	var s Sample
	applyGroup(&s, "mongo", &MongoGroup{State: MongoOK})
	applyGroup(&s, "mongoOps", &MongoOpsGroup{State: MongoDown})
	applyGroup(&s, "mongo", &VMGroup{}) // wrong type is ignored
	if s.Mongo == nil || s.Mongo.State != MongoOK || s.MongoOps == nil || s.MongoOps.State != MongoDown {
		t.Errorf("applyGroup lost a mongo block: %+v %+v", s.Mongo, s.MongoOps)
	}
}
