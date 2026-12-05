package clisrv

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/sourcelist"
)

// sources.import (R6, bulk source onboarding): the owner side of "unravis sources import-list".
//
// The command line reads the list file and sends names only. This side refuses a request that carries any field it does not know (so a
// password-like field never reaches the dashboard), checks every entry with the same rules as the command line, and forwards a body it
// builds itself from the known fields. The answer is read into fixed fields and sent back; the text of an error is fixed and never copies
// a request or an answer.

// importPath is the only path InternalPOST runs.
const importPath = "/api/sources/import-list"

// InternalPOST runs one write on the dashboard handler in this process and returns the status and the body (at most MaxResponseBytes).
// It runs exactly one path (importPath) and sends the body as JSON.
type InternalPOST func(ctx context.Context, path string, body []byte) (status int, respBody []byte, err error)

// NewInternalPOST builds an InternalPOST over the dashboard handler. token is the dashboard's own session token, which never leaves this
// process. Only POST of importPath is allowed (TestInternalPOSTAllowlist); every other path is refused before the handler runs.
func NewInternalPOST(h http.Handler, token string) InternalPOST {
	return func(ctx context.Context, path string, body []byte) (status int, respBody []byte, err error) {
		if path != importPath {
			return 0, nil, errNotAllowed
		}
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
		defer func() {
			if p := recover(); p != nil { // a handler that panics must not take the owner down
				status, respBody, err = 0, nil, errHandler
			}
		}()
		req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1"+path, bytes.NewReader(body))
		if rerr != nil {
			return 0, nil, errNotAllowed
		}
		req.Header.Set("X-Audit-Token", token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "unravis-mcp") // an update waits for a command that is running
		req.RemoteAddr = "127.0.0.1:0"
		req.RequestURI = req.URL.RequestURI()
		rec := &capture{header: http.Header{}, status: http.StatusOK}
		h.ServeHTTP(rec, req)
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
		if rec.over {
			return 0, nil, errTooLarge
		}
		return rec.status, rec.body.Bytes(), nil
	}
}

// importEntry is one entry of the request: its place in the file and the names of sourcelist.Entry. No other field is accepted.
type importEntry struct {
	Pos int `json:"pos"`
	sourcelist.Entry
}

type importRequest struct {
	Apply   bool          `json:"apply"`
	Entries []importEntry `json:"entries"`
}

// importResult is one line of the answer. The fields are the dashboard's; a field it adds later does not reach the command line until it
// is named here.
type importResult struct {
	Pos        int    `json:"pos"`
	Name       string `json:"name,omitempty"`
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
	Connection string `json:"connection,omitempty"`
	Database   string `json:"database,omitempty"`
	Collection string `json:"collection,omitempty"`
}

type importAnswer struct {
	Applied  bool           `json:"applied"`
	Results  []importResult `json:"results"`
	Links    int            `json:"links"`
	MaxLinks int            `json:"maxLinks"`
	MaxOpen  int            `json:"maxOpen"`
}

func (s *server) sourcesImport(ctx context.Context, args json.RawMessage) (any, *clicore.Error) {
	var in importRequest
	if e := decodeStrict(args, &in); e != nil {
		return nil, e
	}
	if len(in.Entries) == 0 || len(in.Entries) > sourcelist.MaxEntries {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "The list needs between 1 and 100 entries.", "")
	}
	rows := make([]sourcelist.Row, len(in.Entries))
	for i, e := range in.Entries {
		rows[i] = sourcelist.Row{Pos: e.Pos, Entry: e.Entry}
	}
	sourcelist.Check(rows)
	clean := importRequest{Apply: in.Apply, Entries: make([]importEntry, len(rows))}
	for i, r := range rows {
		// An entry the rules refuse is not sent as it is: the dashboard checks it again and reports it as invalid.
		clean.Entries[i] = importEntry{Pos: r.Pos, Entry: r.Entry}
	}
	body, err := json.Marshal(clean)
	if err != nil {
		return nil, clicore.NewError(clicore.CodeInternal, "The request could not be encoded.", "")
	}
	if s.d.InternalPost == nil {
		return nil, clicore.NewError(clicore.CodeEndpointUnavailable, "Saving sources is not available in this app.", "")
	}
	status, resp, err := s.d.InternalPost(ctx, importPath, body)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return nil, ctxError(ctx)
		case err == errTooLarge:
			return nil, clicore.NewErrorAfterWork(clicore.CodeResultTooLarge, "The result is larger than 16 MiB.", "")
		}
		return nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "Saving the sources failed.", "")
	}
	if status != http.StatusOK {
		return nil, importFailure(status)
	}
	var out importAnswer
	if json.Unmarshal(resp, &out) != nil || out.Results == nil {
		return nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The app gave an answer this command line does not understand.", "")
	}
	return out, nil
}

// importFailure maps a failing answer of the dashboard to fixed text. The body of the answer is never copied.
func importFailure(status int) *clicore.Error {
	switch status {
	case http.StatusServiceUnavailable:
		return clicore.NewErrorAfterWork(clicore.CodeEndpointUnavailable, "Saved sources are not available now. Nothing was changed.", "Unlock Unravis or restart it, then run the import again.")
	case http.StatusTooManyRequests:
		e := clicore.NewErrorAfterWork(clicore.CodeOwnerBusy, "Too many sources were added in the last minute. Nothing was changed.", "Wait a minute, then run the import again.")
		e.Retryable = true
		return e
	case http.StatusBadRequest:
		return clicore.NewErrorAfterWork(clicore.CodeInvalidArgument, "The app refused the list. Nothing was changed.", "")
	}
	return clicore.NewErrorAfterWork(clicore.CodeInternal, "Saving the sources failed.", "")
}
