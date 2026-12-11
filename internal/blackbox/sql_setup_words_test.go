package blackbox

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

// Every SQL setup stage has its own fixed sentence: what failed, why, and what to do. No sentence is the generic
// fallback, none carries a raw error, a path under a user profile, a secret value or a format leftover.
func TestEverySQLStageHasASpecificSentenceWithAFix(t *testing.T) {
	generic, ok := SQLStageWords("helper-result")
	if !ok {
		t.Fatal("no fallback sentence")
	}
	fixWords := regexp.MustCompile(`(?i)\b(Run|Set|Select|Reinstall|Use|Free|Check|Close|Enter|Verify|Pass|Type|Install|Open|Retry)\b`)
	userPath := regexp.MustCompile(`(?i)([\\/]users[\\/]|[A-Z]:\\|%[a-z]+%|appdata)`)
	if len(sqlStageWords) < 30 {
		t.Fatalf("only %d stage sentences", len(sqlStageWords))
	}
	for stage, words := range sqlStageWords {
		if stage != "helper-result" && words == generic {
			t.Errorf("%s: carries the generic sentence", stage)
		}
		if strings.TrimSpace(words) == "" || !strings.HasSuffix(words, ".") {
			t.Errorf("%s: not a sentence: %q", stage, words)
		}
		if !fixWords.MatchString(words) {
			t.Errorf("%s: names no fix: %q", stage, words)
		}
		if strings.Contains(words, "%") || strings.Contains(words, "{") || strings.Contains(words, "<nil>") {
			t.Errorf("%s: a format leftover: %q", stage, words)
		}
		if userPath.MatchString(words) {
			t.Errorf("%s: a path under a profile: %q", stage, words)
		}
		if regexp.MustCompile(`(?i)password\s*[=:]\s*\S`).MatchString(words) {
			t.Errorf("%s: carries a password value: %q", stage, words)
		}
	}
}

// SQLStageError keeps the raw cause out of the person-facing message on every stage.
func TestSQLStageErrorNeverCarriesTheCause(t *testing.T) {
	cause := errors.New(`open C:\Users\bob\secret.key: password=hunter2 access denied`)
	for stage, words := range sqlStageWords {
		err := SQLStageError(stage, cause)
		var ie *InstallError
		if !errors.As(err, &ie) || ie.Stage != stage || ie.Message != words {
			t.Fatalf("%s: %+v", stage, err)
		}
		if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "bob") {
			t.Errorf("%s: the cause reached the message: %q", stage, err.Error())
		}
	}
}

// The new rc.90 wide-rights wording names what the user can do and says Unravis only reads (SQL and Mongo are tested in
// their own packages; this keeps the Mongo owner sentence in step).
func TestMongoTooWideSentenceIsAWarning(t *testing.T) {
	s, ok := MongoReasonWords("mongo-role-too-wide")
	if !ok || !strings.Contains(s, "On this version the login is accepted and saved; on an older version run the command again after updating.") || strings.Contains(s, "Nothing was saved") || strings.Contains(s, "only a warning") {
		t.Fatalf("sentence = %q", s)
	}
}

// SQLConfigError keeps the reasons every surface reported before the stage sentences: a validation problem is "invalid-config"
// (the probe port only adds its stage), anything else is returned untouched with its own reason.
func TestSQLConfigErrorKeepsTheOldReasons(t *testing.T) {
	bad := Default()
	bad.Port = 0
	var ie *InstallError
	err := SQLConfigError(bad.Validate())
	if !errors.As(err, &ie) || ie.Reason != "invalid-config" || ie.Stage != "config-invalid" {
		t.Fatalf("validation = %#v", err)
	}
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatal("the cause is lost")
	}
	probe := SQLConfigError(invalidf(`"probe.port" must be 1 to 65535`))
	if !errors.As(probe, &ie) || ie.Reason != "invalid-config" || ie.Stage != "probe-port" {
		t.Fatalf("probe port = %#v", probe)
	}
	unreadable := errors.New("open blackbox.json: access is denied")
	if got := SQLConfigError(unreadable); got != unreadable {
		t.Fatalf("a non-validation error was rewritten: %#v", got)
	}
	if SQLConfigError(nil) != nil {
		t.Fatal("nil became an error")
	}
}
