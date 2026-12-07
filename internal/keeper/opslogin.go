package keeper

import (
	"errors"
)

// The read-only login check of ops.read (spec section 6 step 5). The keeper asks the server which privileges the saved login holds
// (connectionStatus with showPrivileges) and refuses any login that can do more than read. It is an allow-list, not a deny-list: a deny-list
// misses every action a later server version adds. What cannot be read cannot be proved small, so a reply without the list is refused.

// opsReadActions are the actions of MongoDB's built-in read role (and the size and name calls that go with reading): nothing here changes data.
var opsReadActions = map[string]bool{
	"find": true, "listCollections": true, "listIndexes": true, "listSearchIndexes": true, "collStats": true, "dbStats": true,
	"indexStats": true, "dbHash": true, "killCursors": true, "planCacheRead": true, "changeStream": true, "getShardVersion": true, "useUUID": true,
}

// opsClusterActions is the one cluster-wide action a read-only login may hold: seeing database names.
var opsClusterActions = map[string]bool{"listDatabases": true}

var errLoginTooWide = errors.New("the saved login can do more than read")

// OpsLoginReadOnly decides from a connectionStatus reply (the reply as a JSON-shaped map) whether the login only reads. It returns a bare
// error that names no role or action, so none travels into a log or an answer.
func OpsLoginReadOnly(reply map[string]any) error {
	info, _ := reply["authInfo"].(map[string]any)
	list, ok := info["authenticatedUserPrivileges"].([]any)
	if !ok {
		return errLoginTooWide
	}
	for _, p := range list {
		priv, ok := p.(map[string]any)
		if !ok {
			return errLoginTooWide
		}
		res, ok := priv["resource"].(map[string]any)
		if !ok {
			return errLoginTooWide
		}
		actions, ok := priv["actions"].([]any)
		if !ok {
			return errLoginTooWide
		}
		var allowed map[string]bool
		if c, _ := res["cluster"].(bool); c {
			allowed = opsClusterActions
		} else {
			_, dbOK := res["db"].(string)
			_, collOK := res["collection"].(string)
			if !dbOK || !collOK {
				return errLoginTooWide // anyResource, partitions and shapes added later
			}
			allowed = opsReadActions
		}
		for _, a := range actions {
			name, ok := a.(string)
			if !ok || !allowed[name] {
				return errLoginTooWide
			}
		}
	}
	return nil
}
