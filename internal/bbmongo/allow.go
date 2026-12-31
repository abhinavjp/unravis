package bbmongo

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Cmd is one command the recorder may send. The set is closed: the whole command document is built here from the
// value, so a caller can pass no field, no collection and no stage, and a write command cannot be expressed.
// dbStats, top, collStats, getLog, profile, find or aggregate on a user collection, currentOp as a plain command and
// any write are not here and are added only together with a role action when a group needs them.
type Cmd int

const (
	CmdPing Cmd = iota + 1
	CmdHello
	CmdBuildInfo
	CmdConnectionStatus
	CmdServerStatus
	CmdReplSetGetStatus
	CmdCurrentOp
	CmdProfileCount
	CmdListDatabases
)

// profileMaxTimeMS bounds the count on system.profile so a large profile cannot hold the server. It travels as the deadline of the
// request (ProfileCount): the driver turns a deadline into maxTimeMS itself, and a second one in the command is refused by the server.
const profileMaxTimeMS = 500

// currentOpLimit is the most operations one $currentOp round returns.
const currentOpLimit = 20

// build returns the database and the command document; ok is false for a value outside the enum. CmdProfileCount needs
// a database and a window start, so it is built by profileCount (see Client.ProfileCount), not here.
func (c Cmd) build() (db string, doc bson.D, ok bool) {
	switch c {
	case CmdPing:
		return "admin", bson.D{{Key: "ping", Value: 1}}, true
	case CmdHello:
		return "admin", bson.D{{Key: "hello", Value: 1}}, true
	case CmdBuildInfo:
		return "admin", bson.D{{Key: "buildInfo", Value: 1}}, true
	case CmdConnectionStatus:
		return "admin", bson.D{{Key: "connectionStatus", Value: 1}, {Key: "showPrivileges", Value: true}}, true
	case CmdListDatabases:
		return "admin", bson.D{{Key: "listDatabases", Value: 1}, {Key: "nameOnly", Value: true}}, true
	case CmdServerStatus:
		return "admin", serverStatusDoc(), true
	case CmdReplSetGetStatus:
		return "admin", bson.D{{Key: "replSetGetStatus", Value: 1}}, true
	case CmdCurrentOp:
		return "admin", currentOpDoc(), true
	}
	return "", nil, false
}

// serverStatusDoc switches the heavy sections off and keeps the ones the groups read.
func serverStatusDoc() bson.D {
	d := bson.D{{Key: "serverStatus", Value: 1}}
	for _, s := range []struct {
		k string
		v int
	}{
		{"repl", 0}, {"metrics", 0}, {"locks", 0}, {"tcmalloc", 0},
		{"wiredTiger", 1}, {"connections", 1}, {"opcounters", 1}, {"network", 1},
		{"mem", 1}, {"globalLock", 1}, {"asserts", 1}, {"extra_info", 1},
		{"opLatencies", 1},
	} {
		d = append(d, bson.E{Key: s.k, Value: s.v})
	}
	return d
}

// currentOpFields is the allow-list: an inclusion projection, so command, originatingCommand, msg, appName and client
// (which can carry caller text or an address) never leave the server.
var currentOpFields = []string{"opid", "op", "ns", "secs_running", "waitingForLock", "planSummary", "numYields"}

func currentOpDoc() bson.D {
	proj := bson.D{}
	for _, f := range currentOpFields {
		proj = append(proj, bson.E{Key: f, Value: 1})
	}
	return aggregateDoc(1, bson.A{
		bson.D{{Key: "$currentOp", Value: bson.D{{Key: "allUsers", Value: true}, {Key: "idleConnections", Value: false}}}},
		bson.D{{Key: "$match", Value: bson.D{{Key: "active", Value: true}, {Key: "secs_running", Value: bson.D{{Key: "$gte", Value: 2}}}}}},
		bson.D{{Key: "$project", Value: proj}},
		bson.D{{Key: "$limit", Value: currentOpLimit}},
	})
}

// profileCount counts the profiler entries since start and keeps the slowest millis; no entry body is read.
func profileCount(since time.Time) bson.D {
	return aggregateDoc("system.profile", bson.A{
		bson.D{{Key: "$match", Value: bson.D{{Key: "ts", Value: bson.D{{Key: "$gte", Value: bson.NewDateTimeFromTime(since)}}}}}},
		bson.D{{Key: "$group", Value: bson.D{{Key: "_id", Value: nil}, {Key: "n", Value: bson.D{{Key: "$sum", Value: 1}}}, {Key: "maxMillis", Value: bson.D{{Key: "$max", Value: "$millis"}}}}}},
	})
}

func aggregateDoc(target any, pipeline bson.A) bson.D {
	return bson.D{{Key: "aggregate", Value: target}, {Key: "pipeline", Value: pipeline}, {Key: "cursor", Value: bson.D{}}}
}
