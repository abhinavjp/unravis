package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/sourcelinks"
)

// BL-892: a source name is saved on one link only. These tests use two saved sources in one links file.

func namedLink(id, database, name string) sourcelinks.Link {
	l := linkTo(id, database)
	l.SourceID = name
	return l
}

func twoLinkEnv(t *testing.T, links *reconnLinks) (*handler, *reconnRepo) {
	t.Helper()
	repo := newReconnRepo()
	saved := &reconnHistory{items: []history.Recent{savedRecent("saved-1", true)}, passwords: map[string]string{"saved-1": "stored-secret"}}
	return reconnectHandler(t, repo, saved, links), repo
}

func namedAdd(name, database string) audit.SourceInput {
	return audit.SourceInput{ID: name, Label: database + " audit", ConnectionLabel: "Sandbox", URI: reconnAddress, Username: "reader", AuthSource: "admin", TLSMode: "system", SavedConnectionID: "saved-1", Database: database, Collection: "audit"}
}

// A name saved on source A's link is refused for source B, even though A is not open now (nothing in the repository knows it), and the
// answer says which saved source holds it. Nothing is opened for B.
func TestBL892NameSavedForOneSourceIsRefusedForAnother(t *testing.T) {
	links := &reconnLinks{links: []sourcelinks.Link{namedLink("saved-1", "norfolk", "norfolk-live")}}
	h, repo := twoLinkEnv(t, links)

	res := request(h, http.MethodPost, "/api/sources", addSourceBody(t, namedAdd("norfolk-live", "suffolk")), true)
	body := res.Body.String()
	if res.Code != http.StatusConflict || !strings.Contains(body, `"code":"source-name-taken"`) {
		t.Fatalf("a name saved for another source = %d %s", res.Code, body)
	}
	if !strings.Contains(body, "norfolk-live") || !strings.Contains(body, "Sandbox (norfolk / audit)") {
		t.Fatalf("the answer does not say which saved source holds the name: %s", body)
	}
	if repo.addCount() != 0 {
		t.Fatalf("a source was opened for the refused name (%d adds): it would leave the name reserved for the wrong source", repo.addCount())
	}

	// The same source may still be opened under its own name, and then it keeps the name on its link.
	if res := request(h, http.MethodPost, "/api/sources", addSourceBody(t, namedAdd("norfolk-live", "norfolk")), true); res.Code != http.StatusCreated {
		t.Fatalf("the name's own source was refused: %d %s", res.Code, res.Body)
	}
	if got, _ := links.List(); len(got) != 1 || got[0].SourceID != "norfolk-live" || got[0].Database != "norfolk" {
		t.Fatalf("links = %+v", got)
	}
	// After a restart the link reopens it under its name.
	h2, repo2 := twoLinkEnv(t, links)
	if failed := h2.reconnectSaved(context.Background(), time.Second, nil); len(failed) != 0 {
		t.Fatalf("reconnect failed: %+v", failed)
	}
	if len(repo2.adds) != 1 || repo2.adds[0].ID != "norfolk-live" {
		t.Fatalf("the name did not come back: %+v", repo2.adds)
	}
}

// Two links that already hold one name (saved before this rule): the older keeps it, the newer is not opened under it and is told
// plainly why, with the next step. Connecting the newer one by hand gives it a link without the name.
func TestBL892TwoLinksWithOneNameOnlyTheOlderKeepsIt(t *testing.T) {
	links := &reconnLinks{links: []sourcelinks.Link{namedLink("saved-1", "norfolk", "norfolk-live"), namedLink("saved-1", "suffolk", "norfolk-live")}}
	h, repo := twoLinkEnv(t, links)

	failed := h.reconnectSaved(context.Background(), time.Second, nil)
	if len(repo.adds) != 1 || repo.adds[0].Database != "norfolk" || repo.adds[0].ID != "norfolk-live" {
		t.Fatalf("the older link should be opened under the name and the newer not at all: %+v", repo.adds)
	}
	if len(failed) != 1 || failed[0].Name != "suffolk" || failed[0].Action != actionConnect {
		t.Fatalf("failures = %+v", failed)
	}
	for _, want := range []string{"norfolk-live", "Sandbox (norfolk / audit)", "by hand"} {
		if !strings.Contains(failed[0].Reason, want) {
			t.Errorf("the reason %q does not say %q", failed[0].Reason, want)
		}
	}
	if strings.Contains(failed[0].Reason, "reached") {
		t.Errorf("the reason reads as an unreachable database: %q", failed[0].Reason)
	}
	sentence, _ := reconnectFailedReason(failed, []string{"suffolk"})
	if !strings.HasPrefix(sentence, "Could not reconnect suffolk: its saved name norfolk-live is also saved for Sandbox (norfolk / audit)") || !strings.HasSuffix(sentence, "Press Connect and enter the password.") {
		t.Errorf("sentence = %q", sentence)
	}

	// Removing the newer source (if it were open) must not take the name from the older one: the name was never reserved for it. And
	// connecting it by hand, with no name typed, must not carry the name over from its old link.
	hand := namedAdd("", "suffolk")
	if res := request(h, http.MethodPost, "/api/sources", addSourceBody(t, hand), true); res.Code != http.StatusCreated {
		t.Fatalf("connect by hand = %d %s", res.Code, res.Body)
	}
	got, _ := links.List()
	names := map[string]string{}
	for _, l := range got {
		names[l.Database] = l.SourceID
	}
	if len(got) != 2 || names["norfolk"] != "norfolk-live" || names["suffolk"] != "" {
		t.Fatalf("the newer link kept or took the name: %+v", got)
	}
}

// Two links with one name, asked for by name through the add route, are one source when they are the same saved connection, database
// and collection: re-opening a source under its own saved name is not a clash.
func TestBL892ReopeningASourceUnderItsOwnSavedNameIsNotAClash(t *testing.T) {
	links := &reconnLinks{links: []sourcelinks.Link{namedLink("saved-1", "norfolk", "norfolk-live")}}
	h, _ := twoLinkEnv(t, links)
	if res := request(h, http.MethodPost, "/api/sources", addSourceBody(t, namedAdd("norfolk-live", "norfolk")), true); res.Code != http.StatusCreated {
		t.Fatalf("own name = %d %s", res.Code, res.Body)
	}
}

// A source opened by typed details (no saved connection yet) is checked by its database and collection against the saved names.
func TestBL892TypedSourceIsCheckedAgainstSavedNames(t *testing.T) {
	links := &reconnLinks{links: []sourcelinks.Link{namedLink("saved-1", "norfolk", "norfolk-live")}}
	h, repo := twoLinkEnv(t, links)
	typed := audit.SourceInput{ID: "norfolk-live", Label: "Suffolk", URI: reconnAddress, Username: "reader", Password: "typed-secret", AuthSource: "admin", TLSMode: "system", Database: "suffolk", Collection: "audit"}
	res := request(h, http.MethodPost, "/api/sources", addSourceBody(t, typed), true)
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), `"code":"source-name-taken"`) || repo.addCount() != 0 {
		t.Fatalf("typed source with a saved name = %d %s (%d adds)", res.Code, res.Body, repo.addCount())
	}
	if strings.Contains(res.Body.String(), "typed-secret") {
		t.Fatalf("the answer carries the password: %s", res.Body)
	}
}

// A repository that ignores the chosen name does not leave a source behind that cannot be found under it.
func TestBL892SourceOpenedUnderAnotherNameIsClosedAgain(t *testing.T) {
	links := &reconnLinks{}
	repo := &renamingReconnRepo{reconnRepo: newReconnRepo()}
	saved := &reconnHistory{items: []history.Recent{savedRecent("saved-1", true)}, passwords: map[string]string{"saved-1": "stored-secret"}}
	h := reconnectHandler(t, repo, saved, links)
	res := request(h, http.MethodPost, "/api/sources", addSourceBody(t, namedAdd("norfolk-live", "norfolk")), true)
	if res.Code != http.StatusInternalServerError || !strings.Contains(res.Body.String(), "could not be opened under the name you chose") {
		t.Fatalf("answer = %d %s", res.Code, res.Body)
	}
	if items, _ := repo.Sources(context.Background()); len(items) != 0 {
		t.Fatalf("the source is still open: %+v", items)
	}
	if got, _ := links.List(); len(got) != 0 {
		t.Fatalf("a link was saved for the refused add: %+v", got)
	}
}

// renamingReconnRepo opens every source under a generated id, as a repository that ignored the chosen name would.
type renamingReconnRepo struct{ *reconnRepo }

func (r *renamingReconnRepo) AddSource(ctx context.Context, in audit.SourceInput) (audit.Source, error) {
	in.ID = ""
	return r.reconnRepo.AddSource(ctx, in)
}
