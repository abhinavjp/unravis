// extras_traceflags.go: bb:traceflags, the global trace flags that are switched on (matrix row 59, BL-795). A flag changes how the
// engine behaves for every session, so it is part of the state an investigation has to know about.
//
// There is no view that lists the flags switched on at run time (sys.dm_server_registry has only the startup parameters), so this
// is the one statement in the allowlist that is not a SELECT: DBCC TRACESTATUS(-1), which reads and changes nothing and needs only
// membership of the public role (Microsoft Learn, "DBCC TRACESTATUS (Transact-SQL)"). lintStatement admits it only as this exact
// constant, only under this id. TRACEON and TRACEOFF are not on any list.
//
// Numbers only: the flag number. A flag that is on for one session only is not listed (-1 asks for the global ones).
package bbsql

import (
	"errors"
	"reflect"
	"time"
)

const (
	traceFlagsKind    = "traceflags"
	lintTraceFlagsID  = "bb:traceflags"
	CapTraceFlags     = 64
	maxTraceFlag      = 65535
	traceFlagsOnValue = 1
)

const stmtTraceFlags = setPrefix + `DBCC TRACESTATUS (-1) WITH NO_INFOMSGS /* unravis:bb:traceflags */`

// TraceFlag is one row of DBCC TRACESTATUS(-1).
type TraceFlag struct {
	Flag    int `json:"tfFlag"`
	Status  int `json:"tfStatus"`
	Global  int `json:"tfGlobal"`
	Session int `json:"tfSession"`
}

var errTraceFlagShape = errors.New("bbsql: invalid trace flag row")

// ValidTraceFlag says whether a recorded row is a plausible flag.
func ValidTraceFlag(f TraceFlag) bool {
	return f.Flag >= 1 && f.Flag <= maxTraceFlag && f.Status >= 0 && f.Status <= 1 && f.Global >= 0 && f.Global <= 1 &&
		f.Session >= 0 && f.Session <= 1
}

type traceFlagsSampler struct{}

func (traceFlagsSampler) ID() string              { return lintTraceFlagsID }
func (traceFlagsSampler) Kind() string            { return traceFlagsKind }
func (traceFlagsSampler) Interval() time.Duration { return ExtraEveryHr }

// Decode keeps the flags that are on. An empty list is a reading: no flag is switched on.
func (traceFlagsSampler) Decode(rows []Row) (any, bool, error) {
	all := []TraceFlag{}
	truncated, err := decodeRows(rows, &all, CapTraceFlags)
	if err != nil {
		return nil, false, err
	}
	out := []TraceFlag{}
	for _, f := range all {
		if !ValidTraceFlag(f) {
			return nil, false, errTraceFlagShape
		}
		if f.Status == traceFlagsOnValue && f.Global == traceFlagsOnValue {
			out = append(out, f)
		}
	}
	return out, truncated, nil
}

func init() {
	// completeness: api-only recorded for a SQL service; read back through blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	registerPinnedStatement(lintTraceFlagsID, stmtTraceFlags, CapTraceFlags)
	registerExtraColumns(map[string]string{"TraceFlag": "tfFlag", "Status": "tfStatus", "Global": "tfGlobal", "Session": "tfSession"})
	registerExtraRowSpec(reflect.TypeOf(TraceFlag{}), specAll("tfFlag", "tfStatus", "tfGlobal", "tfSession"))
	// completeness: api-only read back through blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &traceFlagsSampler{} })
}
