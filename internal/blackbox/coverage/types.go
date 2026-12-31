package coverage

const (
	TypeHost          = "host_metrics"
	TypeProcesses     = "processes"
	TypeEvents        = "events"
	TypeSQL           = "sql"
	TypeIISLog        = "iis_log"
	TypeQueue         = "queue"
	TypeServices      = "services"
	TypeRedis         = "redis"
	TypeMongo         = "mongo"
	TypeHostConfig    = "host_config"
	TypePaths         = "paths"
	TypeExtraCounters = "extra_counters"
)

var Order = []string{TypeHost, TypeProcesses, TypeEvents, TypeSQL, TypeIISLog, TypeQueue, TypeServices}

// TypeDiskCpu is the processor, disk and network group (diskCpu). Its status row stays under host_metrics (it follows the host heartbeat);
// a window judges it on its own, so a recording made before the group existed, or with it off, reads "not recorded" for it.
const TypeDiskCpu = "disk_cpu"

// WindowKinds are the kinds a window answer judges: the seven of Order, then Redis, MongoDB, the server facts, the files list, the extra
// counters and the processor-disk group (BL-1211 H3). Order stays first: the sparse events rule reads the host row by position.
var WindowKinds = append(append([]string(nil), Order...), TypeRedis, TypeMongo, TypeHostConfig, TypePaths, TypeExtraCounters, TypeDiskCpu)

// MissingKind says which window kind a sample's Missing word (the recorder could not read that group this round) names, if it names one of
// the extra kinds the window judges on their own.
func MissingKind(word string) (string, bool) {
	if word == "diskCpu" {
		return TypeDiskCpu, true
	}
	switch t := TypeOfGroup(word); t {
	case TypeRedis, TypeMongo, TypeHostConfig, TypePaths, TypeExtraCounters:
		return t, HasGroup(word)
	}
	return "", false
}

// AbsentKind says which window kind a sample's Absent word (the recorder said that group does not apply on this PC) names. Unlike MissingKind it
// covers every mapped group, since a PC without IIS has no IIS log kind either.
func AbsentKind(word string) (string, bool) {
	// httpErr counts as host data (below), so its absence says nothing about the host's figures as a whole.
	if word == "httpErr" || !HasGroup(word) {
		return "", false
	}
	return TypeOfGroup(word), true
}

// groups maps each sample group name to its coverage data type.
// redis, mongo/mongoOps, facts, paths and extraCounters have their own types
// (redis, mongo, host_config, paths, extra_counters) so they do not fall to host_metrics
// and are not judged by the host heartbeat.
// httpErr is the HTTP.sys error log of Windows. It is read with or without IIS, so it is host data: it must not say IIS logs are recorded.
var groups = map[string]groupType{
	"cpu": {typ: TypeHost}, "memory": {typ: TypeHost}, "disk": {typ: TypeHost}, "network": {typ: TypeHost}, "volumes": {typ: TypeHost}, "procs": {typ: TypeHost}, "logs": {typ: TypeHost}, "host": {typ: TypeHost}, "iis": {typ: TypeHost}, "diskCpu": {typ: TypeHost}, "clr": {typ: TypeHost}, "tcp": {typ: TypeHost}, "aspnet": {typ: TypeHost}, "memPressure": {typ: TypeHost}, "vm": {typ: TypeHost},
	"extraCounters": {typ: TypeExtraCounters, record: true}, "paths": {typ: TypePaths, record: true}, "facts": {typ: TypeHostConfig, record: true},
	"redis": {typ: TypeRedis, record: true}, "mongo": {typ: TypeMongo, record: true}, "mongoOps": {typ: TypeMongo},
	"proc10": {typ: TypeProcesses}, "procIO": {typ: TypeProcesses}, "processes": {typ: TypeProcesses}, "events": {typ: TypeEvents, record: true}, "dumps": {typ: TypeEvents}, "sqlHost": {typ: TypeSQL}, "sqlDmv": {typ: TypeSQL},
	// sqlLog is SQL data, although the old mapping defaulted it to host.
	"sqlLog": {typ: TypeSQL}, "iisLog": {typ: TypeIISLog, record: true}, "httpErr": {typ: TypeHost}, "iisSites": {typ: TypeQueue}, "netCore": {typ: TypeProcesses}, "redisLog": {typ: TypeRedis}, "mongoLog": {typ: TypeMongo}, "saltLog": {typ: TypeHost}, "http": {typ: TypeQueue, record: true}, "services": {typ: TypeServices, record: true},
}

// groupType is a group's coverage data type. record marks the group that writes the record of a data type that can be switched off;
// the other groups of the type only add to it. The host and the process list are always read, and SQL has its own service and
// profile, so none of their groups is marked.
type groupType struct {
	typ    string
	record bool
}

// recordGroup gives the marked group of a data type.
func recordGroup(typ string) (string, bool) {
	for g, t := range groups {
		if t.record && t.typ == typ {
			return g, true
		}
	}
	return "", false
}

// HasGroup reports whether group has an explicit entry in the coverage type map, as opposed to falling back to
// TypeHost by default. Exported for internal/blackbox/matrix, which must tell "mapped to host_metrics on purpose"
// apart from "not mapped at all".
func HasGroup(group string) bool {
	_, ok := groups[group]
	return ok
}

func TypeOfGroup(group string) string {
	if t, ok := groups[group]; ok {
		return t.typ
	}
	return TypeHost
}

type Class string

const (
	Heartbeat Class = "heartbeat"
	Sparse    Class = "sparse"
	Steady    Class = "steady"
)

func ClassOf(t string) Class {
	if t == TypeHost {
		return Heartbeat
	}
	if t == TypeEvents {
		return Sparse
	}
	return Steady
}

type Status string

const (
	Recording   Status = "recording"
	Behind      Status = "behind"
	Quiet       Status = "quiet"
	Stopped     Status = "stopped"
	NotRecorded Status = "not-recorded"
	NotAllowed  Status = "not-allowed"
	CannotTell  Status = "cannot-tell"
)

func Say(s Status, typ string) string {
	switch s {
	case Recording:
		return "This data is being recorded."
	case Behind:
		return "This data is behind the rest of the recording."
	case Quiet:
		if typ == TypeEvents {
			return "Windows events are quiet; this may mean nothing happened or events were not collected."
		}
		return "This data is quiet."
	case Stopped:
		return "The Blackbox is not recording."
	case NotRecorded:
		return "No data of this kind was recorded in this window."
	case NotAllowed:
		return "Unravis's SQL login may not read this server yet. Run `unravis-blackbox sql-status` on that computer to see why."
	case CannotTell:
		return "The available recording cannot show whether this data was recorded."
	}
	return ""
}
