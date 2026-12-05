package sourcelist

import (
	"fmt"
	"strings"
	"testing"
)

// winok: pure functions, no files, no sleeps.

// A name that fails the source-name rule is blanked by the entry check, so no caller can echo it: only a validated name is ever shown.
func TestInvalidNameIsBlankedAndNeverEchoed(t *testing.T) {
	for _, name := range []string{"mongodb://reader:" + sentinel + "@h", "Bad Name " + sentinel, strings.Repeat("a", 60) + sentinel, "ab\x01" + sentinel} {
		got, problem := ValidateEntry(Entry{Name: name, Connection: "c", Database: "d", Collection: "x"})
		if problem == "" || got.Name != "" || strings.Contains(problem, sentinel) {
			t.Errorf("name %.12q: kept %q, problem %q", name, got.Name, problem)
		}
	}
}

const sentinel = "S3NTINEL-pa55w0rd-value"

func mustParse(t *testing.T, doc string) []Row {
	t.Helper()
	rows, ferr := Parse([]byte(doc))
	if ferr != nil {
		t.Fatalf("Parse refused a good file: %v", ferr)
	}
	return rows
}

func TestParseAcceptsBothShapes(t *testing.T) {
	entry := `{"name":"norfolk-live","connection":"Norfolk prod","database":"audit","collection":"requests"}`
	for _, doc := range []string{"[" + entry + "]", `{"sources":[` + entry + `]}`, "\xef\xbb\xbf[" + entry + "]"} {
		rows := mustParse(t, doc)
		if len(rows) != 1 || rows[0].Problem != "" || rows[0].Entry.Name != "norfolk-live" || rows[0].Entry.Kind != KindMongo || rows[0].Pos != 1 {
			t.Fatalf("rows = %+v", rows)
		}
	}
}

func TestPasswordLikeKeyRejectsTheWholeFileAndNeverEchoesTheValue(t *testing.T) {
	keys := []string{"password", "Password", "db_password", "dbPassword", "pass-word", "passwd", "pwd", "secret", "clientSecret", "token", "apiToken",
		"api_key", "apiKey", "privateKey", "credentials", "authorization", "uri", "url", "dsn", "connectionString", "connection-string", "key"}
	for _, key := range keys {
		for _, doc := range []string{
			fmt.Sprintf(`[{"name":"norfolk-live","connection":"c","database":"d","collection":"x","%s":%q}]`, key, sentinel),
			fmt.Sprintf(`{"sources":[{"name":"norfolk-live","connection":"c","database":"d","collection":"x"}],"%s":%q}`, key, sentinel),
			fmt.Sprintf(`[{"name":"norfolk-live","connection":"c","database":"d","collection":"x","extra":{"deep":[{"%s":%q}]}}]`, key, sentinel),
		} {
			rows, ferr := Parse([]byte(doc))
			if ferr == nil || ferr.Code != CodeSecretField || rows != nil {
				t.Fatalf("key %q: file was not rejected: %v %v", key, rows, ferr)
			}
			if strings.Contains(ferr.Message, sentinel) || strings.Contains(ferr.Error(), sentinel) {
				t.Fatalf("key %q: the value reached the error: %s", key, ferr.Message)
			}
			if strings.Contains(ferr.Message, key) && SecretWord(key) != strings.ToLower(key) {
				t.Fatalf("key %q: the key text reached the error: %s", key, ferr.Message)
			}
		}
	}
}

func TestOrdinaryKeysAreNotSecretLike(t *testing.T) {
	for _, key := range []string{"name", "kind", "connection", "database", "collection", "label", "sources", "pos", "apply", "entries", "tags", "notes"} {
		if w := SecretWord(key); w != "" {
			t.Fatalf("%q matched %q", key, w)
		}
	}
}

// F2: look-alike letters, full-width letters and the wider word list all refuse the whole file, with a fixed word and no key text or value.
func TestLookAlikeAndWiderSecretKeysRejectTheWholeFile(t *testing.T) {
	keys := []string{"pаssword", "ｐａｓｓｗｏｒｄ", "mongoUri", "connectionUri", "dbPwd", "sslKey", "tlsCertificateKeyFile",
		"username", "host", "jwt", "cookie", "hostname", "user", "accessToken", "n\u200bame", "аpi", "caCert"}
	for _, key := range keys {
		doc := `[{"name":"norfolk-live","connection":"c","database":"d","collection":"x","` + key + `":"` + sentinel + `"}]`
		rows, ferr := Parse([]byte(doc))
		if ferr == nil || ferr.Code != CodeSecretField || rows != nil {
			t.Fatalf("key %q: file was not rejected: %v %v", key, rows, ferr)
		}
		if strings.Contains(ferr.Message, sentinel) {
			t.Fatalf("key %q: the value reached the error", key)
		}
		if SecretWord(key) == "" {
			t.Fatalf("key %q: no word", key)
		}
	}
	for _, key := range []string{"pаssword", "\u200b"} {
		if SecretWord(key) != WordNonASCII {
			t.Fatalf("%q: %q", key, SecretWord(key))
		}
	}
}

func TestAddressInTheConnectionFieldIsRefusedAndBlanked(t *testing.T) {
	for _, v := range []string{"mongodb://user:" + sentinel + "@host/db", "mongodb+srv://h", "user:" + sentinel + "@host", "ftp://x"} {
		rows := mustParse(t, fmt.Sprintf(`[{"name":"norfolk-live","connection":%q,"database":"d","collection":"x"}]`, v))
		if rows[0].Problem != ProblemConnection || rows[0].Entry.Connection != "" {
			t.Fatalf("%q: %+v", v, rows[0])
		}
		if strings.Contains(rows[0].Problem, sentinel) {
			t.Fatal("the value reached the problem text")
		}
	}
}

func TestUnknownFieldMakesOnlyThatEntryInvalidAndDropsTheValue(t *testing.T) {
	rows := mustParse(t, fmt.Sprintf(`[{"name":"one-one","connection":"c","database":"d","collection":"x","note":%q,"port":27017},
		{"name":"two-two","connection":"c","database":"d","collection":"y"}]`, sentinel))
	if rows[0].Problem == "" || strings.Contains(rows[0].Problem, sentinel) || rows[0].Problem != "" && strings.Contains(rows[0].Problem, "note") {
		t.Fatalf("row 1: %+v", rows[0])
	}
	if rows[1].Problem != "" {
		t.Fatalf("one bad entry must not stop the next: %+v", rows[1])
	}
}

// F3: the database and the label are text that is saved and shown, so an address, a user@host pair or a forbidden character is an
// entry problem, and the value is blanked and never in the problem text.
func TestDatabaseAndLabelRefuseAddressesAndForbiddenCharacters(t *testing.T) {
	good := Entry{Name: "norfolk-live", Connection: "c", Database: "payroll_audit-2", Collection: "x", Label: "Norfolk (live) 2026"}
	if _, p := ValidateEntry(good); p != "" {
		t.Fatalf("a good entry was refused: %s", p)
	}
	for _, db := range []string{"mongodb://u:" + sentinel + "@h/x", "u:" + sentinel + "@h", "a.b", "a/b", `a\b`, `a"b`, "a$b", "a*b", "a<b", "a>b", "a:b", "a|b", "a?b", "a@b", "a b"} {
		e := good
		e.Database = db
		out, p := ValidateEntry(e)
		if p != ProblemDatabase || out.Database != "" || strings.Contains(p, sentinel) {
			t.Fatalf("database %q: %q %+v", db, p, out)
		}
	}
	for _, label := range []string{"mongodb://u:" + sentinel + "@h/x", "u:" + sentinel + "@h", "https://example.test/x"} {
		e := good
		e.Label = label
		out, p := ValidateEntry(e)
		if p != ProblemLabel || out.Label != "" || strings.Contains(p, sentinel) {
			t.Fatalf("label %q: %q %+v", label, p, out)
		}
	}
}

func TestEntryProblems(t *testing.T) {
	good := Entry{Name: "norfolk-live", Connection: "c", Database: "d", Collection: "x"}
	cases := []struct {
		name string
		edit func(*Entry)
		want string
	}{
		{"missing name", func(e *Entry) { e.Name = "" }, ProblemName},
		{"upper case name", func(e *Entry) { e.Name = "Norfolk" }, ProblemName},
		{"reserved name", func(e *Entry) { e.Name = "admin" }, ProblemName},
		{"short name", func(e *Entry) { e.Name = "ab" }, ProblemName},
		{"kind", func(e *Entry) { e.Kind = "sqlserver" }, ProblemKind},
		{"no connection", func(e *Entry) { e.Connection = "" }, ProblemConnection},
		{"long connection", func(e *Entry) { e.Connection = strings.Repeat("c", 121) }, ProblemConnection},
		{"no database", func(e *Entry) { e.Database = " " }, ProblemDatabase},
		{"no collection", func(e *Entry) { e.Collection = "" }, ProblemCollection},
		{"slash collection", func(e *Entry) { e.Collection = "a/b" }, ProblemCollection},
		{"backslash collection", func(e *Entry) { e.Collection = `a\b` }, ProblemCollection},
		{"long label", func(e *Entry) { e.Label = strings.Repeat("l", 101) }, ProblemLabel},
		{"control char", func(e *Entry) { e.Label = "a\x07b" }, ProblemText},
	}
	for _, c := range cases {
		e := good
		c.edit(&e)
		if _, got := ValidateEntry(e); got != c.want {
			t.Errorf("%s: problem = %q, want %q", c.name, got, c.want)
		}
	}
	if cleaned, p := ValidateEntry(good); p != "" || cleaned.Kind != KindMongo {
		t.Fatalf("good entry: %+v %q", cleaned, p)
	}
}

func TestBlankedFieldsKeepOnlyWhatPassed(t *testing.T) {
	cleaned, p := ValidateEntry(Entry{Name: "Bad Name", Connection: "c", Database: "d", Collection: "x"})
	if p == "" || cleaned.Name != "" || cleaned.Connection != "c" {
		t.Fatalf("%+v %q", cleaned, p)
	}
}

func TestDuplicateNameAndDuplicateTargetInOneFile(t *testing.T) {
	rows := mustParse(t, `[
		{"name":"one-one","connection":"c","database":"d","collection":"x"},
		{"name":"one-one","connection":"c","database":"d","collection":"y"},
		{"name":"two-two","connection":"c","database":"d","collection":"x"},
		{"name":"three-three","connection":"c","database":"d","collection":"z"}]`)
	want := []string{"", ProblemDupName, ProblemDupTarget, ""}
	for i, w := range want {
		if rows[i].Problem != w {
			t.Errorf("row %d problem = %q, want %q", i+1, rows[i].Problem, w)
		}
	}
}

func TestFileLevelRefusals(t *testing.T) {
	big := "[" + strings.Repeat(`{"name":"abc"},`, MaxEntries) + `{"name":"abc"}]`
	for doc, code := range map[string]string{
		``:                                  CodeBadFile,
		`not json`:                          CodeBadFile,
		`[]`:                                CodeEmpty,
		`{"sources":[]}`:                    CodeEmpty,
		`{"other":[{}]}`:                    CodeBadFile,
		`{"sources":[{}],"more":1}`:         CodeBadFile,
		`"text"`:                            CodeBadFile,
		`[{"name":"abc"}] trailing`:         CodeBadFile,
		`[{"name":"abc","name":"abd"}]`:     CodeBadFile,
		`[{"name":"abc","Name":"abd"}]`:     CodeBadFile,
		`[[[[[[[[[[1]]]]]]]]]]`:             CodeBadFile,
		big:                                 CodeTooMany,
		strings.Repeat(" ", MaxFileBytes+1): CodeBadFile,
	} {
		rows, ferr := Parse([]byte(doc))
		if ferr == nil || ferr.Code != code || rows != nil {
			t.Errorf("%.30q: got %v %v, want code %s", doc, rows, ferr, code)
		}
	}
}

func TestNonTextValueAndNonObjectEntryAreProblemsNotFileErrors(t *testing.T) {
	rows := mustParse(t, `[{"name":5,"connection":"c","database":"d","collection":"x"}, 7, {"name":"okay-one","connection":"c","database":"d","collection":"x"}]`)
	if rows[0].Problem == "" || rows[1].Problem != entryNotAnObj || rows[2].Problem != "" {
		t.Fatalf("%+v", rows)
	}
}

func TestNoProblemTextEverCarriesAFieldValue(t *testing.T) {
	// Every field carries the sentinel in a way that fails validation; no problem text may show it.
	bad := Entry{Name: sentinel + " UPPER", Kind: sentinel, Connection: "mongodb://u:" + sentinel + "@h", Database: strings.Repeat(sentinel, 20), Collection: sentinel + "/x", Label: strings.Repeat(sentinel, 20)}
	if _, p := ValidateEntry(bad); p == "" || strings.Contains(p, sentinel) {
		t.Fatalf("problem = %q", p)
	}
	for _, p := range []string{ProblemName, ProblemKind, ProblemConnection, ProblemDatabase, ProblemCollection, ProblemLabel, ProblemText, ProblemDupName, ProblemDupTarget} {
		if strings.Contains(p, sentinel) {
			t.Fatal("constant problem text carries the sentinel")
		}
	}
}
