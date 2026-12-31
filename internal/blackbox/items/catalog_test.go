package items

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// jsonKeys are the json names of a struct's fields.
func jsonKeys(t *testing.T, v any) []string {
	t.Helper()
	var keys []string
	typ := reflect.TypeOf(v)
	for i := 0; i < typ.NumField(); i++ {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			keys = append(keys, name)
		}
	}
	return keys
}

func idsOf(a AreaCatalog, pick func(Item) bool) []string {
	var out []string
	for _, i := range a.Items {
		if pick(i) {
			out = append(out, i.RecorderIDsOrSelf()...)
		}
	}
	sort.Strings(out)
	return out
}

func TestBBCK7CatalogParsesAndValidates(t *testing.T) {
	c := Load()
	if len(c.Areas) != 4 {
		t.Fatalf("want 4 areas, got %d", len(c.Areas))
	}
	for _, name := range Areas() {
		a, ok := ForArea(name)
		if !ok || len(a.Items) == 0 {
			t.Fatalf("area %s is empty or missing", name)
		}
	}
	if _, ok := ForArea("nosuch"); ok {
		t.Fatal("ForArea accepted an unknown area")
	}
}

func TestBBCK7ValidateRefusesBrokenCatalogs(t *testing.T) {
	fresh := func() Catalog {
		var c Catalog
		if err := json.Unmarshal(catalogJSON, &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	cases := map[string]func(c *Catalog){
		"repeated id": func(c *Catalog) {
			a := c.Areas["sql"]
			a.Items = append(a.Items, a.Items[0])
			c.Areas["sql"] = a
		},
		"need that does not exist": func(c *Catalog) {
			a := c.Areas["redis"]
			a.Items[len(a.Items)-1].Needs = []string{"ghost"}
			c.Areas["redis"] = a
		},
		"group that does not exist": func(c *Catalog) {
			a := c.Areas["mongo"]
			a.Items[0].Group = "ghost"
			c.Areas["mongo"] = a
		},
		"starting point lists an always-on item": func(c *Catalog) {
			a := c.Areas["sql"]
			a.StartingPoints[0].ItemIDs = append(a.StartingPoints[0].ItemIDs, "requests")
			c.Areas["sql"] = a
		},
		"unknown cost": func(c *Catalog) {
			a := c.Areas["sql"]
			a.Items[0].Cost = "Cheap"
			c.Areas["sql"] = a
		},
		"missing area": func(c *Catalog) { delete(c.Areas, "recorder") },
		"extra area":   func(c *Catalog) { c.Areas["oracle"] = c.Areas["sql"] },
	}
	for name, mutate := range cases {
		c := fresh()
		mutate(&c)
		if err := Validate(c); err == nil {
			t.Errorf("%s: Validate accepted it", name)
		}
	}
	if err := Validate(fresh()); err != nil {
		t.Fatalf("the shipped catalog fails Validate: %v", err)
	}
}

func TestBBCK7ServedBytesAreTheFile(t *testing.T) {
	disk, err := os.ReadFile("catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(JSON(), disk) {
		t.Fatal("JSON() is not the bytes of catalog.json")
	}
	sub, ok := AreaJSON("redis")
	if !ok {
		t.Fatal("AreaJSON(redis) not found")
	}
	var whole, one struct {
		Areas map[string]json.RawMessage `json:"areas"`
	}
	if err := json.Unmarshal(disk, &whole); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(sub, &one); err != nil {
		t.Fatal(err)
	}
	if len(one.Areas) != 1 || !bytes.Equal(one.Areas["redis"], whole.Areas["redis"]) {
		t.Fatal("the redis slice is not the file's own redis object")
	}
	if _, ok := AreaJSON("nosuch"); ok {
		t.Fatal("AreaJSON accepted an unknown area")
	}
}

// BBCK-7: the catalog and the recorder must agree in both directions. A check the recorder gains without a catalog row, or a catalog
// row for a check the recorder does not have, fails here.
func TestBBCK7SQLCatalogMatchesRecorder(t *testing.T) {
	a, _ := ForArea(AreaSQL)
	// Extra checks: every kind the registry offers except the query-text one (a flag, written as sql.queryText), and no other.
	want := bbsql.ExtraKinds()
	sort.Strings(want)
	if got := idsOf(a, func(i Item) bool { return i.Kind == KindCheck }); !slices.Equal(got, want) {
		t.Errorf("SQL checks in the catalog %v differ from the recorder's extra checks %v", got, want)
	}
	// The seven always-on checks are the Standard samplers.
	var standard []string
	for _, s := range bbsql.Samplers() {
		standard = append(standard, s.Kind())
	}
	sort.Strings(standard)
	if got := idsOf(a, func(i Item) bool { return i.Kind == KindAlways }); !slices.Equal(got, standard) {
		t.Errorf("SQL always-on rows %v differ from the Standard samplers %v", got, standard)
	}
	// Counters: the thirteen sqlHost fields.
	counters := idsOf(a, func(i Item) bool { return i.Kind == KindCounter })
	fields := blackbox.SQLHostCounterNames()
	sort.Strings(fields)
	if !slices.Equal(counters, fields) {
		t.Errorf("SQL counters in the catalog %v differ from the recorder's sqlHost fields %v", counters, fields)
	}
	// The three profiles: Everything's checks are the recorder's Everything extras, Deep's are the Deep extras.
	for profile, kinds := range map[string][]string{"everything": bbsql.ExtrasForProfile("everything"), "deep": bbsql.ExtrasForProfile("deep")} {
		sp, _ := a.StartingPoint(profile)
		var got []string
		for _, id := range sp.ItemIDs {
			if it, _ := a.Find(id); it.Kind == KindCheck {
				got = append(got, it.RecorderIDsOrSelf()...)
			}
		}
		sort.Strings(got)
		want := slices.Clone(kinds)
		sort.Strings(want)
		if !slices.Equal(got, want) {
			t.Errorf("starting point %s ticks %v but the recorder's profile runs %v", profile, got, want)
		}
	}
}

func TestBBCK7OtherAreasMatchRecorderSettings(t *testing.T) {
	redis, _ := ForArea(AreaRedis)
	wantRedis := []string{"clients", "latency", "slowArgs", "slowlog"}
	var settings []string
	for _, k := range jsonKeys(t, blackbox.RedisSettings{}) {
		if k != "profile" && k != "port" {
			settings = append(settings, k)
		}
	}
	sort.Strings(settings)
	if !slices.Equal(settings, wantRedis) {
		t.Errorf("RedisSettings rows changed to %v: update the catalog and this list", settings)
	}
	if got := idsOf(redis, func(i Item) bool { return i.Kind != KindAlways }); !slices.Equal(got, wantRedis) {
		t.Errorf("Redis rows in the catalog %v differ from the recorder's %v", got, wantRedis)
	}

	mongo, _ := ForArea(AreaMongo)
	var mongoKeys []string
	for _, k := range jsonKeys(t, blackbox.MongoSettings{}) {
		if k != "profile" && k != "port" {
			mongoKeys = append(mongoKeys, k)
		}
	}
	sort.Strings(mongoKeys)
	if got := idsOf(mongo, func(i Item) bool { return i.Kind != KindAlways }); !slices.Equal(got, mongoKeys) {
		t.Errorf("MongoDB rows in the catalog %v differ from the recorder's %v", got, mongoKeys)
	}

	rec, _ := ForArea(AreaRecorder)
	var switches []string
	for _, k := range jsonKeys(t, blackbox.Record{}) {
		// processScope is not a tick: it is a field of the record routes of its own (BL-1018), so no picker lists it.
		if k != "processScope" {
			switches = append(switches, k)
		}
	}
	sort.Strings(switches)
	var wantRec []string
	wantRec = append(wantRec, switches...)
	for row := range recorderCollectors {
		wantRec = append(wantRec, row)
		if _, ok := blackbox.LookupCollector(recorderCollectors[row]); !ok {
			t.Errorf("collector %s is not in the recorder's catalogue", recorderCollectors[row])
		}
	}
	wantRec = append(wantRec, "counters")
	for row := range autoRows {
		wantRec = append(wantRec, row)
	}
	sort.Strings(wantRec)
	if got := idsOf(rec, func(i Item) bool { return i.Kind != KindAlways }); !slices.Equal(got, wantRec) {
		t.Errorf("Recorder rows in the catalog %v differ from the recorder's switches and collectors %v", got, wantRec)
	}
	for _, id := range []string{"sqlHost", "events", "dumps"} {
		if _, ok := blackbox.CollectorOfGroup(id); !ok {
			t.Errorf("always-on row %q names a recorder group that does not exist", id)
		}
	}
}

// BL-132: every figure a person can see has its own four plain sentences, and every door gets them from the same file.
func TestBL132EveryFigureHasDetails(t *testing.T) {
	for area, a := range Load().Areas {
		for _, it := range a.Items {
			if want := max(1, len(it.Figures)); len(it.Details) != want {
				t.Errorf("%s/%s: %d details, want %d", area, it.ID, len(it.Details), want)
			}
			for _, d := range it.Details {
				if d.What == "" || d.Why == "" || d.Watch == "" || d.Stored == "" {
					t.Errorf("%s/%s: a details sentence is empty", area, it.ID)
				}
			}
		}
	}
}
