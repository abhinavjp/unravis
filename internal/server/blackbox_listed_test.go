package server

import (
	"net/http"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The panel offers "Add it to the list" only when the Blackbox found on this PC is
// not in the list. A Blackbox the person added by hand (its folder, an address, a
// share) is the same one, so it must count as listed, however it was typed.

const bbLocalHost = "WEB-HOST"

func bbListedEnv(t *testing.T) *bbEnv {
	t.Helper()
	old := blackbox.ResolveHost
	t.Cleanup(func() { blackbox.ResolveHost = old })
	blackbox.ResolveHost = func(h string) []string {
		if h == "web-host.corp.local" {
			return []string{"10.1.2.3"}
		}
		if h == "web-host.partner.example" {
			return []string{"203.0.113.9"}
		}
		return nil
	}
	b := newBBEnv(t, func(d *BlackboxDeps) {
		d.LocalNames = func() []string { return []string{bbLocalHost, "10.1.2.3"} }
	})
	cfg := blackbox.Config{Name: "web", Folder: `D:\UnravisBlackbox`, Port: blackbox.DefaultPort, Bind: "0.0.0.0", IntervalSeconds: 60}
	rec := func(r *simRec) { r.Key = "ubk-listed-test"; r.Host = bbLocalHost }
	b.pc.seed(cfg, bbRec("web", rec))
	for _, loc := range []string{`D:\UnravisBlackbox`, `\\` + bbLocalHost + `\UnravisBlackbox`, "http://localhost:7788", "http://10.1.2.3:7788", "http://web-host.corp.local:7788"} {
		b.world.put(loc, bbRec("web", rec))
	}
	return b
}

func TestBlackboxHandAddedEntryCountsAsListedOnThisPC(t *testing.T) {
	cases := []struct{ name, typed string }{
		{"folder", `D:\UnravisBlackbox`},
		{"folder other spelling", `d:/unravisblackbox/`},
		{"share of this PC", `\\` + bbLocalHost + `\UnravisBlackbox`},
		{"loopback address", "http://127.0.0.1:7788"},
		{"localhost address", "http://localhost:7788"},
		{"LAN address of this PC", "http://10.1.2.3:7788"},
		{"host name, fully qualified", "http://web-host.corp.local:7788"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bbListedEnv(t)
			if l := b.list(); !l.ThisPC.Installed || l.ThisPC.Listed {
				t.Fatalf("before adding: %+v", l.ThisPC)
			}
			key := ""
			if len(c.typed) > 4 && c.typed[:4] == "http" {
				key = "ubk-listed-test"
				b.world.put("http://127.0.0.1:7788", bbRec("web", func(r *simRec) { r.Key = key; r.Host = bbLocalHost }))
			}
			hand := b.mustAdd(c.typed, key)
			if hand.ThisPC {
				t.Fatal("a hand-added entry started as this PC")
			}
			l := b.list()
			if !l.ThisPC.Installed || !l.ThisPC.Listed || l.ThisPC.ListID != hand.ID {
				t.Fatalf("this PC = %+v, want listed as %s", l.ThisPC, hand.ID)
			}
			// The rescan the panel does after a change answers the same.
			var again bbThisPC
			decodeBody(t, b.e.get("/api/blackbox/this-pc"), &again)
			if !again.Listed || again.ListID != hand.ID {
				t.Fatalf("rescan = %+v", again)
			}
		})
	}
}

func TestBlackboxOtherBlackboxesDoNotHideThePrompt(t *testing.T) {
	b := bbListedEnv(t)
	// Another folder, another port on this PC, the same name on another PC, and a
	// remote address with this PC's port: none is the Blackbox found here.
	other := func(name, host, key string) *simBB {
		return bbRec(name, func(r *simRec) { r.Key = key; r.Host = host })
	}
	b.world.put(`E:\OtherBlackbox`, other("db", "OTHER-PC", ""))
	b.world.put("http://127.0.0.1:7790", other("cache", "OTHER-PC", "ubk-cache"))
	b.world.put(`\\other-pc\UnravisBlackbox`, other("files", "OTHER-PC", ""))
	b.world.put("http://other-pc:7788", other("web", "OTHER-PC", "ubk-other-web"))
	b.mustAdd(`E:\OtherBlackbox`, "")
	b.mustAdd("http://127.0.0.1:7790", "ubk-cache")
	b.mustAdd(`\\other-pc\UnravisBlackbox`, "")
	b.mustAdd("http://other-pc:7788", "ubk-other-web")
	// A host of another domain that shares only this PC's first label is not this PC
	// (the source wizard would attach a remote recorder as "this PC").
	b.world.put("http://web-host.partner.example:7788", other("web", "web-host.partner.example", "ubk-partner"))
	b.mustAdd("http://web-host.partner.example:7788", "ubk-partner")
	l := b.list()
	if len(l.Items) != 5 || !l.ThisPC.Installed || l.ThisPC.Listed || l.ThisPC.ListID != "" {
		t.Fatalf("this PC = %+v with %d entries", l.ThisPC, len(l.Items))
	}
}

func TestBlackboxFlaggedEntryStillWinsAndNothingFoundClaimsNothing(t *testing.T) {
	b := bbListedEnv(t)
	hand := b.mustAdd(`D:\UnravisBlackbox`, "")
	if err := b.bbs.SetThisPC(hand.ID, true); err != nil {
		t.Fatal(err)
	}
	if l := b.list(); !l.ThisPC.Listed || l.ThisPC.ListID != hand.ID {
		t.Fatalf("this PC = %+v", l.ThisPC)
	}
	// Nothing installed on this PC: an entry by the same folder is not "this PC".
	b2 := newBBEnv(t, nil)
	b2.world.put(`D:\UnravisBlackbox`, bbRec("web", nil))
	b2.mustAdd(`D:\UnravisBlackbox`, "")
	if l := b2.list(); l.ThisPC.Installed || l.ThisPC.Listed {
		t.Fatalf("this PC = %+v", l.ThisPC)
	}
}

// BBUI-1: an entry recognised as this PC's Blackbox (by its folder, an address, a
// share) must say thisPc in the list, or the panel shows "this is not the Blackbox
// installed on this PC" next to "Ready" for the very Blackbox that is installed here.
func TestBlackboxRecognisedEntryIsThisPcInTheListAndIsKept(t *testing.T) {
	b := bbListedEnv(t)
	hand := b.mustAdd(`D:\UnravisBlackbox`, "") // winok: the fake world answers by name on every OS
	if hand.ThisPC {
		t.Fatal("a hand-added entry started as this PC")
	}
	l := b.list()
	if len(l.Items) != 1 || !l.Items[0].ThisPC || !l.ThisPC.Listed || l.ThisPC.ListID != hand.ID {
		t.Fatalf("list = %+v this PC = %+v", l.Items, l.ThisPC)
	}
	saved, err := b.bbs.Get(hand.ID)
	if err != nil || !saved.ThisPC {
		t.Fatalf("saved entry = %+v %v, want it kept as this PC", saved, err)
	}
	// The read key is this PC's to show; a folder has none, so it says so (not "not this PC").
	bbFail(t, b.post("/api/blackbox/"+hand.ID+"/reveal-key", ""), http.StatusNotFound, "no-key")
}

func TestBlackboxRemoteEntryStaysAnotherServer(t *testing.T) {
	b := bbListedEnv(t)
	b.world.put("http://other-pc:7788", bbRec("web", func(r *simRec) { r.Key = "ubk-other-web"; r.Host = "OTHER-PC" }))
	remote := b.mustAdd("http://other-pc:7788", "ubk-other-web")
	l := b.list()
	if len(l.Items) != 1 || l.Items[0].ThisPC || l.ThisPC.Listed {
		t.Fatalf("list = %+v this PC = %+v", l.Items, l.ThisPC)
	}
	if saved, _ := b.bbs.Get(remote.ID); saved.ThisPC {
		t.Fatal("a remote entry was saved as this PC")
	}
	bbFail(t, b.post("/api/blackbox/"+remote.ID+"/reveal-key", ""), http.StatusForbidden, "not-this-pc")
}

func TestBlackboxNothingInstalledNeverMakesAnEntryThisPc(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(`D:\UnravisBlackbox`, bbRec("web", nil)) // winok: the fake world answers by name on every OS
	hand := b.mustAdd(`D:\UnravisBlackbox`, "")          // winok: the fake world answers by name on every OS
	l := b.list()
	if len(l.Items) != 1 || l.Items[0].ThisPC || l.ThisPC.Installed || l.ThisPC.Listed {
		t.Fatalf("list = %+v this PC = %+v", l.Items, l.ThisPC)
	}
	if saved, _ := b.bbs.Get(hand.ID); saved.ThisPC {
		t.Fatal("an entry became this PC while nothing is installed here")
	}
}
