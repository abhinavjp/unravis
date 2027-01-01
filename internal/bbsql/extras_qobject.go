// extras_qobject.go: bb:qobject, the procedure or function each heavy statement belongs to (BL-1175, owner decision BL-1004 D-1).
//
// Off unless the owner sets sql.objectNames on a Deep recorder (Runner.ObjectNames, from Config.SQLObjectNames): it is registered as
// TierNames, which no profile lists and no check list can name. Design, option chosen and security reasoning:
// docs/blackbox/BL-1004-object-name-design.md, "Built".
//
// The link is the plan handle that sys.dm_exec_query_stats shares with sys.dm_exec_procedure_stats and sys.dm_exec_function_stats, so the
// text function is never named. The handle is used in the join only and never leaves the server: a row is the query hash, the database id,
// the object id and the object name. The rights are those of bb:qhash (VIEW SERVER STATE, or VIEW SERVER PERFORMANCE STATE on SQL Server
// 2022 and later). OBJECT_NAME gives NULL for an object the login may not see: the ids are kept, the name stays blank, and it is no error.
//
// Known limits: triggers, inline table functions (they are part of the caller's plan) and the system databases give no row. The 50 places
// go to the rows with the most cumulative CPU, so a statement that bb:qhash keeps for its CPU per minute can have none.
package bbsql

import (
	"errors"
	"reflect"
	"regexp"
	"time"
)

const (
	CapQObject  = 50 // bb:qobject fetches TOP 51, keeps 50
	qobjectKind = "qobject"
	// KindQObject names the kind for the reader.
	KindQObject = qobjectKind

	lintQObjectID = "bb:qobject"

	qobjectMinDB = 5     // 1 to 4 are the system databases
	qobjectMaxDB = 32766 // 32767 is the resource database
)

// qobjectSource is the one fragment that may name a plan handle, in this statement only. The lint also pins the whole text.
const qobjectSource = "sys.dm_exec_query_stats AS qs LEFT JOIN sys.dm_exec_procedure_stats AS ps ON ps.plan_handle = qs.plan_handle LEFT JOIN sys.dm_exec_function_stats AS fs ON fs.plan_handle = qs.plan_handle"

const stmtQObject = setPrefix + `SELECT TOP 51 CONVERT(varchar(18), qs.query_hash, 1) AS qhash,
  COALESCE(ps.database_id, fs.database_id) AS q_obj_db,
  COALESCE(ps.object_id, fs.object_id) AS q_obj_id,
  OBJECT_NAME(COALESCE(ps.object_id, fs.object_id), COALESCE(ps.database_id, fs.database_id)) AS q_obj_name
FROM ` + qobjectSource + `
WHERE qs.query_hash IS NOT NULL AND COALESCE(ps.object_id, fs.object_id) > 0 AND COALESCE(ps.database_id, fs.database_id) BETWEEN 5 AND 32766
GROUP BY qs.query_hash, COALESCE(ps.database_id, fs.database_id), COALESCE(ps.object_id, fs.object_id)
ORDER BY SUM(qs.total_worker_time) DESC, qs.query_hash, COALESCE(ps.database_id, fs.database_id), COALESCE(ps.object_id, fs.object_id)
OPTION (MAXDOP 1) /* unravis:bb:qobject */`

// objectNameRe is the only shape of a name that is stored or served: a plain identifier of at most 128 characters. A name is data from the
// monitored server and reaches terminals and AI tools, so one with a space, a quote, a control or a format character is left blank.
var objectNameRe = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_@#$.-]{0,127}$`)

// ValidObjectName says whether s may be stored and shown as an object name.
func ValidObjectName(s string) bool { return objectNameRe.MatchString(s) }

// QObject is one statement and the procedure or function it belongs to. No Name: the login may not see it, or it is not a plain identifier.
type QObject struct {
	Hash       string `json:"qHash"`
	DatabaseID uint32 `json:"qObjDb"`
	ObjectID   uint32 `json:"qObjId"`
	Name       string `json:"qObjName,omitempty"`
}

// ValidQObject says whether q is a row the writer could have stored.
func ValidQObject(q QObject) bool {
	return qHashRe.MatchString(q.Hash) && q.DatabaseID >= qobjectMinDB && q.DatabaseID <= qobjectMaxDB &&
		q.ObjectID > 0 && q.ObjectID <= 1<<31-1 && (q.Name == "" || ValidObjectName(q.Name))
}

type qobjectRaw struct {
	Hash       string  `json:"qHash"`
	DatabaseID uint32  `json:"qObjDb"`
	ObjectID   uint32  `json:"qObjId"`
	Name       *string `json:"qObjName"`
}

var errQObject = errors.New("bbsql: invalid statement object row")

type qobjectSampler struct{}

func (qobjectSampler) ID() string              { return lintQObjectID }
func (qobjectSampler) Kind() string            { return qobjectKind }
func (qobjectSampler) Interval() time.Duration { return ExtraEveryHr }

func (qobjectSampler) Decode(rows []Row) (any, bool, error) {
	var cur []qobjectRaw
	truncated, err := decodeRows(rows, &cur, CapQObject)
	if err != nil {
		return nil, false, err
	}
	out := make([]QObject, 0, len(cur))
	for _, r := range cur {
		q := QObject{Hash: r.Hash, DatabaseID: r.DatabaseID, ObjectID: r.ObjectID}
		if r.Name != nil && ValidObjectName(*r.Name) {
			q.Name = *r.Name
		}
		if !ValidQObject(q) {
			return nil, false, errQObject
		}
		out = append(out, q)
	}
	return out, truncated, nil
}

func init() {
	registerExtraStatementFrags(lintQObjectID, stmtQObject, CapQObject, qobjectSource, []string{qobjectSource})
	registerExtraColumns(map[string]string{"q_obj_db": "qObjDb", "q_obj_id": "qObjId", "q_obj_name": "qObjName"})
	registerExtraRowSpec(reflect.TypeOf(qobjectRaw{}), rowSpec{cols: map[string]colRule{
		"qHash": req(), "qObjDb": req(), "qObjId": req(), "qObjName": reqNull(),
	}})
	// completeness: api-only recorded for a Deep SQL service when sql.objectNames is on; read back as topStatements[].objects of blackbox series (CLI, MCP, Code mode)
	RegisterExtraFactory(TierNames, func() Sampler { return qobjectSampler{} })
}
