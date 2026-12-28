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
