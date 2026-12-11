package bbmongo

import (
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// The allow-list below is the whole definition of "not too wide". An allow-list, not a deny-list: a deny-list misses
// shutdown, killop, killAnyCursor, drops and user or role administration, and every action a later server version adds.
// An action or a resource shape that is not named here counts as too wide.
//
// The cluster list is the read-only part of clusterMonitor. setFreeMonitoring is left out on purpose: it changes server
// configuration. A clusterMonitor account on a server that still grants it is reported as wide.
// The lists come from the MongoDB built-in role documentation and are to be checked against the Sable sandbox.
var clusterActions = setOf(
	"serverStatus", "replSetGetStatus", "inprog",
	"checkFreeMonitoringStatus", "connPoolStats", "getCmdLineOpts", "getLog", "getParameter", "getShardMap",
	"hostInfo", "listDatabases", "listSessions", "listShards", "netstat", "replSetGetConfig", "shardingState", "top",
)

// metaActions return sizes and names, never documents; clusterMonitor holds them on every database.
var metaActions = setOf("collStats", "dbStats", "indexStats", "getShardVersion", "useUUID")

// profileActions: reading the profiler collection of any database.
var profileActions = setOf("find")

// toleratedActions: what clusterMonitor holds on config.* and local.system.replset (MONGO-COLLECTOR.md section 2).
var toleratedActions = setOf("find", "killCursors", "listCollections", "listIndexes", "planCacheRead", "dbHash")

func setOf(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// Privileges returns the account's own privileges from a connectionStatus {showPrivileges:true} reply. ok is false when
// the reply has no readable privilege list.
func Privileges(reply bson.Raw) (privs []bson.Raw, ok bool) {
	arr, err := reply.LookupErr("authInfo", "authenticatedUserPrivileges")
	if err != nil {
		return nil, false
	}
	a, aok := arr.ArrayOK()
	if !aok {
		return nil, false
	}
	vals, err := a.Values()
	if err != nil {
		return nil, false
	}
	for _, v := range vals {
		d, dok := v.DocumentOK()
		if !dok {
			return nil, false
		}
		privs = append(privs, d)
	}
	return privs, true
}

// TooWide reports whether any (resource, action) pair of the account is outside the allow-list. It returns a bool only,
// so no role or action text can travel into an error or a log line.
func TooWide(privileges []bson.Raw) bool {
	for _, p := range privileges {
		if !privilegeAllowed(p) {
			return true
		}
	}
	return false
}

// RightsWarning describes extra capabilities without echoing database names or server text.
func RightsWarning(reply bson.Raw) string {
	const reads = rightsReads
	const unchecked = rightsUnchecked
	privileges, ok := Privileges(reply)
	if !ok {
		return unchecked + reads
	}
	var capabilities []string
	for _, privilege := range privileges {
		if privilegeAllowed(privilege) {
			continue
		}
		resource, resourceOK := privilege.Lookup("resource").DocumentOK()
		actions, actionsOK := actionNames(privilege)
		if !resourceOK || !actionsOK {
			return unchecked + reads
		}
		allowed, known := allowedFor(resource)
		for _, action := range actions {
			if known && allowed(action) {
				continue
			}
			capability := extraCapability(action)
			if !slices.Contains(capabilities, capability) {
				capabilities = append(capabilities, capability)
			}
		}
	}
	if len(capabilities) == 0 {
		return ""
	}
	slices.Sort(capabilities)
	return rightsOpen + strings.Join(capabilities, ", ") + rightsClose
}

// capabilityGroups is the one table behind every capability phrase of RightsWarning. ValidRightsNote reads the closed set of
// phrases from it too, so the writer and the checker cannot drift apart.
// The action names are kept in lower case; extraCapability lower-cases the incoming name before the lookup.
var capabilityGroups = []struct {
	phrase  string
	actions []string
}{
	{"reading database documents", []string{"find", "changestream"}},
	{"writing database documents", []string{"insert", "update", "remove", "bypassdocumentvalidation"}},
	{"deleting collections, databases or indexes", []string{"dropcollection", "dropdatabase", "dropindex"}},
	{"changing collections or indexes", []string{"createcollection", "createindex", "renamecollectionsamedb", "collmod"}},
	{"managing users or roles", []string{"createuser", "dropuser", "changepassword", "grantrole", "revokerole", "createrole", "droprole"}},
	{"changing or stopping the server", []string{"shutdown", "setparameter", "setfreemonitoring", "replsetconfigure"}},
	{"stopping operations or cursors", []string{"killop", "killanycursor", "killcursors"}},
	{"unrestricted database and server operations", []string{"anyaction"}},
	{"reading additional database metadata", []string{"listcollections", "listindexes", "listdatabases", "collstats", "dbstats", "indexstats"}},
}

// defaultCapability is the phrase for every action the table does not name.
const defaultCapability = "running additional MongoDB commands"

const (
	rightsUnchecked = "Unravis could not check what this user can do."
	rightsReads     = " Unravis still only reads."
	rightsOpen      = "This MongoDB user can do more than read server figures. Extra capabilities include "
	rightsClose     = "." + rightsReads
)

func extraCapability(action string) string {
	key := strings.ToLower(action)
	for _, g := range capabilityGroups {
		if slices.Contains(g.actions, key) {
			return g.phrase
		}
	}
	return defaultCapability
}

// CapabilityPhrases returns every capability phrase RightsWarning can write, sorted.
func CapabilityPhrases() []string {
	out := []string{defaultCapability}
	for _, g := range capabilityGroups {
		out = append(out, g.phrase)
	}
	slices.Sort(out)
	return out
}

// ValidRightsNote reports whether s is exactly a string RightsWarning can return (and not ""): the "could not check" sentence, or
// the fixed opening, a sorted list without repeats of the fixed capability phrases, and the fixed ending. Phrases may contain
// commas, so the list is read phrase by phrase, never split on commas. No action, role or database name is ever accepted.
func ValidRightsNote(s string) bool {
	if s == rightsUnchecked+rightsReads {
		return true
	}
	list, ok := strings.CutPrefix(s, rightsOpen)
	if !ok {
		return false
	}
	list, ok = strings.CutSuffix(list, rightsClose)
	if !ok || list == "" {
		return false
	}
	phrases := CapabilityPhrases()
	last := ""
	for list != "" {
		matched := ""
		for _, p := range phrases {
			rest, has := strings.CutPrefix(list, p)
			if has && (rest == "" || strings.HasPrefix(rest, ", ")) {
				matched = p
				break
			}
		}
		if matched == "" || matched <= last {
			return false
		}
		last = matched
		list = strings.TrimPrefix(list[len(matched):], ", ")
		// A trailing ", " leaves nothing to read after the separator.
		if list == "" && strings.HasSuffix(s, ", "+rightsClose) {
			return false
		}
	}
	return true
}

func privilegeAllowed(p bson.Raw) bool {
	res, err := p.LookupErr("resource")
	if err != nil {
		return false
	}
	rdoc, ok := res.DocumentOK()
	if !ok {
		return false
	}
	actions, ok := actionNames(p)
	if !ok {
		return false
	}
	allowed, ok := allowedFor(rdoc)
	if !ok {
		return false
	}
	for _, a := range actions {
		if !allowed(a) {
			return false
		}
	}
	return true
}

func actionNames(p bson.Raw) ([]string, bool) {
	v, err := p.LookupErr("actions")
	if err != nil {
		return nil, false
	}
	a, ok := v.ArrayOK()
	if !ok {
		return nil, false
	}
	vals, err := a.Values()
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, len(vals))
	for _, x := range vals {
		s, sok := x.StringValueOK()
		if !sok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// allowedFor returns the action test for one resource shape; ok is false for a shape that is not a cluster or a
// database/collection (anyResource, partitions, anything new).
func allowedFor(res bson.Raw) (func(string) bool, bool) {
	if b, ok := res.Lookup("cluster").BooleanOK(); ok && b {
		return func(a string) bool { return clusterActions[a] }, true
	}
	db, dbOK := res.Lookup("db").StringValueOK()
	coll, collOK := res.Lookup("collection").StringValueOK()
	if !dbOK || !collOK {
		return nil, false
	}
	switch {
	case coll == "system.profile":
		return func(a string) bool { return profileActions[a] || metaActions[a] }, true
	case db == "config", db == "local" && coll == "system.replset":
		return func(a string) bool { return toleratedActions[a] || metaActions[a] }, true
	}
	return func(a string) bool { return metaActions[a] }, true
}

// CountDatabases reads the number of names in a listDatabases {nameOnly:true} reply.
func CountDatabases(reply bson.Raw) (int, bool) {
	v, err := reply.LookupErr("databases")
	if err != nil {
		return 0, false
	}
	a, ok := v.ArrayOK()
	if !ok {
		return 0, false
	}
	vals, err := a.Values()
	if err != nil {
		return 0, false
	}
	return len(vals), true
}
