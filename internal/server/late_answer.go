package server

import (
	"net/http"
	"time"
)

// lateAnswer is the writer of a route whose read ends by silence, not by a total time (stall.With). The server's write timeout counts
// from the request, so an answer that took longer than that to read could not be sent; the time to send starts here when the answer does.
type lateAnswer struct{ http.ResponseWriter }

func (l lateAnswer) WriteHeader(status int) {
	_ = http.NewResponseController(l.ResponseWriter).SetWriteDeadline(time.Now().Add(importWriteWindow)) // a test recorder has none
	l.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the connection.
func (l lateAnswer) Unwrap() http.ResponseWriter { return l.ResponseWriter }
