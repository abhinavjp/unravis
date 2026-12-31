package server

import (
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/history"
)

type failingDelete struct {
	*failingAside
	err error
}

func (f failingDelete) Delete(string) error { return f.err }

// BL-744 (c): a removal that fails because of the file says why, with the same code and words as the list does.
func TestDeleteSavedConnectionKeepsTheReason(t *testing.T) {
	for _, c := range []struct {
		err        error
		code, word string
	}{
		{history.ErrNewer, savedFileNewerCode, "newer Unravis"},
		{history.ErrCorrupt, savedFileDamagedCode, "cannot be read"},
	} {
		h := New(&fakeRepository{}, nil, testToken, false, WithHistory(failingDelete{&failingAside{}, c.err}))
		res := request(h, http.MethodDelete, "/api/connections/recent/abc", "", true)
		if res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), `"code":"`+c.code+`"`) || !strings.Contains(res.Body.String(), c.word) {
			t.Fatalf("%v: %d %s", c.err, res.Code, res.Body)
		}
	}
}

// BL-744 (e): the unreadable-file words say how to get the old file back.
func TestDamagedSavedFileWordsSayHowToRestore(t *testing.T) {
	for _, shared := range []bool{false, true} {
		text := savedFileDamagedText("X", shared)
		if !strings.Contains(text, "rename it back to connections.dat") {
			t.Fatalf("shared=%v: %s", shared, text)
		}
	}
}
