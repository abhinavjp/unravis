package dbcheck

import (
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/sqlaccess"
)

var allReasons = []string{
	ReasonOK, ReasonNotSetUp, ReasonHostNotFound, ReasonCannotReach, ReasonTimeout, ReasonBlockedAddress,
	ReasonLoginRefused, ReasonWrongDatabase, ReasonTLS, ReasonCertificate, ReasonPermissionMissing, ReasonTooManyRights,
	ReasonDriverTooOld, ReasonWindowsAuth, ReasonNotRedis, ReasonTooMany, ReasonKeeperDown, ReasonBusy, ReasonUnavailable, ReasonFailed,
}

func TestEveryReasonHasPlainWordsAndOneNextStep(t *testing.T) {
	seen := map[string]bool{}
	for _, kind := range []string{KindSQL, KindRedis, KindMongo} {
		for _, reason := range allReasons {
			r := Build(kind, reason, "")
			if r.ReasonCode != reason || r.Kind != kind {
				t.Fatalf("%s/%s built %+v", kind, reason, r)
			}
			if r.OK != (reason == ReasonOK) {
				t.Fatalf("%s/%s ok = %v", kind, reason, r.OK)
			}
			if r.Plain == "" || r.NextStep.Label == "" || r.NextStep.Action == "" {
				t.Fatalf("%s/%s is incomplete: %+v", kind, reason, r)
			}
			if strings.ContainsAny(r.Plain, "{}<>") {
				t.Fatalf("%s/%s has a placeholder: %q", kind, reason, r.Plain)
			}
			seen[reason] = true
		}
	}
	if len(seen) != len(allReasons) {
		t.Fatalf("reasons seen = %d", len(seen))
	}
	if r := Build(KindSQL, "something-new", ""); r.ReasonCode != ReasonFailed {
		t.Fatalf("unknown reason = %q, want failed", r.ReasonCode)
	}
	if got := Build(KindRedis, ReasonLoginRefused, "").NextStep.Action; got != ActionOpenLogin {
		t.Fatalf("redis login step = %q", got)
	}
	if got := Build(KindSQL, ReasonLoginRefused, "").NextStep.Action; got != ActionChangeSaved {
		t.Fatalf("sql login step = %q", got)
	}
}

func TestTimeoutAndNetworkSentencesMentionTheVPN(t *testing.T) {
	for _, reason := range []string{ReasonHostNotFound, ReasonCannotReach, ReasonTimeout} {
		if p := Build(KindSQL, reason, "").Plain; !strings.Contains(p, "VPN") {
			t.Fatalf("%s does not mention the VPN: %q", reason, p)
		}
	}
}

func TestSQLCodesMapToReasons(t *testing.T) {
	for code, want := range map[string]string{
		"login_failed": ReasonLoginRefused, "database": ReasonWrongDatabase, "certificate": ReasonCertificate, "tls": ReasonTLS,
		"timeout": ReasonTimeout, "network": ReasonCannotReach, "windows_auth": ReasonWindowsAuth, "failed": ReasonFailed, "": ReasonFailed, "x": ReasonFailed,
	} {
		if got := FromSQLCode(code); got != want {
			t.Fatalf("FromSQLCode(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestMongoCodesMapToReasons(t *testing.T) {
	for code, want := range map[string]string{
		"credentials_rejected": ReasonLoginRefused, "permission_denied": ReasonPermissionMissing, "database_listing_failed": ReasonPermissionMissing,
		"network_timeout": ReasonTimeout, "connection_refused": ReasonCannotReach, "network_failure": ReasonCannotReach, "dns_failure": ReasonHostNotFound,
		"tls_failure": ReasonTLS, "handshake_failed": ReasonTLS, "certificate_expired": ReasonCertificate, "certificate_untrusted": ReasonCertificate,
		"hostname_mismatch": ReasonCertificate, "unsupported_version": ReasonDriverTooOld, "x": ReasonFailed,
	} {
		if got := FromMongoCode(code); got != want {
			t.Fatalf("FromMongoCode(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestStatusMapsToReasons(t *testing.T) {
	for _, c := range []struct {
		status int
		code   string
		want   string
	}{
		{503, "keeper-stopped", ReasonKeeperDown}, {503, "keeper-impostor", ReasonKeeperDown}, {409, "keeper-busy", ReasonBusy},
		{503, "keeper-audit-busy", ReasonBusy}, {429, "keeper-rate", ReasonTooMany}, {http.StatusTooManyRequests, "", ReasonTooMany},
		{http.StatusNotFound, "", ReasonNotSetUp}, {http.StatusServiceUnavailable, "", ReasonUnavailable}, {400, "", ReasonFailed}, {500, "", ReasonFailed},
	} {
		if got := FromStatus(c.status, c.code); got != c.want {
			t.Fatalf("FromStatus(%d,%q) = %q, want %q", c.status, c.code, got, c.want)
		}
	}
}

func TestSQLAccessVerdictsMapToReasons(t *testing.T) {
	for verdict, want := range map[string]string{
		sqlaccess.VerdictReady: ReasonOK, sqlaccess.VerdictNeedsGrant: ReasonPermissionMissing,
		sqlaccess.VerdictTooMany: ReasonTooManyRights, sqlaccess.VerdictUnreadable: ReasonFailed, "": ReasonFailed,
	} {
		if got := FromSQLAccess(sqlaccess.Report{Verdict: verdict}); got != want {
			t.Fatalf("FromSQLAccess(%q) = %q, want %q", verdict, got, want)
		}
	}
}

func TestRecorderSQLStatesMapToReasons(t *testing.T) {
	for _, c := range []struct{ state, reason, want string }{
		{"ok", "", ReasonOK}, {"ok", "login", ReasonOK},
		{"needs-grant", "rights", ReasonPermissionMissing}, {"needs-grant", "", ReasonPermissionMissing}, {"needs-grant", "query", ReasonPermissionMissing},
		{"needs-grant", "login", ReasonWindowsAuth}, {"needs-grant", "connect", ReasonCannotReach}, {"needs-grant", "timeout", ReasonTimeout}, {"needs-grant", "other", ReasonFailed},
		{"", "", ReasonNotSetUp}, {"turned-off", "", ReasonNotSetUp},
		{"waiting", "connect", ReasonCannotReach}, {"waiting", "tls", ReasonTLS}, {"waiting", "login", ReasonWindowsAuth},
		{"waiting", "timeout", ReasonTimeout}, {"waiting", "query", ReasonPermissionMissing},
		{"waiting", "other", ReasonFailed}, {"starting", "", ReasonFailed}, {"unknown", "", ReasonFailed},
	} {
		if got := FromRecorderSQL(c.state, c.reason); got != c.want {
			t.Fatalf("FromRecorderSQL(%q, %q) = %q, want %q", c.state, c.reason, got, c.want)
		}
	}
}

func TestFromRecorderMongo(t *testing.T) {
	for state, want := range map[string]string{
		"ok": ReasonOK, "no-credential-needed": ReasonOK,
		"credential-needed": ReasonLoginRefused, "auth-refused": ReasonLoginRefused,
		"wide": ReasonTooManyRights, "denied": ReasonPermissionMissing, "down": ReasonCannotReach, "not-trusted": ReasonFailed,
		"not-installed": ReasonNotSetUp, "unknown": ReasonNotSetUp, "": ReasonNotSetUp, "something new": ReasonNotSetUp,
	} {
		if got := FromRecorderMongo(state); got != want {
			t.Fatalf("FromRecorderMongo(%q) = %q, want %q", state, got, want)
		}
	}
}

func TestFromRecorderRedis(t *testing.T) {
	for state, want := range map[string]string{
		"ok": ReasonOK, "no-password-needed": ReasonOK,
		"password-needed": ReasonLoginRefused, "password-refused": ReasonLoginRefused,
		"denied": ReasonPermissionMissing, "down": ReasonCannotReach, "not-trusted": ReasonFailed,
		"not-installed": ReasonNotSetUp, "too-old-for-user": ReasonNotSetUp, "": ReasonNotSetUp, "something new": ReasonNotSetUp,
	} {
		if got := FromRecorderRedis(state); got != want {
			t.Fatalf("FromRecorderRedis(%q) = %q, want %q", state, got, want)
		}
	}
}

// ReasonTooManyRights is still produced (FromRecorderMongo "wide" from an old status file, FromSQLAccess too-many-rights), so its
// next step keeps the action it had in the JSON contract: change-saved, not retry.
func TestTooManyRightsKeepsItsOriginalAction(t *testing.T) {
	for _, kind := range []string{KindSQL, KindRedis, KindMongo} {
		if got := Build(kind, ReasonTooManyRights, "").NextStep.Action; got != ActionChangeSaved {
			t.Fatalf("%s: action = %q, want %q", kind, got, ActionChangeSaved)
		}
	}
	if FromRecorderMongo("wide") != ReasonTooManyRights || FromSQLAccess(sqlaccess.Report{Verdict: sqlaccess.VerdictTooMany}) != ReasonTooManyRights {
		t.Fatal("the reason is no longer produced; revisit this test")
	}
}

// ReasonTooManyRights is only a warning: the sentence says no action is required and the label is optional wording, while the
// action constant (the JSON contract) is unchanged.
func TestTooManyRightsReadsAsOptional(t *testing.T) {
	for _, kind := range []string{KindSQL, KindRedis, KindMongo} {
		res := Build(kind, ReasonTooManyRights, "")
		if res.NextStep.Label != "Optional: use a sign-in that can only read" {
			t.Fatalf("%s: label = %q", kind, res.NextStep.Label)
		}
		if res.NextStep.Action != ActionChangeSaved {
			t.Fatalf("%s: action = %q, want %q", kind, res.NextStep.Action, ActionChangeSaved)
		}
		if !strings.Contains(res.Plain, "only a warning") || !strings.Contains(res.Plain, "No action is required.") {
			t.Fatalf("%s: plain = %q", kind, res.Plain)
		}
	}
}
