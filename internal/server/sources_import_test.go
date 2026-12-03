package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/sourcelinks"
	"api-audit-explorer/internal/sourcelist"
)

// winok: in-memory fakes only, no files, no sleeps.

// R6 (bulk source onboarding): POST /api/sources/import-list saves links to connections that are already saved, and opens nothing.

const importSentinel = "S3NTINEL-pa55w0rd-value"

type importEnv struct {
	h     *handler
	repo  *reconnRepo
	saved *reconnHistory
	links *reconnLinks
	log   *bytes.Buffer
}

func newImportEnv(t *testing.T, open ...audit.Source) *importEnv {
	t.Helper()
	e := &importEnv{repo: newReconnRepo(open...), log: &bytes.Buffer{}, links: &reconnLinks{}}
	e.saved = &reconnHistory{
		items: []history.Recent{
			savedRecent("saved-1", true),
			{ID: "saved-2", Label: "Norfolk prod", URI: reconnAddress, Username: "reader", AuthSource: "admin", TLSMode: "system", HasCredentials: true},
			{ID: "saved-3", Label: "No password", URI: reconnAddress, Username: "reader", AuthSource: "admin", TLSMode: "system"},
			{ID: "saved-4", Label: "Twin", URI: reconnAddress, HasCredentials: true},
			{ID: "saved-5", Label: "twin", URI: reconnAddress, HasCredentials: true},
		},
		passwords: map[string]string{"saved-1": importSentinel, "saved-2": importSentinel, "saved-4": importSentinel, "saved-5": importSentinel},
	}
	h, ok := New(e.repo, nil, testToken, false, WithHistory(e.saved), WithSourceLinks(e.links), WithLogger(bufLogger(e.log))).(*handler)
	if !ok {
		t.Fatal("New did not return the handler")
	}
	e.h = h
	return e
}

func ent(pos int, name, connection, database, collection string) importListEntry {
	return importListEntry{Pos: pos, Entry: sourcelist.Entry{Name: name, Connection: connection, Database: database, Collection: collection}}
}

func (e *importEnv) post(t *testing.T, apply bool, entries ...importListEntry) (int, importListAnswer, string) {
	t.Helper()
	body, err := json.Marshal(importListRequest{Apply: apply, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	res := request(e.h, http.MethodPost, "/api/sources/import-list", string(body), true)
	var answer importListAnswer
	if res.Code == http.StatusOK {
		if err := json.Unmarshal(res.Body.Bytes(), &answer); err != nil {
			t.Fatalf("answer: %v: %s", err, res.Body)
		}
	}
	return res.Code, answer, res.Body.String()
}

func statuses(a importListAnswer) []string {
	out := make([]string, len(a.Results))
	for i, r := range a.Results {
		out[i] = r.Status
	}
	return out
}

func equalStrings(a, b []string) bool {
	return slices.Equal(a, b)
}

func TestImportListDryRunChangesNothingAndReadsNoPassword(t *testing.T) {
	e := newImportEnv(t)
	code, a, body := e.post(t, false, ent(1, "norfolk-live", "saved-1", "norfolk", "audit"), ent(2, "suffolk-live", "Norfolk prod", "suffolk", "audit"))
	if code != http.StatusOK || a.Applied || !equalStrings(statuses(a), []string{"valid", "valid"}) {
		t.Fatalf("%d %s", code, body)
	}
	if got, _ := e.links.List(); len(got) != 0 {
		t.Fatalf("a dry run wrote links: %+v", got)
	}
	if e.repo.addCount() != 0 || e.saved.resolved != 0 {
		t.Fatalf("a dry run opened %d sources and read %d passwords", e.repo.addCount(), e.saved.resolved)
	}
	if a.Links != 2 || a.MaxLinks != sourcelinks.MaxLinks || a.MaxOpen != audit.MaxSources {
		t.Fatalf("limits in the answer: %+v", a)
	}
}

func TestImportListApplySavesLinksOpensNothingAndIsIdempotent(t *testing.T) {
	e := newImportEnv(t)
	entries := []importListEntry{ent(1, "norfolk-live", "saved-1", "norfolk", "audit"), ent(2, "suffolk-live", "norfolk PROD", "suffolk", "audit")}
	entries[1].Label = "Suffolk audit"
	code, a, body := e.post(t, true, entries...)
	if code != http.StatusOK || !a.Applied || !equalStrings(statuses(a), []string{"saved", "saved"}) {
		t.Fatalf("%d %s", code, body)
	}
	got, _ := e.links.List()
	if len(got) != 2 || got[0].SourceID != "norfolk-live" || got[0].SavedConnectionID != "saved-1" || got[0].Label != "norfolk-live" ||
		got[1].SavedConnectionID != "saved-2" || got[1].Label != "Suffolk audit" || got[1].ConnectionLabel != "Norfolk prod" {
		t.Fatalf("links = %+v", got)
	}
	if e.repo.addCount() != 0 || e.saved.resolved != 0 {
		t.Fatalf("the import opened %d sources and read %d passwords: it must open nothing", e.repo.addCount(), e.saved.resolved)
	}

	// The same list again is "already saved", not an error, and changes nothing.
	_, again, _ := e.post(t, true, entries...)
	if !equalStrings(statuses(again), []string{"already-saved", "already-saved"}) {
		t.Fatalf("second run = %v", statuses(again))
	}
	if after, _ := e.links.List(); len(after) != 2 {
		t.Fatalf("links after the second run: %+v", after)
	}

	// A fresh start opens what the import saved, under the chosen names, through the ordinary reconnect pass.
	repo2 := newReconnRepo()
	h2 := reconnectHandler(t, repo2, e.saved, e.links)
	if failed := h2.reconnectSaved(context.Background(), time.Second, nil); len(failed) != 0 {
		t.Fatalf("reconnect failed: %+v", failed)
	}
	if len(repo2.adds) != 2 || repo2.adds[0].ID != "norfolk-live" || repo2.adds[1].ID != "suffolk-live" {
		t.Fatalf("reconnect opened %+v", repo2.adds)
	}
}

func TestImportListReportsEveryKindOfProblemAndKeepsGoing(t *testing.T) {
	existing := namedLink("saved-1", "taken-db", "held-name")
	e := newImportEnv(t, audit.Source{ID: "open-name", Database: "x", Collection: "y"})
	e.links.links = []sourcelinks.Link{existing, namedLink("saved-1", "renamed-db", "first-name")}
	code, a, body := e.post(t, true,
		ent(1, "good-one", "saved-1", "norfolk", "audit"),       // saved
		ent(2, "bad-conn", importSentinel+"-typo", "d", "c"),    // unknown connection
		ent(3, "no-pass", "No password", "d", "c"),              // no credentials
		ent(4, "held-name", "saved-1", "other-db", "audit"),     // name held by another link
		ent(5, "second-name", "saved-1", "renamed-db", "audit"), // same collection saved under another name
		ent(6, "open-name", "saved-1", "d2", "c2"),              // name of an open source
		ent(7, "Not Valid", "saved-1", "d", "c"),                // invalid name
		ent(8, "twin-one", "twin", "d", "c"),                    // ambiguous label
		ent(9, "good-two", "saved-2", "norfolk", "audit"),       // saved (another connection, same db and collection)
		ent(10, "import-list", "saved-1", "d", "c"),             // reserved name
		ent(11, "dup-target", "saved-1", "norfolk", "audit"),    // same target as entry 1
	)
	want := []string{"saved", "unknown-connection", "no-credentials", "name-taken", "name-taken", "name-taken", "invalid", "unknown-connection", "saved", "invalid", "invalid"}
	if code != http.StatusOK || !equalStrings(statuses(a), want) {
		t.Fatalf("%d statuses = %v\n%s", code, statuses(a), body)
	}
	if strings.Contains(body, importSentinel) {
		t.Fatalf("a mistyped connection reference reached the answer: %s", body)
	}
	if a.Results[1].Connection != "" || a.Results[1].Name != "bad-conn" || a.Results[6].Name != "" {
		t.Fatalf("echo rules broken: %+v / %+v", a.Results[1], a.Results[6])
	}
	got, _ := e.links.List()
	if len(got) != 4 { // the two that were there, plus good-one and good-two
		t.Fatalf("links = %+v", got)
	}
}

func TestImportListNamesAnExistingUnnamedLinkWithoutDuplicatingIt(t *testing.T) {
	e := newImportEnv(t)
	unnamed := linkTo("saved-1", "norfolk")
	e.links.links = []sourcelinks.Link{unnamed}
	_, a, body := e.post(t, true, ent(1, "norfolk-live", "saved-1", "norfolk", "audit"))
	got, _ := e.links.List()
	if !equalStrings(statuses(a), []string{"saved"}) || len(got) != 1 || got[0].SourceID != "norfolk-live" {
		t.Fatalf("%s %+v", body, got)
	}
}

func TestImportListStopsAtTheLinkLimitWithoutEvicting(t *testing.T) {
	e := newImportEnv(t)
	for i := 0; i < sourcelinks.MaxLinks-1; i++ {
		e.links.links = append(e.links.links, namedLink("saved-1", "db"+strconv.Itoa(i), "kept-"+strconv.Itoa(1000+i)))
	}
	oldest := e.links.links[0]
	code, a, body := e.post(t, true, ent(1, "new-one", "saved-1", "fresh", "audit"), ent(2, "new-two", "saved-1", "fresher", "audit"), ent(3, "new-one", "saved-1", "fresh", "audit"))
	if code != http.StatusOK || !equalStrings(statuses(a), []string{"saved", "capacity", "invalid"}) {
		t.Fatalf("%d %v %s", code, statuses(a), body)
	}
	if !strings.Contains(a.Results[1].Message, "full") || !strings.Contains(a.Results[1].Message, strconv.Itoa(sourcelinks.MaxLinks)) {
		t.Fatalf("the capacity message is not plain: %q", a.Results[1].Message)
	}
	got, _ := e.links.List()
	if len(got) != sourcelinks.MaxLinks || got[0] != oldest {
		t.Fatalf("%d links, oldest kept = %v", len(got), got[0] == oldest)
	}
	// An entry that is already saved is still reported as saved when the list is full.
	_, a, _ = e.post(t, true, ent(1, "new-one", "saved-1", "fresh", "audit"), ent(2, "new-two", "saved-1", "fresher", "audit"))
	if !equalStrings(statuses(a), []string{"already-saved", "capacity"}) {
		t.Fatalf("full list: %v", statuses(a))
	}
}

// A single add that lands between the import's count and its write must not make the import evict an older link: the write itself
// refuses when the list is full, and the entry is reported as capacity.
func TestImportListNeverEvictsWhenAnotherAddFillsTheListFirst(t *testing.T) {
	e := newImportEnv(t)
	for i := 0; i < sourcelinks.MaxLinks-1; i++ {
		e.links.links = append(e.links.links, namedLink("saved-1", "db"+strconv.Itoa(i), "kept-"+strconv.Itoa(1000+i)))
	}
	oldest := e.links.links[0]
	e.links.beforeNoEvict = func() {
		e.links.links = append(e.links.links, namedLink("saved-1", "racer", "racer-source"))
	}
	code, a, body := e.post(t, true, ent(1, "new-one", "saved-1", "fresh", "audit"))
	if code != http.StatusOK || !equalStrings(statuses(a), []string{"capacity"}) {
		t.Fatalf("%d %v %s", code, statuses(a), body)
	}
	got, _ := e.links.List()
	if len(got) != sourcelinks.MaxLinks || got[0] != oldest {
		t.Fatalf("%d links, oldest kept = %v", len(got), got[0] == oldest)
	}
}

// A database or a label that carries an address with a password is an entry-level problem on the server path too (a direct post skips
// the command line's checks), and the value is never echoed or logged.
func TestImportListRefusesAnAddressInDatabaseOrLabelWithoutEchoingIt(t *testing.T) {
	e := newImportEnv(t)
	address := "mongodb://u:" + importSentinel + "@h"
	bad := ent(1, "norfolk-live", "saved-1", address, "audit")
	badLabel := ent(2, "suffolk-live", "saved-1", "suffolk", "audit")
	badLabel.Label = "x://u:" + importSentinel + "@h"
	code, a, body := e.post(t, true, bad, badLabel)
	if code != http.StatusOK || !equalStrings(statuses(a), []string{"invalid", "invalid"}) {
		t.Fatalf("%d %v %s", code, statuses(a), body)
	}
	if strings.Contains(body, importSentinel) || strings.Contains(e.log.String(), importSentinel) {
		t.Fatalf("the secret reached the answer or the log: %s", body)
	}
	if got, _ := e.links.List(); len(got) != 0 {
		t.Fatalf("a refused entry wrote links: %+v", got)
	}
}

// A name that fails the source-name rule is blanked in the answer (a direct post skips the command line's checks) and never logged.
func TestImportListNeverEchoesAnInvalidName(t *testing.T) {
	e := newImportEnv(t)
	bad := "mongodb://reader:" + importSentinel + "@h"
	code, a, body := e.post(t, true, ent(1, bad, "saved-1", "norfolk", "audit"), ent(2, "norfolk-live", "saved-1", "norfolk", "audit"))
	if code != http.StatusOK || !equalStrings(statuses(a), []string{"invalid", "saved"}) {
		t.Fatalf("%d %v %s", code, statuses(a), body)
	}
	if a.Results[0].Name != "" || strings.Contains(body, importSentinel) || strings.Contains(e.log.String(), importSentinel) {
		t.Fatalf("the invalid name was echoed or logged: %q %s", a.Results[0].Name, body)
	}
}

func TestImportListRefusesAPasswordFieldAndNeverEchoesOrLogsASecret(t *testing.T) {
	e := newImportEnv(t)
	for _, field := range []string{"password", "uri", "connectionString", "token", "secret"} {
		body := `{"apply":true,"entries":[{"pos":1,"name":"norfolk-live","connection":"saved-1","database":"d","collection":"c","` + field + `":"` + importSentinel + `"}]}`
		res := request(e.h, http.MethodPost, "/api/sources/import-list", body, true)
		if res.Code != http.StatusBadRequest || strings.Contains(res.Body.String(), importSentinel) {
			t.Fatalf("%s: %d %s", field, res.Code, res.Body)
		}
	}
	if got, _ := e.links.List(); len(got) != 0 {
		t.Fatalf("a refused request wrote links: %+v", got)
	}

	// Secret-looking values in allowed fields: nothing is echoed, logged or saved from a value that failed.
	entries := []importListEntry{
		ent(1, "norfolk-live", "mongodb://user:"+importSentinel+"@host/db", "d", "c"),
		ent(2, "norfolk-two", "user:"+importSentinel+"@host", "d", "c"),
		ent(3, "norfolk-three", importSentinel, "d", "c"),
		ent(4, "norfolk-four", "saved-1", "d", importSentinel+"/x"),
	}
	code, a, body := e.post(t, true, entries...)
	if code != http.StatusOK || !equalStrings(statuses(a), []string{"invalid", "invalid", "unknown-connection", "invalid"}) {
		t.Fatalf("%d %v %s", code, statuses(a), body)
	}
	for name, text := range map[string]string{"answer": body, "log": e.log.String()} {
		if strings.Contains(text, importSentinel) {
			t.Fatalf("the secret reached the %s: %s", name, text)
		}
	}
	// The saved password was never read, so it cannot have travelled anywhere.
	if e.saved.resolved != 0 {
		t.Fatalf("the importer read %d saved passwords", e.saved.resolved)
	}
	if !strings.Contains(e.log.String(), "source_list_imported") {
		t.Fatalf("the import left no counted log line: %s", e.log)
	}
	for _, leak := range []string{"norfolk-live", "saved-1", "norfolk-two"} {
		if strings.Contains(e.log.String(), leak) {
			t.Fatalf("the log names %q: it must hold counts only", leak)
		}
	}
}

func TestImportListNeedsSavedConnectionsAndLinksAndASensibleRequest(t *testing.T) {
	h, ok := New(newReconnRepo(), nil, testToken, false).(*handler)
	if !ok {
		t.Fatal("handler")
	}
	good := `{"apply":false,"entries":[{"pos":1,"name":"norfolk-live","connection":"c","database":"d","collection":"x"}]}`
	if res := request(h, http.MethodPost, "/api/sources/import-list", good, true); res.Code != http.StatusServiceUnavailable {
		t.Fatalf("no stores: %d %s", res.Code, res.Body)
	}
	if res := request(h, http.MethodPost, "/api/sources/import-list", good, false); res.Code != http.StatusUnauthorized && res.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", res.Code)
	}
	if res := request(h, http.MethodGet, "/api/sources/import-list", "", true); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", res.Code)
	}
	e := newImportEnv(t)
	if res := request(e.h, http.MethodPost, "/api/sources/import-list", `{"apply":false,"entries":[]}`, true); res.Code != http.StatusBadRequest {
		t.Fatalf("no entries: %d", res.Code)
	}
	many := make([]importListEntry, sourcelist.MaxEntries+1)
	for i := range many {
		many[i] = ent(i+1, "name-"+strconv.Itoa(100+i), "saved-1", "d", "c"+strconv.Itoa(i))
	}
	if code, _, _ := e.post(t, false, many...); code != http.StatusBadRequest {
		t.Fatalf("101 entries: %d", code)
	}
}

func TestImportListDemoIsRefused(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	res := request(h, http.MethodPost, "/api/sources/import-list", `{"apply":true,"entries":[{"pos":1,"name":"norfolk-live","connection":"c","database":"d","collection":"x"}]}`, true)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("demo: %d %s", res.Code, res.Body)
	}
}
