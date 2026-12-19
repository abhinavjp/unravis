package server

import (
	"net/http"
	"strings"
)

// sqlThisPCMaxServer is the longest typed SQL server the answer looks at (the form's own limit).
const sqlThisPCMaxServer = 400

// bbSQLThisPCReq is a typed SQL server, as the form holds it.
type bbSQLThisPCReq struct {
	Server string `json:"server"`
}

// bbSQLThisPC handles POST /api/blackbox/this-pc/sql/this-pc: is the typed SQL server this PC? It answers with the one rule the save path uses
// (sqlThisPC, which is bbsql.ThisPCServer: this PC's own name, FQDN, own addresses, a name that resolves only to this PC, localhost), so the page and
// the server never disagree (HOTFIX-TRUST, BL-1208). The answer is one flag: no name, no address, nothing of what was typed. Nothing is logged.
func (h *handler) bbSQLThisPC(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	var req bbSQLThisPCReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Server) > sqlThisPCMaxServer {
		writeError(w, http.StatusBadRequest, "The server name is too long.")
		return
	}
	if !h.bb.thisPCNames.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "Too many tries in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	// A name is only looked at when it has the shape of a SQL server name: anything else is "no" and is never resolved.
	server := strings.TrimSpace(req.Server)
	yes := server != "" && sqlServerShapeOK(server) && sqlThisPC(server)
	writeJSON(w, http.StatusOK, struct {
		ThisPC bool `json:"thisPc"`
	}{yes}, 256)
}

// sqlServerShapeOK is the plain shape of a SQL server name (letters, digits and . - ( ) \ $ , : _ and spaces nowhere): it keeps junk away from the resolver.
func sqlServerShapeOK(s string) bool {
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.ContainsRune(`.-_()\$,:[]`, c):
		default:
			return false
		}
	}
	return true
}
