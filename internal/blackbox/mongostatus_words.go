package blackbox

import (
	"strings"
	"time"
)

// M8: the Mongo status in plain words, and the read-only user script for the owner. Nothing here connects to Mongo,
// reads the sealed login or runs a command: the recorder prints the script, the owner runs it in mongosh (the recorder
// never does). The script never holds a password: passwordPrompt() makes mongosh ask the person.

// Words of MongoWords.State that only the words add, beside the six collector states (MongoOK and the rest).
const (
	MongoWordNotInstalled       = "not-installed"        // the caller knows there is no Mongo on this PC
	MongoWordNoCredentialNeeded = "no-credential-needed" //nolint:gosec // a state word, not a credential
)

const (
	// MongoRoleName and MongoUserName are the role and the user the script creates.
	MongoRoleName = "unravisBlackbox"
	MongoUserName = "unravis-bb"

	mongoProfileCollection = "system.profile"
)

// MongoRoleClusterActions and MongoRoleProfileActions are the rights of the script's role: the cluster actions behind
// serverStatus, replSetGetStatus and currentOp ("inprog"), and find on the profiler collection. The script is built
// from these two lists, and a test holds them to the too-wide allow-list of bbmongo.
var (
	MongoRoleClusterActions = []string{"serverStatus", "replSetGetStatus", "inprog"}
	MongoRoleProfileActions = []string{"find"}
)

// MongoWords is the answer of `unravis-blackbox mongo-status`.
type MongoWords struct {
	State                 string     `json:"state"`
	Say                   string     `json:"say"`
	ShowScript            bool       `json:"showScript"`
	Version               int        `json:"version"`
	ReplicaSet            bool       `json:"replicaSet"`
	HasCredential         bool       `json:"hasCredential"`
	Wide                  bool       `json:"wide"`
	AcceptedRemote        bool       `json:"acceptedRemote"`
	AcceptedRemoteAddress string     `json:"acceptedRemoteAddress,omitempty"`
	Note                  string     `json:"note,omitempty"`
	LastOK                *time.Time `json:"lastOK,omitempty"`
}

var mongoSay = map[string]string{ //nolint:gosec // sentences for the owner, not credentials
	MongoOK:                     "MongoDB is being recorded.",
	MongoWordNoCredentialNeeded: "MongoDB is being recorded. It does not ask for a sign-in.",
	MongoCredentialNeeded:       "MongoDB asks for a sign-in and the recorder has none saved. Make a read-only user for the recorder and save its login in Unravis.",
	MongoAuthRefused:            "MongoDB refused the saved login. Check it, or make a read-only user for the recorder and save that one.",
	MongoDown:                   "MongoDB is not answering on this machine right now. The recorder will look again shortly.",
	MongoNotTrusted:             "The recorder could not confirm that the program on the Mongo port is a Windows service on this machine or runs under a service account, so it sent no login to it.",
	MongoWide:                   "The saved MongoDB user may do more than read. This is only a warning: the recorder still records and only reads. A read-only user (script below) would be safer, but nothing needs changing.",
	MongoDenied:                 "MongoDB let the recorder in, but this user may not read the MongoDB figures. Give it read-only rights with the script below.",
	MongoWordNotInstalled:       "MongoDB is not installed on this machine.",
	MongoWordUnknown:            "The recorder has not reported on MongoDB yet. If MongoDB is not on this machine, nothing is needed.",
}

// mongoNeedsUser says whether the read-only user script is the useful next thing in this collector state.
func mongoNeedsUser(state string) bool {
	switch state {
	case MongoCredentialNeeded, MongoAuthRefused, MongoWide, MongoDenied:
		return true
	}
	return false
}

// DescribeMongo turns the public status into plain words. It is a pure function, so the whole table is testable.
// Only a fixed state word comes out: anything else reads as "unknown".
func DescribeMongo(st MongoStatus, now time.Time) MongoWords {
	w := MongoWords{Version: st.VersionMajor, ReplicaSet: st.ReplicaSet, HasCredential: st.HasCredential, Wide: st.Wide, Note: st.Note}
	w.AcceptedRemote, w.AcceptedRemoteAddress = st.AcceptedRemote, st.AcceptedRemoteAddress
	if st.LastOK != nil && !st.LastOK.After(now) {
		w.LastOK = st.LastOK
	}
	state := st.State
	if _, known := mongoSay[state]; !known {
		state = MongoWordUnknown
	}
	w.ShowScript = mongoNeedsUser(state)
	if state == MongoOK && !st.HasCredential {
		state = MongoWordNoCredentialNeeded
	}
	w.State, w.Say = state, mongoSay[state]
	if state == MongoNotTrusted && w.AcceptedRemote {
		w.Say = "The accepted MongoDB server could not be trusted, so the recorder sent no login. Review the endpoint and accept it again in Unravis."
	}
	return w
}

func mongoQuoted(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = `"` + n + `"`
	}
	return strings.Join(q, ", ")
}

// MongoAclScript is the text the owner runs in mongosh as an administrator: make the read-only role and user, and the
// lines that remove them again. It is built from the role action lists above and holds no password. It is safe to run
// twice (BBSC-1): each create is behind a getRole / getUser look, an existing role or user is updated instead (an
// existing user keeps its password), and each removal looks first. var, not const, so a second paste in the same
// mongosh session does not fail on a redeclared name.
func MongoAclScript() string {
	privs := "var privs = [" +
		`{resource: {cluster: true}, actions: [` + mongoQuoted(MongoRoleClusterActions) + `]}, ` +
		`{resource: {db: "", collection: "` + mongoProfileCollection + `"}, actions: [` + mongoQuoted(MongoRoleProfileActions) + `]}` + "]"
	role := `if (db.getRole("` + MongoRoleName + `")) { db.updateRole("` + MongoRoleName + `", {privileges: privs, roles: []}) } ` +
		`else { db.createRole({role: "` + MongoRoleName + `", privileges: privs, roles: []}) }`
	user := `if (db.getUser("` + MongoUserName + `")) { db.updateUser("` + MongoUserName + `", {roles: ["` + MongoRoleName + `"]}) } ` +
		`else { db.createUser({user: "` + MongoUserName + `", pwd: passwordPrompt(), roles: ["` + MongoRoleName + `"]}) }`
	return "Run this in mongosh as an administrator (the recorder never runs it). mongosh asks you for the password of the new user.\n" +
		"It is safe to run twice: a role or user that already exists is updated, not created again (an existing user keeps its password), and taking them away does nothing when they are already gone.\n\n" +
		"use admin\n" + privs + "\n" + role + "\n" + user + "\n\n" +
		"To take them away again:\n" +
		`if (db.getUser("` + MongoUserName + `")) db.dropUser("` + MongoUserName + `")` + "\n" +
		`if (db.getRole("` + MongoRoleName + `")) db.dropRole("` + MongoRoleName + `")`
}
