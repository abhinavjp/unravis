package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/importer"
)

// Review of WO-12: a file of several servers missing from the host list is refused in
// words that say so and how to fix it, not "host not in the host map"; a plain unknown
// host keeps its words.
func TestUnlistedHostsRefusalSaysWhatIsWrong(t *testing.T) {
	h := &handler{}
	res := httptest.NewRecorder()
	h.writeImportError(res, fmt.Errorf("import: %w", importer.ErrUnlistedHosts), nil, casestore.ImportResult{})
	f := failureOf(t, res)
	if res.Code != http.StatusUnprocessableEntity || f.Reason != string(importer.ReasonUnknownHost) || f.Error != importer.UnlistedHostsText {
		t.Fatalf("several unlisted servers = %d %+v", res.Code, f)
	}
	res = httptest.NewRecorder()
	h.writeImportError(res, importer.ErrUnknownHost, nil, casestore.ImportResult{})
	if f := failureOf(t, res); f.Error != importer.ReasonUnknownHost.Text() {
		t.Fatalf("unknown host = %+v", f)
	}
}
