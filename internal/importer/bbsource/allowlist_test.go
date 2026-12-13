package bbsource

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/evidence"
)

// service and state are the only attributes of a service-state event; neither the importer's allow-list, the outward
// projection nor the case export may strip them.
func TestServiceStateAttrsSurviveEveryAllowList(t *testing.T) {
	in := map[string]string{"service": "redis", "state": "down"}
	allowed := New().AllowedAttrs()
	exported := evidence.ExportAttrNames(Name)
	projected := evidence.ProjectEventAttrs(in, false)
	for k := range in {
		if !allowed[k] {
			t.Errorf("%q is not in AllowedAttrs", k)
		}
		if !exported[k] {
			t.Errorf("%q is not in the case export policy", k)
		}
		if projected[k] != in[k] {
			t.Errorf("ProjectEventAttrs dropped %q", k)
		}
	}
}

// The export enum of the state words is a copy (evidence cannot import this package); it must hold the recorder words
// of both services plus "unknown", and the services.
func TestServiceStateWordsMatchExportEnum(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "evidence", "caseexport_enums.go"))
	if err != nil {
		t.Fatal(err)
	}
	words := func(name string) []string {
		m := regexp.MustCompile(`(?s)\b` + name + `\s*=\s*fold\((.*?)\)\r?\n`).FindStringSubmatch(string(src))
		if m == nil {
			t.Fatalf("%s not found in caseexport_enums.go", name)
		}
		var out []string
		for _, q := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1) {
			out = append(out, q[1])
		}
		sort.Strings(out)
		return out
	}
	want := map[string]bool{stateUnknown: true}
	for _, set := range []map[string]bool{redisStateWords, mongoStateWords} {
		for w := range set {
			want[w] = true
		}
	}
	var wantList []string
	for w := range want {
		wantList = append(wantList, w)
	}
	sort.Strings(wantList)
	if got := words("blackboxServiceStates"); strings.Join(got, ",") != strings.Join(wantList, ",") {
		t.Errorf("export states %v, importer words %v", got, wantList)
	}
	if got := words("blackboxServices"); strings.Join(got, ",") != serviceMongo+","+serviceRedis {
		t.Errorf("export services %v", got)
	}
}

// The export's provider list is a copy of the recorder's fixed provider table (evidence cannot import internal/blackbox); every
// name the importer can write must be on it, or the case export drops the provider of a storage reset.
func TestEventProviderNamesMatchExportEnum(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "evidence", "caseexport_enums.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)\bblackboxEventProviders\s*=\s*fold\((.*?)\)\r?\n`).FindStringSubmatch(string(src))
	if m == nil {
		t.Fatal("blackboxEventProviders not found in caseexport_enums.go")
	}
	var got []string
	for _, q := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1) {
		got = append(got, q[1])
	}
	var want []string
	for c := 1; c < 256; c++ {
		if n := blackbox.EventProviderName(uint8(c)); n != "" {
			want = append(want, n)
		}
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("export providers %v, recorder table %v", got, want)
	}
	if !New().AllowedAttrs()["provider"] || !evidence.ExportAttrNames(Name)["provider"] {
		t.Error("provider is not allowed or not exported")
	}
}
