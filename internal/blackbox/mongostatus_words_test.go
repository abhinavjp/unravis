package blackbox

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

var mongoWordsNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func TestMongoWordsTable(t *testing.T) {
	cases := []struct {
		state  string
		cred   bool
		want   string
		script bool
	}{
		{MongoOK, true, MongoOK, false},
		{MongoOK, false, MongoWordNoCredentialNeeded, false},
		{MongoCredentialNeeded, false, MongoCredentialNeeded, true},
		{MongoAuthRefused, true, MongoAuthRefused, true},
		{MongoDown, true, MongoDown, false},
		{MongoNotTrusted, true, MongoNotTrusted, false},
		{MongoWide, true, MongoWide, true},
		{MongoDenied, true, MongoDenied, true},
		{MongoWordNotInstalled, false, MongoWordNotInstalled, false},
		{MongoWordUnknown, false, MongoWordUnknown, false},
		{"something-new", true, MongoWordUnknown, false},
		{"", false, MongoWordUnknown, false},
	}
	for _, c := range cases {
		w := DescribeMongo(MongoStatus{State: c.state, HasCredential: c.cred, VersionMajor: 7}, mongoWordsNow)
		if w.State != c.want || w.ShowScript != c.script || strings.TrimSpace(w.Say) == "" || w.Version != 7 {
			t.Errorf("%q cred=%v: %+v", c.state, c.cred, w)
		}
	}
	if w := DescribeMongo(MongoStatus{State: MongoOK, Wide: true, ReplicaSet: true, HasCredential: true}, mongoWordsNow); !w.Wide || !w.ReplicaSet || !w.HasCredential {
		t.Errorf("flags lost: %+v", w)
	}
	future := mongoWordsNow.Add(time.Hour)
	if w := DescribeMongo(MongoStatus{State: MongoOK, LastOK: &future}, mongoWordsNow); w.LastOK != nil {
		t.Errorf("a future lastOK was kept: %+v", w)
	}
	past := mongoWordsNow.Add(-time.Hour)
	if w := DescribeMongo(MongoStatus{State: MongoOK, LastOK: &past}, mongoWordsNow); w.LastOK == nil {
		t.Error("a past lastOK was dropped")
	}
}

var (
	mongoScriptPriv    = regexp.MustCompile(`\{resource: \{([^}]*)\}, actions: \[([^\]]*)\]\}`)
	mongoScriptDB      = regexp.MustCompile(`db: "([^"]*)", collection: "([^"]*)"`)
	mongoScriptAction  = regexp.MustCompile(`"([A-Za-z]+)"`)
	mongoScriptPromise = regexp.MustCompile(`pwd: passwordPrompt\(\)`)
)

func TestMongoScriptUsesOnlyAllowedActions(t *testing.T) {
	script := MongoAclScript()
	privs := mongoScriptPriv.FindAllStringSubmatch(script, -1)
	if len(privs) != 2 {
		t.Fatalf("expected two privileges: %q", script)
	}
	for _, p := range privs {
		var res bson.D
		coll := ""
		if p[1] == "cluster: true" {
			res = bson.D{{Key: "cluster", Value: true}}
		} else if m := mongoScriptDB.FindStringSubmatch(p[1]); m != nil {
			res = bson.D{{Key: "db", Value: m[1]}, {Key: "collection", Value: m[2]}}
			coll = m[2]
		} else {
			t.Fatalf("unknown resource %q", p[1])
		}
		var actions bson.A
		for _, a := range mongoScriptAction.FindAllStringSubmatch(p[2], -1) {
			actions = append(actions, a[1])
			if a[1] == "find" && coll != "system.profile" {
				t.Errorf("find on %q", coll)
			}
		}
		if len(actions) == 0 {
			t.Fatalf("no actions in %q", p[0])
		}
		raw, err := bson.Marshal(bson.D{{Key: "resource", Value: res}, {Key: "actions", Value: actions}})
		if err != nil {
			t.Fatal(err)
		}
		if bbmongo.TooWide([]bson.Raw{raw}) {
			t.Errorf("the script grants more than the allow-list: %q", p[0])
		}
	}
	for _, want := range []string{"use admin", `role: "unravisBlackbox"`, `user: "unravis-bb"`, `roles: ["unravisBlackbox"]`,
		`db.dropUser("unravis-bb")`, `db.dropRole("unravisBlackbox")`, `"serverStatus", "replSetGetStatus", "inprog"`} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	if !mongoScriptPromise.MatchString(script) || strings.Contains(strings.ToLower(script), "paste") || strings.Contains(script, "pwd: \"") {
		t.Errorf("the script must ask for the password and hold none: %q", script)
	}
}
