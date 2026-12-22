package statuscards

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }
func bptr(v bool) *bool      { return &v }

func ids(cards []Card) string {
	s := make([]string, len(cards))
	for i, c := range cards {
		s[i] = c.ID
	}
	return strings.Join(s, ",")
}

func find(t *testing.T, cards []Card, id string) Card {
	t.Helper()
	for _, c := range cards {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no %s card in %s", id, ids(cards))
	return Card{}
}

func runningPC() (Item, ThisPC) {
	last := time.Date(2026, 12, 3, 18, 55, 0, 0, time.UTC)
	it := Item{ThisPC: true, State: State{State: "running", Tone: "good", Label: "Recording"}, Facts: &Facts{
		IntervalSeconds: 10, Files: 12, KeepDays: 14, FreePercent: f64(63.4),
		SQL: &SQLFacts{Enabled: true, State: "on", LastOK: &last},
	}}
	pc := ThisPC{Installed: true, SQLInstalled: true, SQLRunning: true, RedisState: "ok", MongoState: "ok", Settings: &Settings{}}
	return it, pc
}

func TestAllEightCardsInTheWindowsOrder(t *testing.T) {
	it, pc := runningPC()
	cards := Build(it, pc)
	if got := ids(cards); got != "recorder,sql,redis,mongo,disk,gaps,time,files,sites" {
		t.Fatalf("order: %s", got)
	}
	for _, c := range cards {
		if c.Title == "" || c.State == "" || c.Note == "" || c.NeedsYou {
			t.Errorf("a good Blackbox card is incomplete or asks for the person: %+v", c)
		}
	}
	if h := HeadlineOf(cards, it); h.Text != "Nothing needs you now" || h.Tone != ToneGood || h.Sub != "" {
		t.Errorf("headline %+v", h)
	}
	if c := find(t, cards, "sql"); c.State != "Collecting" || c.Sub != "Last good read 2026-12-03 18:55 UTC" {
		t.Errorf("sql card %+v", c)
	}
	if c := find(t, cards, "recorder"); c.Note != "Every 10 s." {
		t.Errorf("recorder card %+v", c)
	}
	if c := find(t, cards, "files"); c.Note != "12 files, kept 14 days." {
		t.Errorf("files card %+v", c)
	}
	if c := find(t, cards, "disk"); c.Note != "63% free." || c.State != "All fine" {
		t.Errorf("disk card %+v", c)
	}
}

func TestOnlyKeepsOneAreaAndRejectsUnknown(t *testing.T) {
	it, pc := runningPC()
	cards := Build(it, pc)
	for _, a := range Areas {
		if !ValidArea(a) || len(Only(cards, a)) != 1 {
			t.Errorf("area %s: valid=%v kept=%d", a, ValidArea(a), len(Only(cards, a)))
		}
	}
	if ValidArea("sites") || ValidArea("") || ValidArea("SQL") || len(Only(cards, "nope")) != 0 || len(Only(cards, "")) != len(cards) {
		t.Error("area filter accepts something it should not")
	}
}

func TestHeadlineNamesWhatNeedsThePerson(t *testing.T) {
	it, pc := runningPC()
	pc.RedisState, pc.RedisShowScript = "password-needed", true
	h := HeadlineOf(Build(it, pc), it)
	if h.Text != "1 thing needs you: Redis" || h.Tone != ToneWarn {
		t.Errorf("one: %+v", h)
	}
	pc.MongoState = "down"
	if h := HeadlineOf(Build(it, pc), it); h.Text != "2 things need you: Redis and MongoDB" {
		t.Errorf("two: %+v", h)
	}
	it.Facts.SQL.State, it.Facts.SQL.LastOK = "auto-off", nil
	if h := HeadlineOf(Build(it, pc), it); h.Text != "3 things need you" || h.Tone != ToneBad {
		t.Errorf("many: %+v", h)
	}
	it.State = State{State: "stopped"}
	h = HeadlineOf(Build(it, pc), it)
	if h.Text != "Recording is stopped" || h.Tone != ToneBad || h.Sub != "Also needs you: SQL Server, Redis, MongoDB." {
		t.Errorf("stopped: %+v", h)
	}
	it.State = State{State: "running-late"}
	if h := HeadlineOf(Build(it, pc), it); h.Text != "Recording is late" || h.Tone != ToneWarn {
		t.Errorf("late: %+v", h)
	}
}

func TestRecorderStates(t *testing.T) {
	it, pc := runningPC()
	for state, want := range map[string][2]string{
		"running-late": {"Running late", ToneWarn}, "disk-low": {"Stopped", ToneBad}, "stopped": {"Stopped", ToneBad},
	} {
		it.State = State{State: state}
		if c := find(t, Build(it, pc), "recorder"); c.State != want[0] || c.Tone != want[1] || !c.NeedsYou {
			t.Errorf("%s: %+v", state, c)
		}
	}
	it.State = State{State: "unreachable", Tone: "weird", Label: "can't reach\u0007", Detail: "read the\nlog"}
	c := find(t, Build(it, pc), "recorder")
	if c.Tone != ToneIdle || c.State != "Can't reach" || c.Note != "read thelog" {
		t.Errorf("other state: %+v", c)
	}
	it.State = State{}
	if c := find(t, Build(it, pc), "recorder"); c.State != "Not read" || c.Note != "Nothing was read from the recorder yet." {
		t.Errorf("no state: %+v", c)
	}
}

func TestDiskGapsFilesTones(t *testing.T) {
	it, pc := runningPC()
	it.Facts.FreePercent, it.Facts.Gaps, it.Facts.Unread = f64(12), 2, 3
	cards := Build(it, pc)
	if c := find(t, cards, "disk"); c.Tone != ToneWarn || c.State != "Getting full" || !c.NeedsYou {
		t.Errorf("disk %+v", c)
	}
	if c := find(t, cards, "gaps"); c.Tone != ToneIdle || c.State != "Old gaps" || c.NeedsYou {
		t.Errorf("gaps %+v", c)
	}
	if c := find(t, cards, "files"); c.Tone != ToneWarn || c.NeedsYou || c.Note != "3 files were not read to the end." {
		t.Errorf("files (warn, but never asks for the person) %+v", c)
	}
	it.State = State{State: "disk-low"}
	if c := find(t, Build(it, pc), "disk"); c.Tone != ToneBad || c.State != "Too full" {
		t.Errorf("disk-low %+v", c)
	}
	it.Facts = nil
	if got := ids(Build(it, pc)); got != "recorder,redis,mongo,time,sites" {
		t.Errorf("no facts: %s", got)
	}
}

func TestSQLCardOnThisPC(t *testing.T) {
	it, pc := runningPC()
	cases := []struct {
		name     string
		edit     func(*Item, *ThisPC)
		word     string
		tone     string
		fix      string
		hasSteps bool
	}{
		{"not set up", func(i *Item, p *ThisPC) { p.SQLInstalled = false }, "Off", ToneIdle, "", false},
		{"stopped", func(i *Item, p *ThisPC) { p.SQLRunning = false }, "Stopped", ToneWarn, "unravis blackbox fix-script sql --why stopped", true},
		{"refused", func(i *Item, p *ThisPC) { i.Facts.SQL = &SQLFacts{State: "denied"}; p.SQLShowGrant = true }, "Needs access", ToneWarn, "unravis blackbox fix-script sql", true},
		{"refused, no grant shown", func(i *Item, p *ThisPC) { i.Facts.SQL = &SQLFacts{State: "denied"} }, "Needs access", ToneWarn, "", false},
		{"turned off", func(i *Item, p *ThisPC) { i.Facts.SQL = &SQLFacts{State: "auto-off"} }, "Turned itself off", ToneBad, "", false},
		{"retrying", func(i *Item, p *ThisPC) { i.Facts.SQL = &SQLFacts{State: "backing-off", Failures: 3} }, "Retrying", ToneWarn, "", false},
		{"runs but off", func(i *Item, p *ThisPC) { i.Facts.SQL = &SQLFacts{State: "off"} }, "Waiting", ToneIdle, "", false},
		{"waiting", func(i *Item, p *ThisPC) { i.Facts.SQL = &SQLFacts{Enabled: true, State: "on"} }, "Waiting", ToneIdle, "", false},
	}
	for _, c := range cases {
		i, p := it, pc
		f := *it.Facts
		i.Facts = &f
		c.edit(&i, &p)
		got := find(t, Build(i, p), "sql")
		if got.State != c.word || got.Tone != c.tone || got.Command != c.fix || (len(got.Steps) > 0) != c.hasSteps {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	i, p := it, pc
	i.Facts = &Facts{}
	p.SQLInstalled = false
	if find(t, Build(i, p), "sql").State != "Off" {
		t.Error("the service manager answers even when the recorder reports no SQL block")
	}
	p.Installed = false
	if got := ids(Build(i, p)); strings.Contains(got, "sql") {
		t.Errorf("no recorder, no facts: no SQL card, got %s", got)
	}
}

func TestRedisAndMongoCards(t *testing.T) {
	it, pc := runningPC()
	pc.Settings = &Settings{Redis: &RedisSettings{Profile: "everything", Port: 6380}}
	pc.RedisState = "password-refused"
	pc.RedisShowScript = true
	last := time.Date(2026, 12, 3, 9, 5, 0, 0, time.UTC)
	pc.RedisLastOK = &last
	c := find(t, Build(it, pc), "redis")
	if c.State != "Password refused" || c.Tone != ToneWarn || c.Button != "Fix sign-in" || c.Sub != "Port 6380, Everything set · Last good read 2026-12-03 09:05 UTC" || c.Command != "unravis blackbox fix-script redis" || !c.NeedsYou {
		t.Errorf("redis refused %+v", c)
	}
	pc.RedisSay = "Redis says\x00 hello"
	if got := find(t, Build(it, pc), "redis").Note; got != "Redis says hello" {
		t.Errorf("the server's own sentence wins, cleaned: %q", got)
	}
	pc.RedisState = "ok"
	if c := find(t, Build(it, pc), "redis"); c.State != "Recording" || c.Button != "Manage" || c.NeedsYou || c.Command != "" {
		t.Errorf("redis ok %+v", c)
	}
	off := false
	pc.Settings.Collectors = map[string]CollectorSetting{"redis.info": {On: &off}}
	if c := find(t, Build(it, pc), "redis"); c.State != "Switched off" || c.Tone != ToneIdle {
		t.Errorf("redis off %+v", c)
	}
	pc.Settings = nil
	pc.RedisState = "not-installed"
	if strings.Contains(ids(Build(it, pc)), "redis") {
		t.Error("a Redis that is not installed and has no settings gets no card")
	}
}

func TestMongoCard(t *testing.T) {
	it, pc := runningPC()
	pc.MongoState, pc.MongoShowScript = "wide", true
	c := find(t, Build(it, pc), "mongo")
	if c.State != "Too many rights" || c.Tone != ToneWarn || c.Note != mongoCardLine["wide"] || c.Button != "Fix sign-in" || c.Command != "unravis blackbox fix-script mongo" {
		t.Errorf("mongo wide %+v", c)
	}
	pc.MongoSay = "Server's own words."
	if c := find(t, Build(it, pc), "mongo"); c.Note != "Server's own words." {
		t.Errorf("the server's sentence wins %+v", c)
	}
	pc.MongoState = "not-installed"
	if strings.Contains(ids(Build(it, pc)), "mongo") {
		t.Error("not installed, no settings: no card")
	}
	pc.Settings = &Settings{Mongo: &MongoSettings{}}
	if c := find(t, Build(it, pc), "mongo"); c.State != "Set to record" || c.Sub != "Port 27017" || c.Tone != ToneIdle {
		t.Errorf("mongo set %+v", c)
	}
	pc.MongoState = "no-credential-needed"
	if c := find(t, Build(it, pc), "mongo"); c.State != "Recording" || c.Tone != ToneGood || c.NeedsYou {
		t.Errorf("mongo recording %+v", c)
	}
}

func TestBlackboxOnAnotherServer(t *testing.T) {
	it := Item{State: State{State: "running", Tone: "good"}, Facts: &Facts{IntervalSeconds: 15, Files: 1}}
	cards := Build(it, ThisPC{Installed: true, RedisState: "password-needed", Settings: &Settings{Targets: []Target{{Kind: "appPool"}}}})
	if got := ids(cards); got != "recorder,sql,redis,mongo,gaps,time,files" {
		t.Fatalf("another server: %s", got)
	}
	for _, id := range []string{"sql", "redis", "mongo"} {
		c := find(t, cards, id)
		if c.State != "Not known from here" || c.Tone != ToneIdle || c.NeedsYou || len(c.Steps) == 0 || c.Command != "unravis blackbox fix-script "+id {
			t.Errorf("%s %+v", id, c)
		}
	}
	it.Facts.SQL = &SQLFacts{State: "denied"}
	c := find(t, Build(it, ThisPC{}), "sql")
	if c.State != "Needs access" || c.Note != noteSQLGrantRemote || len(c.Steps) != 4 {
		t.Errorf("remote sql refused %+v", c)
	}
	it.Facts.SQL = &SQLFacts{State: "backing-off"}
	if c := find(t, Build(it, ThisPC{}), "sql"); len(c.Steps) != 0 {
		t.Errorf("a retrying remote reader gets no admin steps: %+v", c)
	}
}

func TestSitesCard(t *testing.T) {
	it, pc := runningPC()
	if c := find(t, Build(it, pc), "sites"); c.State != "Whole machine only" || c.NeedsYou {
		t.Errorf("no targets %+v", c)
	}
	pc.Settings.Targets = []Target{{Kind: "appPool"}, {Kind: "appPool"}, {Kind: "service"}}
	if c := find(t, Build(it, pc), "sites"); c.State != "Watched closely" || c.Note != "2 app pools and 1 service get their own processor and memory figures." {
		t.Errorf("targets %+v", c)
	}
}

// The input types decode the dashboard's own list answer. This is its shape, with a state the cards must read.
func TestDecodesTheDashboardAnswer(t *testing.T) {
	const raw = `{"items":[{"id":"bb-000000000000000000000001","thisPc":true,"state":{"state":"running","label":"Recording","tone":"good"},
	  "facts":{"intervalSeconds":10,"files":3,"gaps":0,"freePercent":55.5,"sql":{"enabled":true,"state":"on","lastOK":"2026-12-03T18:55:00Z"}}}],
	  "thisPc":{"installed":true,"sqlInstalled":true,"sqlRunning":true,"redisState":"ok","mongoState":"unknown","settings":{"redis":{"port":6379},"targets":[{"kind":"service","name":"w3svc"}]}}}`
	var in struct {
		Items  []Item `json:"items"`
		ThisPC ThisPC `json:"thisPc"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	cards := Build(in.Items[0], in.ThisPC)
	if got := ids(cards); got != "recorder,sql,redis,disk,gaps,time,files,sites" {
		t.Errorf("cards: %s", got)
	}
	if c := find(t, cards, "redis"); c.Sub != "Port 6379, Standard set" {
		t.Errorf("redis %+v", c)
	}
}

// Nothing a card carries is a place for a secret: the output has no field that could hold one, and its words never print a credential.
func TestCardOutputHasNoSecretFields(t *testing.T) {
	it, pc := runningPC()
	pc.RedisState, pc.RedisShowScript, pc.MongoState, pc.MongoShowScript = "denied", true, "denied", true
	raw, err := json.Marshal(struct {
		Headline Headline
		Cards    []Card
	}{HeadlineOf(Build(it, pc), it), Build(it, pc)})
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	_ = json.Unmarshal(raw, &tree)
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if l := strings.ToLower(k); strings.Contains(l, "pass") || strings.Contains(l, "pwd") || strings.Contains(l, "secret") || strings.Contains(l, "token") || strings.Contains(l, "key") || strings.Contains(l, "uri") {
					t.Errorf("a card field is named like a secret: %s", k)
				}
				walk(val)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(tree)
}

// FID-24 parity: when the recorder signs in to SQL Server with a SQL login, the No access card's command names that login, as the app's
// grant does; with the recorder's Windows account it stays the plain command. A login that is not safe on a command line reads NAME.
func TestFID24GrantCommandNamesTheSQLLogin(t *testing.T) {
	for _, c := range []struct{ signIn, login, want string }{
		{"sql", "blackbox_reader", "unravis blackbox fix-script sql --login blackbox_reader"},
		{"sql", "audit reader", `unravis blackbox fix-script sql --login "audit reader"`},
		{"sql", `x"; drop`, "unravis blackbox fix-script sql --login NAME"},
		{"sql", "$env:x", "unravis blackbox fix-script sql --login NAME"},
		{"sql", "-why", "unravis blackbox fix-script sql --login NAME"},
		{"sql", `a b\`, "unravis blackbox fix-script sql --login NAME"},
		{"sql", `a\b`, "unravis blackbox fix-script sql --login NAME"},
		{"sql", "@x", "unravis blackbox fix-script sql --login NAME"},
		{"sql", "\u02bax", "unravis blackbox fix-script sql --login NAME"},
		{"sql", "j.smith@corp-1", "unravis blackbox fix-script sql --login j.smith@corp-1"},
		{"sql", "", "unravis blackbox fix-script sql"},
		{"windows", `NT SERVICE\UnravisBlackboxSQL`, "unravis blackbox fix-script sql"},
	} {
		it, pc := runningPC()
		f := *it.Facts
		it.Facts = &f
		it.Facts.SQL = &SQLFacts{State: "denied"}
		pc.SQLShowGrant, pc.SQLSignIn, pc.SQLLogin = true, c.signIn, c.login
		if got := find(t, Build(it, pc), "sql").Command; got != c.want {
			t.Errorf("%s %q: %q, want %q", c.signIn, c.login, got, c.want)
		}
	}
}
