package querytext

import (
	"math/rand"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestLiteralsBecomeQuestionMarksAndShapeStays(t *testing.T) {
	got := Scrub("SELECT TOP 10 name, 'a''b' AS x FROM [dbo].[Orders] WHERE id = 42 AND ref = N'ZX-9' AND p = 0xDEADBEEF AND r = 3.5e-2 AND c = @p1", 0)
	want := "SELECT TOP ? name, ? AS x FROM [dbo].[Orders] WHERE id = ? AND ref = ? AND p = ? AND r = ? AND c = @p1"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestNumbersInsideNamesStay(t *testing.T) {
	if got := Scrub("SELECT col1, t2.x FROM tbl3 JOIN [a 1] ON 1=1", 0); got != "SELECT col1, t2.x FROM tbl3 JOIN [a 1] ON ?=?" {
		t.Fatal(got)
	}
}

func TestCommentsAreDroppedAndUnclosedFailsClosed(t *testing.T) {
	if got := Scrub("SELECT 1 -- note: use hunter2\nFROM t /* also x */ WHERE a=1", 0); strings.Contains(got, "hunter2") || strings.Contains(got, "note") || strings.Contains(got, "also") {
		t.Fatal(got)
	}
	if got := Scrub("SELECT a FROM t /* never closed SELECT secretvalue", 0); strings.Contains(got, "never") || strings.Contains(got, "secretvalue") {
		t.Fatal(got)
	}
	if got := Scrub("SELECT a FROM t WHERE b = 'never closed tail", 0); strings.Contains(got, "tail") {
		t.Fatal(got)
	}
}

func TestCredentialStatementsAreWithheld(t *testing.T) {
	for _, q := range []string{
		"CREATE LOGIN bob WITH PASSWORD = 'x'",
		"alter login sa with pwd='x'",
		"EXEC sp_addlinkedsrvlogin 'srv','false',NULL,'u','p'",
		"SELECT * FROM OPENROWSET('SQLNCLI','Server=a;Trusted_Connection=yes;','select 1')",
		"CREATE CERTIFICATE c WITH SUBJECT='x'",
		"EXECUTE AS USER = 'dbo'",
		"SELECT token FROM sessions",
	} {
		if got := Scrub(q, 0); got != Withheld {
			t.Errorf("%q -> %q", q, got)
		}
	}
}

func TestSecretscrubIsASecondNet(t *testing.T) {
	// A key=value form that is not a literal still goes through the shared scrubber.
	if got := Scrub("EXEC p @conn = Server=a;Pwd=hunter2;Db=b", 0); strings.Contains(got, "hunter2") {
		t.Fatal(got)
	}
}

func TestSizeCapIsInCharactersAndNeverSplitsARune(t *testing.T) {
	long := "SELECT " + strings.Repeat("é, ", 400) + "x FROM t"
	got := Scrub(long, 100)
	if utf8.RuneCountInString(got) > 100 || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("%d %q", utf8.RuneCountInString(got), got)
	}
	if got := Scrub(strings.Repeat("a ", 3000), 99999); utf8.RuneCountInString(got) > MaxMaxChars {
		t.Fatal("cap above the maximum")
	}
	if got := Scrub(strings.Repeat("a ", 300), 5); utf8.RuneCountInString(got) > MinMaxChars {
		t.Fatal("cap below the minimum was not raised")
	}
}

func TestBlankAndHugeInput(t *testing.T) {
	if Scrub("  \n\t ", 0) != "" {
		t.Fatal("blank")
	}
	if got := Scrub(strings.Repeat("SELECT 1; ", 100000), 0); len(got) > 4*MaxMaxChars {
		t.Fatal("huge input not bounded")
	}
}

func TestInvalidUTF8Survives(t *testing.T) {
	if got := Scrub("SELECT \xff\xfe FROM t", 0); !utf8.ValidString(got) {
		t.Fatalf("%q", got)
	}
}

func FuzzScrub(f *testing.F) {
	for _, s := range []string{"SELECT 1", "'", "/*", "--", "[", "0x", "N'a", "\"", "1e+", "a" + strings.Repeat("'", 50)} {
		f.Add(s)
	}
	for _, s := range []string{"/* /* a */ don't */ 1", "/* /* a */ [ */ x", "EXEC u bob, x", "$12.50", "12AB34", "[a@b]", "[x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := Scrub(s, 200)
		if !utf8.ValidString(got) || utf8.RuneCountInString(got) > 200 {
			t.Fatalf("bad output for %q: %q", s, got)
		}
	})
}

// Inputs from the security review of the first version. Each one leaked before.
func TestReviewRegressions(t *testing.T) {
	leaks := map[string][]string{
		"/* /* note */ don't */ SELECT * FROM t WHERE c = 'alice@example.com' AND n = 'John Smith' AND z = 'x'": {"alice", "John", "Smith", "don"},
		"/* /* x */ call Alice Smith at home */ 1":                                                              {"Alice", "Smith", "home"},
		"SELECT [x FROM t WHERE ssn='123-45-6789'":                                                              {"123-45", "ssn"},
		"/* /* a */ [ */ SELECT * FROM t WHERE ssn = '123-45-6789'":                                             {"123-45"},
		"EXEC dbo.usp_SignIn bob, Hunter2":                                                                      {"bob", "Hunter2"},
		"EXEC dbo.usp_Find @email = alice, @code = Zx9Q":                                                        {"alice", "Zx9Q"},
		"EXEC sp_setapprole r, Hunter2":                                                                         {"Hunter2"},
		"EXEC sp_addapprole r, Hunter2":                                                                         {"Hunter2"},
		"SELECT * FROM t WHERE amount = $12.50":                                                                 {"$12", "12", "50"},
		"SELECT [alice@example.com], [John@x] FROM t":                                                           {"alice@", "John@"},
		"SELECT * FROM (SELECT 1 a) p PIVOT (MAX(a) FOR d IN ([2024-01-01]))":                                   {"2024"},
		"CREATE  LOGIN [corp\\bob] FROM WINDOWS":                                                                {"corp", "bob"},
		"CREATE/**/LOGIN [corp\\bob] FROM WINDOWS":                                                              {"corp", "bob"},
		"EXECUTE\nAS LOGIN = 'sa'":                                                                              {"sa"},
		"SELECT 12AB34":                                                                                         {"AB34", "12"},
		"EXEC usp one; SELECT 1; EXEC usp @a = 1, two":                                                          {"two"},
	}
	for in, bad := range leaks {
		got := Scrub(in, 0)
		for _, b := range bad {
			if strings.Contains(got, b) {
				t.Errorf("%q leaks %q: %q", in, b, got)
			}
		}
	}
}

// What stays readable: ordinary calls, names and the shape of a query.
func TestOrdinaryTextStaysReadable(t *testing.T) {
	cases := map[string]string{
		"EXEC dbo.usp_Find @email = 'a@b.c', @n = 5, @out = @x OUTPUT": "EXEC dbo.usp_Find @email = ?, @n = ?, @out = @x OUTPUT",
		"EXEC @rc = dbo.usp_Do @a = DEFAULT, @b = NULL":                "EXEC @rc = dbo.usp_Do @a = DEFAULT, @b = NULL",
		"SELECT * FROM [Order Details] WHERE OrderID = 10248":          "SELECT * FROM [Order Details] WHERE OrderID = ?",
		"SELECT amount FROM t WHERE c = $-3.5 AND x = 'y'":             "SELECT amount FROM t WHERE c = ? AND x = ?",
		"/* outer /* inner */ still outer */ SELECT 1":                 "SELECT ?",
	}
	for in, want := range cases {
		if got := Scrub(in, 0); got != want {
			t.Errorf("%q\n got  %q\n want %q", in, got, want)
		}
	}
}

// Second review: procedure calls without EXEC, a variable that holds the procedure name, bracketed and parenthesised arguments, and a ; inside a name.
func TestSecondReviewRegressions(t *testing.T) {
	leaks := map[string][]string{
		"usp_SignIn bob, Hunter2":                    {"bob", "Hunter2"},
		"dbo.usp_SignIn @user = bob, @pin = Hunter2": {"bob", "Hunter2"},
		"EXEC usp @p = N'x'; usp2 bob":               {"bob"},
		"EXEC @proc Hunter2":                         {"Hunter2"},
		"EXEC usp [Hunter2]":                         {"Hunter2"},
		"EXEC usp [a;b], Hunter2":                    {"Hunter2"},
		"EXEC usp @a = [;] , @b = Hunter2":           {"Hunter2"},
		"EXEC usp @p = (Hunter2)":                    {"Hunter2"},
		"EXEC @rc = @proc bob, Hunter2":              {"bob", "Hunter2"},
		"SELECT 1; usp_SignIn bob":                   {"bob"},
	}
	for in, bad := range leaks {
		got := Scrub(in, 0)
		for _, b := range bad {
			if strings.Contains(got, b) {
				t.Errorf("%q leaks %q: %q", in, b, got)
			}
		}
	}
	keep := map[string]string{
		"SELECT * FROM [Order Details] WHERE a = 1; SELECT 2": "SELECT * FROM [Order Details] WHERE a = ?; SELECT ?",
		"EXEC @rc = [dbo].[usp_Do] @a = (?), @b = @c OUT":     "EXEC @rc = [dbo].[usp_Do] @a = (?), @b = @c OUT",
		"EXEC @proc @a = 1":                      "EXEC @proc @a = ?",
		"(SELECT 1) UNION (SELECT 2)":            "(SELECT ?) UNION (SELECT ?)",
		"WITH c AS (SELECT 1 a) SELECT a FROM c": "WITH c AS (SELECT ? a) SELECT a FROM c",
	}
	for in, want := range keep {
		if got := Scrub(in, 0); got != want {
			t.Errorf("%q\n got  %q\n want %q", in, got, want)
		}
	}
}

// Third review (all low): blocks, unreserved words as procedure names, invisible separators, account names.
func TestThirdReviewRegressions(t *testing.T) {
	leaks := map[string][]string{
		"BEGIN usp bob END":                {"bob"},
		"IF 1=1 SELECT 1 ELSE usp bob":     {"bob"},
		"BEGIN TRY usp bob END TRY":        {"bob"},
		"next bob, Hunter2":                {"bob", "Hunter2"},
		"count bob":                        {"bob"},
		"EXEC usp\u200bHunter2":            {"Hunter2"},
		"usp\u200bHunter2":                 {"Hunter2"},
		"GRANT SELECT ON t TO [corp\\bob]": {"corp", "bob"},
	}
	for in, bad := range leaks {
		got := Scrub(in, 0)
		for _, b := range bad {
			if strings.Contains(got, b) {
				t.Errorf("%q leaks %q: %q", in, b, got)
			}
		}
	}
	if got := Scrub("BEGIN TRANSACTION t1; SELECT 1; COMMIT", 0); got != "BEGIN TRANSACTION t1; SELECT ?; COMMIT" {
		t.Errorf("ordinary block text changed: %q", got)
	}
}

// A -- comment ends at its line break: what follows on the next line is kept.
func TestScrubLineCommentEndsAtLineBreak(t *testing.T) {
	got := Scrub("SELECT a -- note\nFROM t WHERE x = 1", 2000)
	if got != "SELECT a FROM t WHERE x = ?" {
		t.Errorf("got %q", got)
	}
	got = Scrub("SELECT a -- note\r\nFROM t WHERE x = 1", 2000)
	if got != "SELECT a FROM t WHERE x = ?" {
		t.Errorf("CRLF: got %q", got)
	}
}

// A bracketed name holding a space or a quote may be a person name (a pivot column): it is masked.
func TestScrubMasksBracketedPersonNames(t *testing.T) {
	got := Scrub("SELECT a FROM t PIVOT (SUM(x) FOR emp IN ([Alice Smith], [O'Brien], [Bob])) p", 2000)
	for _, bad := range []string{"Alice", "Smith", "Brien"} {
		if strings.Contains(got, bad) {
			t.Errorf("name %q kept in %q", bad, got)
		}
	}
}

// BL-1211 H10 security review: a call glued to the text before it, and a hex value continued over a line with a backslash.
func TestBL1211ReviewScrubGaps(t *testing.T) {
	for _, in := range []string{
		"IF (@a = 1)EXEC usp Smith",
		"IF @a = 'x'EXEC usp Smith",
		"IF (@a = 1)ELSE EXEC usp Smith",
		"WHILE (@a < 2)EXECUTE dbo.[usp] Smith",
	} {
		if got := Scrub(in, 0); got != Withheld {
			t.Errorf("Scrub(%q) = %q, want withheld", in, got)
		}
	}
	for _, in := range []string{
		"SELECT c FROM t WHERE h = 0x4142\\\nDEADBEEF AND k = 1",
		"SELECT c FROM t WHERE h = 0x4142\\\r\nDEAD\\\nBEEF AND k = 1",
		"SELECT c FROM t WHERE h = 0x\\\nDEADBEEF AND k = 1",
	} {
		if got := Scrub(in, 0); got != Withheld { // was kept as ?: joining the lines can hide the start of the next word from later masking
			t.Errorf("Scrub(%q) = %q, want withheld", in, got)
		}
	}
}

// BL-1211 H10 second security review: words before an EXEC are a call of their own (glued to it or not), and text the older rules
// withheld stays withheld.
func TestBL1211WordsBeforeExecAreJudged(t *testing.T) {
	for _, in := range []string{
		"usp_login Hunter2, 'x'EXEC usp2 'y'",
		"usp_login Hunter2, 'x' EXEC usp2 'y'",
		"dbo.usp_login [Hunter2], N'x'EXECUTE dbo.usp2 @a",
		"dbo.usp_login [Hunter2], N'x' EXECUTE dbo.usp2 @a",
		"usp_login Hunter2, (1)EXEC usp2",
		"usp_login Hunter2, (1) EXEC usp2",
		"SELECT 1; usp_login Hunter2, 'x' EXEC usp2 'y'",
		"BEGIN usp_login Hunter2 END EXEC usp2 'y'",
		// Every half is clean on its own, but these were always withheld.
		"EXEC a 'x' EXEC b 'y'",
		"usp @a, 'x'EXEC usp2 @b",
		"EXEC('x')EXEC usp @a",
		"EXEC usp 'x'@a",
	} {
		if got := Scrub(in, 0); got != Withheld {
			t.Errorf("Scrub(%q) = %q, want withheld", in, got)
		}
	}
	for in, want := range map[string]string{
		"SELECT 1 EXEC usp 'y'":               "SELECT ? EXEC usp ?",
		"DECLARE @a int EXEC usp @a OUTPUT":   "DECLARE @a int EXEC usp @a OUTPUT",
		"INSERT INTO t EXEC dbo.usp @p = 'y'": "INSERT INTO t EXEC dbo.usp @p = ?",
	} {
		if got := Scrub(in, 0); got != want {
			t.Errorf("Scrub(%q) = %q, want %q", in, got, want)
		}
	}
}

// A statement with very many branches is judged in one pass: the time used to double with each branch.
func TestBL1211ManyBranchesAreLinear(t *testing.T) {
	const branches = 1000
	clean := "SELECT CASE" + strings.Repeat(" WHEN @a = 1 THEN 2", branches) + " ELSE 3 END"
	for name, c := range map[string]struct {
		in       string
		withheld bool
	}{
		"clean":                {clean, false},
		"bad call at the end":  {clean + " EXEC usp Smith", true},
		"bad call in a branch": {clean + " IF @a = 1 SELECT 1 ELSE usp Smith", true},
		"nested blocks":        {strings.Repeat("BEGIN TRY ", branches) + "SELECT 1", false},
	} {
		done := make(chan string, 1)
		go func() { done <- Scrub(c.in, 0) }()
		select {
		case got := <-done:
			if (got == Withheld) != c.withheld {
				t.Errorf("%s: got %q, want withheld = %v", name, got, c.withheld)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: %d branches not judged in 10 s", name, branches)
		}
	}
}

// A backslash that continues a hex value must not swallow the start of the next word (0x1\ + EXEC read as 0x1E + XEC).
func TestBL1211HexContinuationHidesNoWord(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n", "\r"} {
		for _, in := range []string{
			"IF @x = 0x1\\" + nl + "EXEC usp Smith",
			"IF @x = 0x\\" + nl + "EXECUTE usp Smith",
			"IF @x = 0x1\\" + nl + "ELSE usp Smith",
			"IF @x = 0x1\\" + nl + "BEGIN usp Smith END",
			"IF @x = 0x1\\" + nl + "CREATE/**/LOGIN bob",
			"EXEC usp 0x1\\" + nl + "DEAD",
			// Joined, these lost the start of a secret's name, of IN, or of the next value, and the rest was kept.
			"SELECT 0x1\\" + nl + "AccountKey=abcdef123456",
			"SELECT 0x1\\" + nl + "IN ([John Smith])",
			"SELECT 0x1\\" + nl + "0xDEADBEEF",
			"SELECT 0x1\\" + nl + "12Hunter2",
		} {
			if got := Scrub(in, 0); got != Withheld {
				t.Errorf("Scrub(%q) = %q, want withheld", in, got)
			}
		}
	}
}

// oldBadCall is the judgement of one statement as it was before BL-1211, kept only to compare: what it withholds must stay withheld.
func oldBadCall(stmt []string) bool {
	if len(stmt) == 0 {
		return false
	}
	for k, t := range stmt[:len(stmt)-1] {
		switch strings.ToLower(t) {
		case "begin", "else", "then", "try", "catch":
			if oldBadCall(stmt[k+1:]) {
				return true
			}
		}
	}
	var rest []string
	for k, t := range stmt {
		if l := strings.ToLower(t); l == "exec" || l == "execute" {
			rest = stmt[k+1:]
			break
		}
	}
	if rest == nil {
		first := strings.ToLower(stmt[0])
		if callKeywords[first] || strings.ContainsAny(first[:1], "(@?#-") {
			return false
		}
		rest = stmt
	}
	if len(rest) >= 2 && strings.HasPrefix(rest[0], "@") && rest[1] == "=" {
		rest = rest[2:]
	}
	if len(rest) <= 1 {
		return false
	}
	for _, t := range rest[1:] {
		l := strings.ToLower(t)
		if t == "?" || t == "=" || strings.HasPrefix(t, "@") || onlyParens(t) ||
			l == "default" || l == "null" || l == "output" || l == "out" || l == "readonly" || l == "with" {
			continue
		}
		return true
	}
	return false
}

// Random statements: nothing the older judgement withheld, with either way of splitting glued words, is released now.
func TestBL1211NeverLooserThanBefore(t *testing.T) {
	words := []string{"usp", "Hunter2", "[Hunter2]", "?", "(?)", "EXEC", "execute", "BEGIN", "END", "ELSE", "THEN", "TRY", "@a", "=", ",", ";",
		"WITH", "OUT", "SELECT", "IF", "#t", "-"}
	rnd := rand.New(rand.NewSource(1211)) //nolint:gosec // a fixed seed, so a failure repeats; not a secret
	withheldBefore := 0
	for n := 0; n < 200000; n++ {
		var b strings.Builder
		for k := 1 + rnd.Intn(10); k > 0; k-- {
			b.WriteString(words[rnd.Intn(len(words))])
			if rnd.Intn(3) > 0 {
				b.WriteByte(' ')
			}
		}
		s := b.String()
		old := false
		for _, split := range []bool{false, true} {
			var stmt []string
			for _, tok := range append(callTokens(s, split), ";") {
				if tok != ";" {
					stmt = append(stmt, tok)
					continue
				}
				old = old || oldBadCall(stmt)
				stmt = nil
			}
		}
		if !old {
			continue
		}
		withheldBefore++
		if !execBareArgs(s) {
			t.Fatalf("%q was withheld and is now released", s)
		}
	}
	if withheldBefore < 1000 {
		t.Fatalf("only %d random statements were withheld before: the comparison shows nothing", withheldBefore)
	}
}

// A statement with many CASE arms (normal in real plan caches, SQL Server's own included) must be judged at once. The check once
// recursed on the rest of the statement at every THEN and ELSE, so its time doubled with each arm and the SQL service never
// finished the sample (found by the container verification, 2026-12-23).
func TestManyCaseArmsAreJudgedAtOnce(t *testing.T) {
	stmt := "SELECT CASE " + strings.Repeat("WHEN a = 1 THEN 2 ELSE 3 END, CASE ", 120) + "WHEN a = 1 THEN 2 END FROM t"
	done := make(chan string, 1)
	go func() { done <- Scrub(stmt, MaxMaxChars) }()
	select {
	case got := <-done:
		if got == "" || got == Withheld {
			t.Fatalf("an ordinary CASE statement gave %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Scrub did not finish: the procedure-call check is not linear in the CASE arms")
	}
	// The pieces after BEGIN, ELSE and THEN are still judged: a call with a bare word behind many of them is withheld.
	for _, word := range []string{"BEGIN", "ELSE", "THEN", "TRY", "CATCH"} {
		hidden := strings.Repeat("IF @a = 1 "+word+" ", 40) + "EXEC usp bob, Hunter2"
		if got := Scrub(hidden, MaxMaxChars); got != Withheld {
			t.Fatalf("a bare-word call behind %s was kept: %q", word, got)
		}
	}
}

// BL-1211: a statement full of branch words is judged in one pass, so it cannot stall the recorder. 64 KiB took over 6 s before.
func TestBL1211BranchWordsStayFast(t *testing.T) {
	for _, word := range []string{"ELSE ", "BEGIN ", "THEN @a = "} {
		in := strings.Repeat(word, 64*1024/len(word))
		start := time.Now()
		Scrub(in, MaxMaxChars)
		if took := time.Since(start); took > time.Second {
			t.Errorf("Scrub of 64 KiB of %q took %v", word, took)
		}
	}
}
