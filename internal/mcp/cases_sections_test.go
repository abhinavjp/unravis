package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// GAP-32: cases_show also gives the source tags, the imported files, the environments and the sampler state of the case, from the app's own
// routes, with no path, key, supplied text or file hash, and with fixed words when one section cannot be read.

func TestGAP32CasesShowGivesTheFourSections(t *testing.T) {
	f := newCsFake(t)
	m := csRoundTrip(t, mustCall(t, f.bridge(), "cases_show", string(csShowArgs())))
	tags, _ := m["sourceTags"].([]any)
	if len(tags) != 2 {
		t.Fatalf("sourceTags: %v", m["sourceTags"])
	}
	tag := tags[0].(map[string]any)
	for k, want := range map[string]any{"kind": "mongodb-database", "label": "Payroll audit", "env": "UK-PROD", "portal": "employee", "api": "Payslips", "classification": "audit", "importId": float64(7), "created": "2026-12-01T06:30:00Z"} {
		if tag[k] != want {
			t.Errorf("tag %s = %v, want %v", k, tag[k], want)
		}
	}
	files, _ := m["importList"].([]any)
	if len(files) != 2 {
		t.Fatalf("importList: %v", m["importList"])
	}
	file := files[0].(map[string]any)
	for k, want := range map[string]any{"importer": "iis-w3c", "fileName": "u_ex261201.log", "bytes": float64(2048), "rows": float64(900), "rejected": float64(3), "hostLabel": "UK-WEB-01", "tzRule": "UTC",
		"imported": "2026-12-02T07:00:00Z", "status": "ok"} {
		if file[k] != want {
			t.Errorf("import %s = %v, want %v", k, file[k], want)
		}
	}
	q, _ := file["quality"].(map[string]any)
	if q["coverageFirst"] != "2026-12-01T06:00:00Z" || q["coverageLast"] != "2026-12-01T09:00:00Z" || q["sourceVersion"] != "10.0" {
		t.Errorf("quality: %v", q)
	}
	if gaps, _ := file["knownGaps"].([]any); len(gaps) != 1 || gaps[0] != "no time-taken column" {
		t.Errorf("knownGaps: %v", file["knownGaps"])
	}
	if envs, _ := m["environmentNames"].([]any); len(envs) != 2 || envs[0] != "UK-PROD" {
		t.Errorf("environmentNames: %v", m["environmentNames"])
	}
	sm, _ := m["sampler"].(map[string]any)
	if sm["state"] != "stopped" || sm["samples"] != float64(12) || sm["since"] != "2026-12-01T06:00:00Z" || sm["stopReason"] != "stopped by the person" {
		t.Errorf("sampler: %v", m["sampler"])
	}
	if secs, _ := m["sections"].([]any); len(secs) != 4 {
		t.Errorf("sections: %v", m["sections"])
	}
	if errs, _ := m["sectionErrors"].([]any); len(errs) != 0 || m["sectionsTruncated"] != false {
		t.Errorf("sectionErrors %v truncated %v", m["sectionErrors"], m["sectionsTruncated"])
	}
	if raw, _ := json.Marshal(m); strings.Contains(string(raw), "PLANTED") {
		t.Errorf("a planted value came back: %s", raw)
	}
}

func TestGAP32SectionsCanBeNarrowedOrLeftOut(t *testing.T) {
	f := newCsFake(t)
	m := csRoundTrip(t, mustCall(t, f.bridge(), "cases_show", `{"id":"`+csTestID+`","sections":["imports"]}`))
	if _, has := m["sourceTags"]; has {
		t.Errorf("a section that was not asked for is there: %v", m["sourceTags"])
	}
	if files, _ := m["importList"].([]any); len(files) != 2 {
		t.Errorf("importList: %v", m["importList"])
	}
	if want := "GET /api/cases/" + csTestID + ",GET /api/cases/" + csTestID + "/imports"; f.hitList() != want {
		t.Errorf("requests: %s", f.hitList())
	}
	g := newCsFake(t)
	n := csRoundTrip(t, mustCall(t, g.bridge(), "cases_show", `{"id":"`+csTestID+`","sections":[]}`))
	if g.count() != 1 || n["sections"] == nil {
		t.Errorf("an empty list reads no section: %d requests, %v", g.count(), n["sections"])
	}
	for _, bad := range []string{`{"id":"` + csTestID + `","sections":["paths"]}`, `{"id":"` + csTestID + `","sections":["imports","imports"]}`, `{"id":"` + csTestID + `","sections":"imports"}`} {
		if _, err := newCsFake(t).bridge().call(t.Context(), "cases_show", json.RawMessage(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestGAP32ASectionThatFailsIsNamedAndTheRestStays(t *testing.T) {
	f := newCsFake(t)
	f.secBad = "/imports"
	m := csRoundTrip(t, mustCall(t, f.bridge(), "cases_show", string(csShowArgs())))
	errs, _ := m["sectionErrors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("sectionErrors: %v", m["sectionErrors"])
	}
	e := errs[0].(map[string]any)
	if e["section"] != "imports" || !strings.Contains(e["text"].(string), "could not be read") || strings.Contains(e["text"].(string), "PLANTED") {
		t.Errorf("section error: %v", e)
	}
	if _, has := m["importList"]; has {
		t.Errorf("a failed section has rows: %v", m["importList"])
	}
	if tags, _ := m["sourceTags"].([]any); len(tags) != 2 {
		t.Errorf("the other sections are lost: %v", m["sourceTags"])
	}
	if secs, _ := m["sections"].([]any); len(secs) != 3 {
		t.Errorf("sections served: %v", m["sections"])
	}
}

func TestGAP32SectionListsAreCappedAndHostTextIsCut(t *testing.T) {
	f := newCsFake(t)
	f.nTags = csMaxSectionRows + 20
	m := csRoundTrip(t, mustCall(t, f.bridge(), "cases_show", string(csShowArgs())))
	if got := len(m["sourceTags"].([]any)); got != csMaxSectionRows || m["sectionsTruncated"] != true {
		t.Errorf("tags %d truncated %v", got, m["sectionsTruncated"])
	}
	if got := len(m["importList"].([]any)); got != csMaxSectionRows {
		t.Errorf("files %d", got)
	}
	for _, in := range []string{`C:\Users\x\a.log`, `/var/log/b.log`, `..\..\c.log`, `plain.log`} {
		got := csBaseName(in)
		if strings.ContainsAny(got, `/\`) {
			t.Errorf("csBaseName(%q) = %q", in, got)
		}
	}
}

func TestGAP32SectionPathsAreExact(t *testing.T) {
	for op, suffix := range map[csOp]string{csOpSources: "/sources", csOpImports: "/imports", csOpEnvs: "/environments", csOpSampler: "/sampler"} {
		if got, err := csPath(op, csTestID, false, 0); err != nil || got != "/api/cases/"+csTestID+suffix {
			t.Errorf("op %d: %q %v", op, got, err)
		}
		if _, err := csPath(op, csTestID+"/key", false, 0); err == nil {
			t.Errorf("op %d took a bad id", op)
		}
		if _, err := csPath(op, "", false, 0); err == nil {
			t.Errorf("op %d took no id", op)
		}
	}
}

// BL-1071 (read part): checklist and theories are read only when named; secrets are masked and the records behind a theory are only counted.
func TestCaseSectionsChecklistAndTheories(t *testing.T) {
	want, err := csWantSections(nil)
	if err != nil || want["checklist"] || want["theories"] || len(want) != 4 {
		t.Fatalf("default sections = %v %v", want, err)
	}
	v, cut, err := ProjectCaseSection("aaaaaaaaaaaaaaaaaaaaaaaaab", "theories", []byte(`[{"text":"db slow, password=hunter2secret","state":"open","guards":["needs a second record"],"evidenceIds":["rec-secret-1","rec-secret-2"],"updatedAt":"2026-12-23T01:00:00Z"}]`))
	if err != nil || cut {
		t.Fatal(err, cut)
	}
	b, _ := json.Marshal(v)
	if s := string(b); strings.Contains(s, "hunter2secret") || strings.Contains(s, "rec-secret") || !strings.Contains(s, `"records":2`) {
		t.Fatalf("theories = %s", s)
	}
	v, _, err = ProjectCaseSection("aaaaaaaaaaaaaaaaaaaaaaaaab", "checklist", []byte(`{"items":[{"id":"x","list":"todo","text":"check IIS","order":1}]}`))
	if err != nil || len(v.([]CaseChecklistItem)) != 1 {
		t.Fatal(err, v)
	}
}

// Independent review: URL logins and hidden characters cannot carry a secret out, lines do not run together, and a big case is cut, not refused.
func TestCaseSectionsTypedTextIsScrubbedAndBounded(t *testing.T) {
	got := csTyped("mongodb://admin:Sup3rPw@db/x\nAuthorization: Bearer eyJabc.def.ghi\npass\u200bword=hunter2")
	for _, secret := range []string{"Sup3rPw", "eyJabc", "hunter2"} {
		if strings.Contains(got, secret) {
			t.Fatalf("%q kept in %q", secret, got)
		}
	}
	if s := csTyped("IIS recycled\nnot the cause"); s != "IIS recycled not the cause" {
		t.Fatalf("lines joined badly: %q", s)
	}
	in := make([]csTheoryIn, csMaxTheories)
	for i := range in {
		in[i].Text = strings.Repeat("क", 600)
	}
	out, cut := csTheories(in)
	b, _ := json.Marshal(out)
	if !cut || len(b) > csMaxTypedSection+1000 {
		t.Fatalf("cut=%v bytes=%d", cut, len(b))
	}
}
