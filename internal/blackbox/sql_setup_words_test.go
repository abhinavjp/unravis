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
	if !ok || !strings.Contains(s, "only a warning") || strings.Contains(s, "Nothing was saved") {
		t.Fatalf("sentence = %q", s)
	}
}
