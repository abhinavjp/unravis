package blackbox

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

// The status field "wide" keeps its old meaning (a login accepted although its privileges are too wide). A warning that only
// says the privileges could not be read, or a clean login, never sets it; the warning text rides in the additive note.
func TestMongoWideFlagMeansTooWideOnly(t *testing.T) {
	cases := []struct {
		name     string
		reply    func(t *testing.T) bson.Raw
		wantWide bool
		wantNote string // a part of the warning, "" for none
	}{
		{"too wide accepted", func(t *testing.T) bson.Raw {
			return mongoPrivs(t, bson.D{{Key: "anyResource", Value: true}}, "anyAction")
		}, true, "more than read"},
		{"could not read the privileges", func(t *testing.T) bson.Raw {
			return mongoDoc(t, bson.D{{Key: "ok", Value: 1}})
		}, false, "could not check what this user can do"},
		{"clean", func(t *testing.T) bson.Raw {
			return mongoPrivs(t, bson.D{{Key: "cluster", Value: true}}, "serverStatus")
		}, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newMongoRig(t, true)
			r.fake.replies[bbmongo.CmdConnectionStatus] = c.reply(t)
			g := r.group()
			out := r.collect(g)
			if out.State != MongoOK {
				t.Fatalf("state = %q, want ok (a warning never blocks)", out.State)
			}
			if g.wide != c.wantWide {
				t.Errorf("wide = %v, want %v", g.wide, c.wantWide)
			}
			if (c.wantNote == "") != (out.Note == "") || !strings.Contains(out.Note, c.wantNote) {
				t.Errorf("note = %q, want it to contain %q", out.Note, c.wantNote)
			}
			st := ReadMongoStatus(r.cfg.Folder, r.clock)
			if st.Wide != c.wantWide {
				t.Errorf("status file wide = %v, want %v", st.Wide, c.wantWide)
			}
			if st.Note != out.Note {
				t.Errorf("status file note = %q, want %q", st.Note, out.Note)
			}
			if w := DescribeMongo(st, r.clock); w.Wide != c.wantWide || w.Note != out.Note {
				t.Errorf("words wide = %v note = %q, want %v and %q", w.Wide, w.Note, c.wantWide, out.Note)
			}
		})
	}
}
