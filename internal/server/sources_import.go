package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/sourcelinks"
	"api-audit-explorer/internal/sourcelist"
)

// POST /api/sources/import-list (R6, bulk source onboarding): the server side of "unravis sources import-list".
//
// It SAVES audit sources as links to connections that are already saved, and opens nothing. The link store is the same one the single
// add writes after it opens a source (saveLink), so the next start-up or Start tracing opens the links in rounds, oldest first, with the
// 8-source cap of the single add. The request carries names only (sourcelist.Entry); unknown fields, a password among them, make
// decodeJSON refuse the whole request. No saved password is read, no connection is made, and nothing from a request entry is logged
// (only counts) or put in an error.

// Statuses of one entry. The CLI prints them as they are.
const (
	importValid        = "valid"              // dry run: would be saved
	importSaved        = "saved"              // saved now
	importAlready      = "already-saved"      // same name and same collection are already saved
	importNameTaken    = "name-taken"         // the name or the collection belongs to another source
	importInvalid      = "invalid"            // the entry itself is wrong
	importUnknownConn  = "unknown-connection" // no (or more than one) saved connection with that name or id
	importNoCreds      = "no-credentials"     // the saved connection keeps no password, so it could not be reopened by itself
	importCapacity     = "capacity"           // the saved source list is full
	importFailed       = "failed"             // the link could not be written
	maxImportListBytes = 16 << 20
)

type importListEntry struct {
	Pos int `json:"pos"`
	sourcelist.Entry
}

type importListRequest struct {
	Apply   bool              `json:"apply"`
	Entries []importListEntry `json:"entries"`
}

type importListResult struct {
	Pos        int    `json:"pos"`
	Name       string `json:"name,omitempty"`
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
	Connection string `json:"connection,omitempty"` // the saved connection's own label, only once the reference matched one
	Database   string `json:"database,omitempty"`
	Collection string `json:"collection,omitempty"`
}

type importListAnswer struct {
	Applied  bool               `json:"applied"`
	Results  []importListResult `json:"results"`
	Links    int                `json:"links"`    // saved source links now (after an apply) or as they would be (dry run)
	MaxLinks int                `json:"maxLinks"` // the most links kept
	MaxOpen  int                `json:"maxOpen"`  // the most sources open at once; the rest stay saved
}

func (h *handler) importSourceList(w http.ResponseWriter, r *http.Request) {
	var in importListRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if h.demo || h.history == nil || h.links == nil {
		writeError(w, http.StatusServiceUnavailable, "Saved sources are not available in this app. Nothing was changed.")
		return
	}
	if len(in.Entries) == 0 || len(in.Entries) > sourcelist.MaxEntries {
		writeError(w, http.StatusBadRequest, "The request needs between 1 and 100 entries.")
		return
	}
	if in.Apply && !h.adds.allow() {
		writeError(w, http.StatusTooManyRequests, "Too many sources added in the last minute. Wait a minute, then import again.")
		return
	}
	// One import at a time, so two lists cannot both count the same free room. A source added in the app at the same moment can still
	// take the last place; the link store then drops its oldest link, exactly as it does for a single add.
	h.importMu.Lock()
	defer h.importMu.Unlock()

	saved, err := h.history.List()
	if err != nil {
		if errors.Is(err, history.ErrCorrupt) {
			writeError(w, http.StatusServiceUnavailable, "The saved connections file cannot be read. Nothing was changed.")
			return
		}
		if errors.Is(err, history.ErrNewer) {
			writeError(w, http.StatusServiceUnavailable, savedFileNewerText)
			return
		}
		if writeKeeperError(w, err) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "Saved connections could not be read. Nothing was changed.")
		return
	}
	links, err := h.links.List()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Saved sources could not be read. Nothing was changed.")
		return
	}

	rows := make([]sourcelist.Row, len(in.Entries))
	for i, e := range in.Entries {
		rows[i] = sourcelist.Row{Pos: e.Pos, Entry: e.Entry}
	}
	sourcelist.Check(rows)

	open := h.openSourceNames(r.Context())
	answer := importListAnswer{Applied: in.Apply, Results: make([]importListResult, 0, len(rows)), MaxLinks: sourcelinks.MaxLinks, MaxOpen: audit.MaxSources}
	counts := map[string]int{}
	seen := map[string]bool{} // targets already planned in this request, by resolved connection
	for _, row := range rows {
		res := importListResult{Pos: row.Pos, Name: row.Entry.Name}
		if row.Problem != "" {
			res.Status, res.Message = importInvalid, row.Problem
			counts[res.Status]++
			answer.Results = append(answer.Results, res)
			continue
		}
		res.Status, res.Message, links = h.planImport(&res, row.Entry, saved, links, open, seen, in.Apply)
		counts[res.Status]++
		answer.Results = append(answer.Results, res)
	}
	answer.Links = len(links)
	h.event(r, "source_list_imported", "apply", in.Apply, "entries", len(rows), "saved", counts[importSaved], "valid", counts[importValid],
		"already", counts[importAlready], "refused", len(rows)-counts[importSaved]-counts[importValid]-counts[importAlready])
	writeJSON(w, http.StatusOK, answer, maxImportListBytes)
}

// openSourceNames lists the ids of the sources open now. A read that fails finds none: the link check below still refuses a name that
// another saved link holds, and the repository refuses an open or removed name when the link is opened.
func (h *handler) openSourceNames(ctx context.Context) map[string]bool {
	names := map[string]bool{}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if sources, err := h.repo.Sources(ctx); err == nil {
		for _, s := range sources {
			names[s.ID] = true
		}
	}
	return names
}

// planImport decides one valid entry and, when apply is set, saves its link. It returns the status, the message and the link list as it
// is afterwards (as it would be, for a dry run), so the next entry sees this one.
func (h *handler) planImport(res *importListResult, e sourcelist.Entry, saved []history.Recent, links []sourcelinks.Link, open map[string]bool, seen map[string]bool, apply bool) (string, string, []sourcelinks.Link) {
	conn, status, msg := matchSavedConnection(saved, e.Connection)
	if status != "" {
		return status, msg, links
	}
	res.Connection, res.Database, res.Collection = conn.Label, e.Database, e.Collection
	label := e.Label
	if label == "" {
		label = e.Name
	}
	link := sourcelinks.Link{SavedConnectionID: conn.ID, Database: e.Database, Collection: e.Collection, Label: label, ConnectionLabel: conn.Label, SourceID: e.Name}
	key := linkKey(link)
	if seen[key] {
		return importInvalid, sourcelist.ProblemDupTarget, links
	}
	seen[key] = true

	prior := -1
	for i, l := range links {
		if linkKey(l) == key {
			prior = i
			break
		}
	}
	if prior >= 0 && links[prior].SourceID == e.Name {
		return importAlready, "This collection is already saved under this name.", links
	}
	if prior >= 0 && links[prior].SourceID != "" {
		return importNameTaken, "This collection is already saved under another name. Remove that source in the app first.", links
	}
	if holder, held := h.otherLinkHoldingName(e.Name, link); held {
		return importNameTaken, "The name is already saved for " + describeLink(holder) + ". Choose a different name.", links
	}
	if open[e.Name] {
		return importNameTaken, "A source with this name is open now. Choose a different name, or remove that source in the app first.", links
	}
	if !conn.HasCredentials {
		return importNoCreds, "This saved connection keeps no password, so Unravis could not reopen the source by itself. Save its password in the app first.", links
	}
	if prior < 0 && len(links) >= sourcelinks.MaxLinks {
		return importCapacity, "The saved source list is full (" + strconv.Itoa(sourcelinks.MaxLinks) + "). Remove sources in the app, then import again.", links
	}
	if !apply {
		return importValid, "Would be saved.", withLink(links, prior, link)
	}
	if err := h.links.AddNoEvict(link); err != nil {
		if errors.Is(err, sourcelinks.ErrFull) {
			return importCapacity, "The saved source list is full (" + strconv.Itoa(sourcelinks.MaxLinks) + "). Remove sources in the app, then import again.", links
		}
		return importFailed, "The source could not be saved. The saved list was left unchanged.", links
	}
	return importSaved, "Saved. It opens the next time Unravis starts or tracing starts.", withLink(links, prior, link)
}

// withLink returns links with link added at the end, replacing the earlier link of the same source (index prior, or -1 for none).
func withLink(links []sourcelinks.Link, prior int, link sourcelinks.Link) []sourcelinks.Link {
	out := make([]sourcelinks.Link, 0, len(links)+1)
	for i, l := range links {
		if i != prior {
			out = append(out, l)
		}
	}
	return append(out, link)
}

// matchSavedConnection finds the saved connection a list entry names: its id, or its label. A label that two connections share is not
// guessed. A reference that matches nothing is never echoed, so a mistyped secret cannot reach the answer through it.
func matchSavedConnection(saved []history.Recent, ref string) (history.Recent, string, string) {
	for _, c := range saved {
		if c.ID == ref {
			return c, "", ""
		}
	}
	var found []history.Recent
	for _, c := range saved {
		if strings.EqualFold(strings.TrimSpace(c.Label), ref) {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 1:
		return found[0], "", ""
	case 0:
		return history.Recent{}, importUnknownConn, "No saved connection has that name or id. Save the connection in Unravis first."
	}
	return history.Recent{}, importUnknownConn, "More than one saved connection has that name. Rename one in Unravis so the list can name it."
}
