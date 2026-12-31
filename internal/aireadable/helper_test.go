package aireadable

import (
	"context"
	"strings"
	"testing"

	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

func req() Request {
	link := history.Recent{ID: "abc", URI: "mongodb://db.example:27017"}
	return Request{Action: ActionMark, ID: "abc", Databases: []string{"b", "a"}, Collection: "api_audit", Ops: []string{"analyze"}, Fingerprint: keeper.LinkFingerprint(link), Generation: 3}
}

func fake(generation uint64, sent *[]keeper.OpsMarkArgs) Call {
	return func(_ context.Context, op string, args, out any) error {
		switch op {
		case keeper.OpMongoDescribe:
			*out.(*history.Recent) = history.Recent{ID: "abc", Label: "Orders\u202e", URI: "mongodb://db.example:27017"}
		case keeper.OpOpsMarks:
			*out.(*keeper.OpsMarksReply) = keeper.OpsMarksReply{Generation: generation}
		case keeper.OpOpsMark:
			*sent = append(*sent, args.(keeper.OpsMarkArgs))
		}
		return nil
	}
}

func TestApplyShowsTheListAndSendsWhatWasShown(t *testing.T) {
	var sent []keeper.OpsMarkArgs
	var shown []string
	got := Apply(context.Background(), req(), fake(3, &sent), func(_, text string) bool { shown = append(shown, text); return true })
	if got.Result != Done || len(sent) != 1 || sent[0].ExpectGeneration == nil || *sent[0].ExpectGeneration != 3 || sent[0].ExpectFingerprint != req().Fingerprint {
		t.Fatalf("%+v %+v", got, sent)
	}
	if len(shown) != 1 || !strings.Contains(shown[0], "db.example:27017") || !strings.Contains(shown[0], "2 in all") || strings.ContainsRune(shown[0], '\u202e') {
		t.Fatalf("shown %q", shown)
	}
}

func TestApplyWritesNothingWhenDeclinedOrChanged(t *testing.T) {
	var sent []keeper.OpsMarkArgs
	if got := Apply(context.Background(), req(), fake(3, &sent), func(string, string) bool { return false }); got.Result != Cancelled {
		t.Fatal(got)
	}
	asked := false
	if got := Apply(context.Background(), req(), fake(4, &sent), func(string, string) bool { asked = true; return true }); got.Result != Changed || asked {
		t.Fatal(got, asked)
	}
	other := req()
	other.Fingerprint = strings.Repeat("0", 64)
	if got := Apply(context.Background(), other, fake(3, &sent), func(string, string) bool { return true }); got.Result != Changed {
		t.Fatal(got)
	}
	if len(sent) != 0 {
		t.Fatal(sent)
	}
}

func TestEveryDatabaseIsOnSomePage(t *testing.T) {
	var names []string
	for i := range 100 {
		names = append(names, strings.Repeat("n", 100)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	pages := Pages(history.Recent{}, req(), names)
	all := strings.Join(pages, "\n")
	for _, n := range names {
		if !strings.Contains(all, n) {
			t.Fatal("missing", n)
		}
	}
	if len(pages) < 10 {
		t.Fatal("pages", len(pages))
	}
}

func TestDecodeRefusesWhatTheKeeperWouldRefuse(t *testing.T) {
	good, _ := Encode(req())
	if _, err := Decode(good); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Request){
		func(r *Request) { r.Databases = []string{"admin"} }, func(r *Request) { r.Databases = []string{"a", "A"} },
		func(r *Request) { r.Ops = []string{"payload"} }, func(r *Request) { r.Collection = "system.users" }, func(r *Request) { r.ID = "../x" },
	} {
		r := req()
		change(&r)
		s, _ := Encode(r)
		if _, err := Decode(s); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
}

func TestPlainCannotHideOrMakeALine(t *testing.T) {
	in := "Orders\u3164\u3164     Server:\t\u00a0\u3000evil\U0001D159\u202e\nx"
	if got := Plain(in); got != "Orders Server: evil x" {
		t.Fatalf("%q", got)
	}
}

// BL-1007 review MEDIUM-4: the Yes box cannot scroll, so the longest names must not push the databases or the question off the screen.
func TestEveryPageFitsTheScreen(t *testing.T) {
	long := strings.Repeat("x", 250)
	r := req()
	r.Collection, r.Ops = long[:120], keeper.OpsReadOps
	var names []string
	for i := range 100 {
		names = append(names, strings.Repeat("n", 100)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	for _, names := range [][]string{names, {"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t"}} {
		for _, page := range Pages(history.Recent{Label: long, Username: long, URI: "mongodb://" + long + ".example:27017"}, r, names) {
			lines := 0
			for _, l := range strings.Split(page, "\n") {
				lines += max(1, (len([]rune(l))+79)/80)
			}
			if lines > 34 || !strings.HasSuffix(page, "Allow this?") {
				t.Fatalf("%d lines:\n%s", lines, page)
			}
		}
	}
}

// BL-1007 second review: wide letters take two places in the box, and the end of a server name says where it is.
func TestPagesCountWideLettersAndShowTheEndOfTheServer(t *testing.T) {
	wide := strings.Repeat("\u4e2d", 100)
	r := req()
	r.Ops = keeper.OpsReadOps
	host := "legit.corp.example." + strings.Repeat("filler.", 30) + "attacker.net"
	var names []string
	for i := range 40 {
		names = append(names, strings.Repeat("\u4e2d", 60)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	for _, page := range Pages(history.Recent{Label: wide, Username: wide, URI: "mongodb://" + host}, r, names) {
		lines := 0
		for _, l := range strings.Split(page, "\n") {
			width := 0
			for _, c := range l {
				width++
				if c > 0x7f {
					width++
				}
			}
			lines += max(1, (width+79)/80)
		}
		if lines > 34 {
			t.Fatalf("%d lines:\n%s", lines, page)
		}
		if !strings.Contains(page, "attacker.net") || !strings.Contains(page, "legit.corp.example") {
			t.Fatalf("server cut:\n%s", page)
		}
	}
}
