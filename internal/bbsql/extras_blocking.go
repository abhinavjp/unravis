// extras_blocking.go: bb:blocking (BL-1172), the full blocking chain: one row
// per blocked task, so an investigator can see who blocks whom and how deep a
// chain runs, not only the head blocker and aggregate counts bb:requests and
// bb:waiting already give.
//
// Source: sys.dm_os_waiting_tasks AS w LEFT JOIN sys.dm_exec_requests AS r ON
// r.session_id = w.session_id LEFT JOIN sys.dm_exec_requests AS b ON
// b.session_id = w.blocking_session_id. Columns checked on
// https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-os-waiting-tasks-transact-sql
// and .../sys-dm-exec-requests-transact-sql. Permission: VIEW SERVER STATE
// (VIEW SERVER PERFORMANCE STATE on SQL Server 2022 and later), inside the C8
// ceiling, the same as bb:waiting.
//
// Only blocked user tasks are rows (blocking_session_id > 0, not its own task,
// session_id above 50, not this connection). bk_class is the RESOURCE CLASS
// only, matched in SQL from the blocked request's wait_resource prefix against
// a closed list: the description text itself is never selected or output, and
// nothing not matched by the CASE below is anything but the fixed word OTHER.
// Query hashes are the usual 0x-plus-16-hex fingerprints, never text; the
// all-zero hash (no running statement) is normalized to nil, the same
// convention as bb:requests' head-blocker hash. No login, host, program,
// database, statement text, offset, handle or resource description ever
// leaves the instance.
//
// The chain depth, the head of a chain and a cycle are never computed or
// stored here: ChainDepth (chain.go) is a pure function a READER calls on the
// decoded rows, so the recorder keeps writing nothing but flat numbers.
package bbsql

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"time"
)

const CapBlocking = 64 // bb:blocking fetches TOP 65, keeps 64

// blockingSource is the exact rendered FROM clause registerExtraStatement
// approves for bb:blocking. It must match, token for token, the FROM clause
// stmtBlocking carries.
const blockingSource = "sys.dm_os_waiting_tasks AS w LEFT JOIN sys.dm_exec_requests AS r ON r.session_id = w.session_id LEFT JOIN sys.dm_exec_requests AS b ON b.session_id = w.blocking_session_id"

// blockClassCase classifies the blocked request's wait_resource by its documented prefix against a closed list, in SQL.
// The text itself is never selected or output: anything not recognised becomes the fixed word OTHER, never a copy of the
// input. It reads only wait_resource, which the statement lint already allows, so no lint carve-out is needed (the
// description column that carries object names and key values is not touched at all).
const blockClassCase = `CASE
    WHEN r.wait_resource LIKE N'KEY:%' THEN N'KEY'
    WHEN r.wait_resource LIKE N'PAGE:%' THEN N'PAGE'
    WHEN r.wait_resource LIKE N'RID:%' THEN N'RID'
    WHEN r.wait_resource LIKE N'OBJECT:%' THEN N'OBJECT'
    WHEN r.wait_resource LIKE N'DATABASE:%' THEN N'DATABASE'
    WHEN r.wait_resource LIKE N'FILE:%' THEN N'FILE'
    WHEN r.wait_resource LIKE N'EXTENT:%' THEN N'EXTENT'
    WHEN r.wait_resource LIKE N'METADATA:%' THEN N'METADATA'
    WHEN r.wait_resource LIKE N'APPLICATION:%' THEN N'APPLICATION'
    WHEN r.wait_resource LIKE N'HOBT:%' THEN N'HOBT'
    WHEN r.wait_resource LIKE N'ALLOCATION_UNIT:%' THEN N'ALLOCATION_UNIT'
    WHEN r.wait_resource LIKE N'XACT:%' THEN N'XACT'
    ELSE N'OTHER'
  END`

const stmtBlocking = setPrefix + `SELECT TOP 65 w.session_id AS bk_spid, w.blocking_session_id AS bk_blocker,
  w.wait_type AS bk_wait_type, w.wait_duration_ms AS bk_wait_ms,
  ` + blockClassCase + ` AS bk_class,
  CONVERT(varchar(18), r.query_hash, 1) AS bk_qhash,
  CONVERT(varchar(18), b.query_hash, 1) AS bk_blocker_qhash
FROM sys.dm_os_waiting_tasks AS w
LEFT JOIN sys.dm_exec_requests AS r ON r.session_id = w.session_id
LEFT JOIN sys.dm_exec_requests AS b ON b.session_id = w.blocking_session_id
WHERE w.blocking_session_id > 0 AND w.blocking_session_id <> w.session_id AND w.session_id > 50 AND w.session_id <> @@SPID
ORDER BY w.wait_duration_ms DESC, w.session_id, w.blocking_session_id /* unravis:bb:blocking */`

// blockClassRe is the closed list of resource classes bk_class may carry.
var blockClassRe = regexp.MustCompile("^(KEY|PAGE|RID|OBJECT|DATABASE|FILE|EXTENT|METADATA|APPLICATION|HOBT|ALLOCATION_UNIT|XACT|OTHER)$")

var errBlockShape = errors.New("bbsql: invalid blocking row")

// Blocking is the bb:blocking payload: one row per blocked task. QHash is the
// blocked task's own query hash (nil when it has no request row, or its hash
// is unknown); BlockerQHash is the same for its blocker. Numbers and
// fingerprints only.
type Blocking struct {
	SPID         uint32  `json:"bkSpid"`
	Blocker      uint32  `json:"bkBlocker"`
	WaitType     string  `json:"bkWaitType"`
	WaitMs       uint64  `json:"bkWaitMs"`
	Class        string  `json:"bkClass"`
	QHash        *string `json:"bkQHash,omitempty"`
	BlockerQHash *string `json:"bkBlockerQHash,omitempty"`
}

type blockingSampler struct{}

func (blockingSampler) ID() string              { return "bb:blocking" }
func (blockingSampler) Kind() string            { return "blocking" }
func (blockingSampler) Interval() time.Duration { return BaseInterval }

// normalizeBlockHash maps the all-zero "no running statement" hash to nil, so
// unknown has exactly one stored form (the same convention as bb:requests'
// head-blocker hash, normalizeHeadBlocker).
func normalizeBlockHash(h *string) *string {
	if h != nil && strings.EqualFold(*h, zeroQueryHash) {
		return nil
	}
	return h
}

func (blockingSampler) Decode(rows []Row) (any, bool, error) {
	var out []Blocking
	truncated, err := decodeRows(rows, &out, CapBlocking)
	if err != nil {
		return nil, false, err
	}
	for i := range out {
		out[i].QHash = normalizeBlockHash(out[i].QHash)
		out[i].BlockerQHash = normalizeBlockHash(out[i].BlockerQHash)
		if !ValidBlocking(out[i]) {
			return nil, false, errBlockShape
		}
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	return out, truncated, nil
}

func init() {
	registerExtraStatement("bb:blocking", stmtBlocking, CapBlocking, blockingSource)
	registerExtraColumns(map[string]string{
		"bk_spid": "bkSpid", "bk_blocker": "bkBlocker", "bk_wait_type": "bkWaitType", "bk_wait_ms": "bkWaitMs",
		"bk_class": "bkClass", "bk_qhash": "bkQHash", "bk_blocker_qhash": "bkBlockerQHash",
	})
	registerExtraRowSpec(reflect.TypeOf(Blocking{}), rowSpec{cols: map[string]colRule{
		"bkSpid": req(), "bkBlocker": req(), "bkWaitType": req(), "bkWaitMs": req(), "bkClass": req(),
		"bkQHash": reqNull(), "bkBlockerQHash": reqNull(),
	}})
	RegisterExtraFactory(TierEverything, func() Sampler { return &blockingSampler{} })
}
