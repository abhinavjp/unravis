package server

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"api-audit-explorer/internal/redisconn"
)

// savedRedis keeps the Redis details typed in the create wizard or the Blackbox check. Resolve hands the stored password to the server side
// only; it is never sent to the browser (the list says only hasPassword). A Redis list never holds SQL Server or MongoDB links, and those
// lists never hold Redis ones: each kind has its own store and its own routes.
type savedRedis interface {
	List() ([]redisconn.Recent, error)
	Resolve(string) (redisconn.Input, error)
	Save(redisconn.Input) (redisconn.Recent, error)
	Delete(string) error
}

const redisUnavailable = "Saved Redis connections are unavailable on this platform."

func (h *handler) listRedisConnections(w http.ResponseWriter) {
	if h.redisConns == nil {
		writeError(w, http.StatusServiceUnavailable, redisUnavailable)
		return
	}
	items, err := h.redisConns.List()
	if err != nil {
		if writeKeeperError(w, err) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "Saved Redis connections could not be read. The saved file was left unchanged.")
		return
	}
	if items == nil {
		items = []redisconn.Recent{}
	}
	writeJSON(w, http.StatusOK, items, maxResponseBytes)
}

func (h *handler) saveRedisConnection(w http.ResponseWriter, r *http.Request) {
	if h.redisConns == nil {
		writeError(w, http.StatusServiceUnavailable, redisUnavailable)
		return
	}
	var input redisconn.Input
	if !decodeJSON(w, r, &input) {
		return
	}
	item, err := h.redisConns.Save(input)
	if err != nil {
		if errors.Is(err, redisconn.ErrInvalid) {
			writeError(w, http.StatusBadRequest, "Redis connection details are invalid. Check the server name and port. The password is optional, but it cannot contain control characters.")
			return
		}
		if errors.Is(err, redisconn.ErrFull) {
			writeError(w, http.StatusConflict, "You already have 20 saved Redis connections. Remove one first, then save this one. Nothing was removed for you.")
			return
		}
		if writeKeeperError(w, err) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "The Redis connection could not be saved. The existing file was left unchanged.")
		return
	}
	h.event(r, "source_saved", "kind", "redis")
	writeJSON(w, http.StatusOK, item, maxResponseBytes)
}

func (h *handler) deleteRedisConnection(w http.ResponseWriter, id string) {
	decoded, err := url.PathUnescape(id)
	if err != nil || decoded == "" || strings.Contains(decoded, "/") {
		writeError(w, http.StatusBadRequest, "Invalid saved connection identifier.")
		return
	}
	if h.redisConns == nil {
		writeError(w, http.StatusServiceUnavailable, redisUnavailable)
		return
	}
	if err := h.redisConns.Delete(decoded); err != nil {
		if errors.Is(err, redisconn.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Saved connection was not found.")
			return
		}
		if writeKeeperError(w, err) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "The saved connection could not be removed.")
		return
	}
	h.logEvent("connection_forgotten", "kind", "redis")
	w.WriteHeader(http.StatusNoContent)
}
