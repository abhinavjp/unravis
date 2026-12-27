package blackbox

import (
	"bytes"
	"encoding/json"

	"api-audit-explorer/internal/bbsql"
)

// The second line of a reading (BL-1591, bbsql/more.go): the same kind and time as the line before it, with "v":2. It is not a reading of
// its own: it only fills SQLSample.More of the line before, so nothing that counts lines, samples, rows or points sees it.

// SQLMore holds the figures of a second line. Only the field of the sample's own kind is set; nil means the recording does not hold them.
type SQLMore struct {
	Requests *bbsql.RequestsMore `json:",omitempty"`
	Waits    *bbsql.WaitsMore    `json:",omitempty"`
	Grants   *bbsql.GrantsMore   `json:",omitempty"`
	Conns    *bbsql.ConnsMore    `json:",omitempty"`
	Trans    *bbsql.TransMore    `json:",omitempty"`
	Clerks   []bbsql.MemClerk    `json:",omitempty"`
	Perf     []bbsql.PerfCounter `json:",omitempty"`
}

// sqlMoreDecoders has one strict decoder per kind that can have a second line.
var sqlMoreDecoders = map[string]func(rows []byte, m *SQLMore) bool{
	"requests": func(rows []byte, m *SQLMore) bool {
		return decodeObjectKind(rows, &m.Requests, bbsql.ValidRequestsMore)
	},
	"waits": func(rows []byte, m *SQLMore) bool {
		var in struct {
			Watched json.RawMessage `json:"watched"`
		}
		if json.Unmarshal(rows, &in) != nil || (in.Watched != nil && !hasExactKeys[bbsql.Waits](in.Watched, true)) {
			return false
		}
		return decodeObjectKind(rows, &m.Waits, bbsql.ValidWaitsMore)
	},
	"grants": func(rows []byte, m *SQLMore) bool { return decodeObjectKind(rows, &m.Grants, nil) },
	"conns":  func(rows []byte, m *SQLMore) bool { return decodeObjectKind(rows, &m.Conns, nil) },
	"trans":  func(rows []byte, m *SQLMore) bool { return decodeObjectKind(rows, &m.Trans, nil) },
	"memclerks": func(rows []byte, m *SQLMore) bool {
		return decodeArrayKind(rows, bbsql.CapMoreClerks, &m.Clerks, bbsql.ValidMoreClerk)
	},
	"perfctr": func(rows []byte, m *SQLMore) bool {
		return decodeArrayKind(rows, bbsql.CapMorePerf, &m.Perf, bbsql.ValidMorePerf)
	},
}

// decodeSQLMore reads a line of version 2. A kind with no second line in this version comes from a newer recorder.
func decodeSQLMore(b []byte) (SQLSample, sqlLineResult) {
	var head struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(b, &head) != nil {
		return SQLSample{}, sqlLineBad
	}
	dec, known := sqlMoreDecoders[head.Kind]
	if !known {
		return SQLSample{}, sqlLineNewer
	}
	var l sqlLine
	if !strictJSON(b, &l) || l.T.IsZero() {
		return SQLSample{}, sqlLineBad
	}
	s := SQLSample{T: l.T.UTC(), Kind: l.Kind}
	if !dec(bytes.TrimSpace(l.Rows), &s.More) {
		return SQLSample{}, sqlLineBad
	}
	return s, sqlLineMore
}

// addSQLMore puts the figures of a second line on its reading. false: they cannot be of that reading, so the line is damaged.
func addSQLMore(s *SQLSample, more SQLSample) bool {
	m := more.More
	switch {
	case !s.T.Equal(more.T) || s.Kind != more.Kind:
		return false
	case m.Grants != nil && (s.Grants == nil || !m.Grants.Of(*s.Grants)),
		m.Conns != nil && (s.Conns == nil || !m.Conns.Of(*s.Conns)),
		m.Trans != nil && (s.Trans == nil || !m.Trans.Of(*s.Trans)):
		return false
	}
	for i, c := range m.Clerks {
		for _, other := range append(m.Clerks[:i:i], s.MemClerks...) {
			if other.Type == c.Type {
				return false
			}
		}
	}
	s.More = m
	return true
}
