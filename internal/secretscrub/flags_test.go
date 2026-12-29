package secretscrub

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/testcpu"
)

func TestMaskFlags(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"long option", `mysql -u root --password hunter2 -h db`, `mysql -u root --password [hidden] -h db`},
		{"api key and token", `app.exe --api-key hunter2 --token zz9 --verbose`, `app.exe --api-key [hidden] --token [hidden] --verbose`},
		{"slash option", `app.exe /password hunter2 /p keep`, `app.exe /password [hidden] /p keep`},
		{"quoted value with a space", `app --password "hun ter2" --x`, `app --password "[hidden]" --x`},
		{"single quoted", `app --secret 'a b' --x`, `app --secret '[hidden]' --x`},
		{"quote never closed", `app --password "a b c`, `app --password "[hidden]`},
		{"sqlcmd -P", `sqlcmd -S srv -U sa -P hunter2 -Q "select 1"`, `sqlcmd -S srv -U sa -P [hidden] -Q "select 1"`},
		{"sqlcmd by path", `C:\Program Files\x\SQLCMD.EXE -P "hun ter2" -d x`, `C:\Program Files\x\SQLCMD.EXE -P "[hidden]" -d x`},
		{"mysql attached", `mysql -phunter2 -h db`, `mysql -p[hidden] -h db`},
		{"mysql attached, quoted", `mysql -p"hunter2" -h db`, `mysql -p"[hidden]" -h db`},
		{"redis", `redis-cli -a hunter2 -h x`, `redis-cli -a [hidden] -h x`},
		{"mongo", `mongosh -u a -p hunter2 host`, `mongosh -u a -p [hidden] host`},
		{"curl user", `curl -u bob:hunter2 https://x`, `curl -u bob:[hidden] https://x`},
		{"curl long user", `curl --user bob:hunter2 https://x`, `curl --user bob:[hidden] https://x`},
		{"tool on the first line only", "x --password a\nsqlcmd\nnext -P keep", "x --password [hidden]\nsqlcmd\nnext -P keep"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Mask(tc.in, rm); got != tc.want {
				t.Fatalf("\n in: %s\ngot: %s\nwant: %s", tc.in, got, tc.want)
			}
		})
	}
}

func TestMaskFlagsLeavesOrdinaryCommands(t *testing.T) {
	for _, in := range []string{
		`psql -p 5432 -h x`,
		`mysql -p -h db`,
		`app --password --verbose`,
		`app --password`,
		`psql --no-password dbname`,
		`ls -P x --skip-token y`,
		`app --password-file /etc/p --token-file /etc/t`,
		`git commit -m "fix: password reset" --amend`,
		`a - password b -- token`,
		`tar -xzf a.tgz -C /tmp`,
		`curl -u bob https://x`,
		`curl -s https://x/a:b`,
		`mongosh -p`,
		`https://example.com/a/-password/x`,
	} {
		if got := Mask(in, rm); got != in {
			t.Errorf("ordinary command changed:\n in: %s\ngot: %s", in, got)
		}
	}
}

func TestMaskFlagsHostileInputIsFast(t *testing.T) {
	for name, in := range map[string]string{
		"many options":       strings.Repeat("--password ", 200000),
		"many short options": "sqlcmd " + strings.Repeat("-P ", 400000),
		"open quotes":        strings.Repeat(`--token "a `, 100000),
		"tool names":         strings.Repeat("mysql ", 300000) + "-pX",
		"long word":          "--password " + strings.Repeat("a", 4<<20),
		"slashes":            strings.Repeat("/a", 1<<20),
		"json arrays":        strings.Repeat(`["--password","`, 200000),
		"tags":               strings.Repeat("<Arg>--token ", 200000),
		"secure strings":     strings.Repeat("ConvertTo-SecureString '", 200000),
		"pipes":              strings.Repeat("a|sqlcmd -P ", 200000),
	} {
		t.Run(name, func(t *testing.T) {
			if d := testcpu.Of(t, func() { _ = Mask(in, rm) }); d > hostileInputLimit {
				t.Fatalf("%s: %s for %d bytes", name, d, len(in))
			}
		})
	}
}

func TestMaskFlagsLeavesPathsAndJSON(t *testing.T) {
	for _, in := range []string{
		`<PasswordPolicy>8</PasswordPolicy> /usr/lib/password-store/foo.go {"pass_count": 3}`,
		`/etc/token/x.conf loaded`,
		`C:/secrets/password.txt read`,
		`see /password/reset page`,
	} {
		if got := Mask(in, rm); got != in {
			t.Errorf("changed:\n in: %s\ngot: %s", in, got)
		}
	}
}

func TestMaskFlagsMySQLAttachedWithMarks(t *testing.T) {
	in := `mysql -pa:b=c -h db`
	if got, want := Mask(in, rm), `mysql -p[hidden] -h db`; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMaskFlagsRandomInputNeverPanics(t *testing.T) {
	pieces := []string{"--password", "-P", "-p", "-pX", "-a", "-u", "--user", "/token", "--api-key", "sqlcmd", "mysql", "redis-cli", "mongosh", "curl", "x", "a:b", `"`, "'", " ", "\t", "\n", "=", ":", "-", "--", "/", `\`, "(", "--no-password", "[", "]", "{", "}", ",", "<Arg>", "</Arg>", "ConvertTo-SecureString", "-AsPlainText", "|", "&&", ";", "-sSu", "--user=a:b", "/RP", "schtasks", "-w", "ldapsearch", "(", ")", "$true"}
	seed := uint32(777)
	next := func(n int) int { seed = seed*1664525 + 1013904223; return int(seed>>8) % n }
	for round := 0; round < 4000; round++ {
		var b strings.Builder
		for k := 0; k < 3+next(40); k++ {
			b.WriteString(pieces[next(len(pieces))])
			if next(3) > 0 {
				b.WriteByte(' ')
			}
		}
		in := b.String()
		out := Mask(in, rm)
		if len(out) > len(in)+len(rm)*(len(in)/2+1) {
			t.Fatalf("output grew too much for %q: %q", in, out)
		}
	}
}

// Review of PR 208, round 1.
func TestMaskFlagsReviewFindings(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"one dash, long name (PowerShell, Go flag)", `Invoke-Sqlcmd -Server x -Password hunter2 -Query q`, `Invoke-Sqlcmd -Server x -Password [hidden] -Query q`},
		{"one dash token", `unravis.exe -token hunter2 -v`, `unravis.exe -token [hidden] -v`},
		{"sqlcmd attached", `sqlcmd -S x -Phunter2 -d db`, `sqlcmd -S x -P[hidden] -d db`},
		{"bcp attached", `bcp t out f -U sa -Phunter2`, `bcp t out f -U sa -P[hidden]`},
		{"redis attached", `redis-cli -ahunter2 -h x`, `redis-cli -a[hidden] -h x`},
		{"curl attached", `curl -ubob:hunter2 https://x`, `curl -ubob:[hidden] https://x`},
		{"mysql attached with a space in quotes", `mysql -p"hun ter2" -h db`, `mysql -p"[hidden]" -h db`},
		{"sqlcmd slash form", `sqlcmd /S srv /U sa /P hunter2 /d db`, `sqlcmd /S srv /U sa /P [hidden] /d db`},
		{"backslash continuation", "sqlcmd -S x \\\n  -P hunter2", "sqlcmd -S x \\\n  -P [hidden]"},
		{"powershell backtick continuation", "sqlcmd -S x `\n  -P hunter2", "sqlcmd -S x `\n  -P [hidden]"},
		{"cmd caret continuation", "sqlcmd -S x ^\r\n  -P hunter2", "sqlcmd -S x ^\r\n  -P [hidden]"},
		{"comma-wrapped short option", "sqlcmd -P,\n-P hunter2", "sqlcmd -P,\n-P [hidden]"},
		{"comma-wrapped short option with space", "sqlcmd -P, \r\n  -P hunter2", "sqlcmd -P, \r\n  -P [hidden]"},
		// Wrapped lists where a value or a quoted item stands before the comma: the tool must stay in force (review of #271).
		{"comma after a value", "sqlcmd -S host,\n-P hunter2", "sqlcmd -S host,\n-P [hidden]"},
		{"comma after a value, CRLF", "sqlcmd -S host,\r\n-P hunter2", "sqlcmd -S host,\r\n-P [hidden]"},
		{"comma after an earlier password", "sqlcmd -P x,\n-P hunter2", "sqlcmd -P [hidden]\n-P [hidden]"},
		{"quoted array wrapped after a comma", "[\"sqlcmd\",\"-S\",\"db\",\n \"-P\",\"hunter2\"]", "[\"sqlcmd\",\"-S\",\"db\",\n \"-P\",\"[hidden]\"]"},
		{"YAML flow list wrapped after a comma", "command: [sqlcmd, -S, db,\n  -P, hunter2]", "command: [sqlcmd, -S, db,\n  -P, [hidden]]"},
		{"value on the line after a backslash", "app --password \\\n  hunter2 --x", "app --password \\\n  [hidden] --x"},
		{"tool in markdown code", "run `sqlcmd -S x -P hunter2` now", "run `sqlcmd -S x -P [hidden]` now"},
		{"tool in a subshell", `x=$(mysql -phunter2 -e q)`, `x=$(mysql -p[hidden] -e q)`},
		{"JSON argument array", `"Args": ["--password", "hunter2", "--x"]`, `"Args": ["--password", "[hidden]", "--x"]`},
		{"JSON argument array, no spaces", `["app","--token","hunter2"]`, `["app","--token","[hidden]"]`},
		{"YAML block argument list", "args:\n  - --password\n  - hunter2\n  - --x", "args:\n  - --password\n  - [hidden]\n  - --x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Mask(tc.in, rm); got != tc.want {
				t.Fatalf("\n in: %q\ngot: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestMaskFlagsReviewKeepsOrdinaryText(t *testing.T) {
	for _, in := range []string{
		`"POST /token HTTP/1.1" 200 12`,
		`GET /secret HTTP/2 200`,
		"mysql -e q; find . -perm 644",
		"curl https://x | grep -u foo:bar",
		"mysql -e q && ls -pa",
		"sqlcmd -S x\nfind -perm 644",
		"sqlcmd -S x\n-P 1433",
	} {
		if got := Mask(in, rm); got != in {
			t.Errorf("changed:\n in: %q\ngot: %q", in, got)
		}
	}
}

func TestMaskFlagsFailsClosedOverBudget(t *testing.T) {
	old := workFactor
	workFactor = 0
	defer func() { workFactor = old }()
	in := strings.Repeat("abc def\n", 20000) + "sqlcmd -S x -U sa -P hunter2\n"
	if out := Mask(in, rm); strings.Contains(out, "hunter2") {
		t.Fatal("over budget, a command line secret survived")
	}
}

// Review of PR 208, round 2.
func TestMaskFlagsReview2Findings(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"JSON array, no spaces", `"Args":["--password","hunter2"]`, `"Args":["--password","[hidden]"]`},
		{"JSON array, pretty printed", "\"Args\": [\n    \"--password\",\n    \"hunter2\",\n    \"--x\"\n]", "\"Args\": [\n    \"--password\",\n    \"[hidden]\",\n    \"--x\"\n]"},
		{"command line inside a JSON string", `{"cmd":"sqlcmd -P hunter2","pid":4}`, `{"cmd":"sqlcmd -P [hidden]","pid":4}`},
		{"unquoted value keeps the quote", `{"CommandLine":"app.exe --token abc","Pid":4}`, `{"CommandLine":"app.exe --token [hidden]","Pid":4}`},
		{"logfmt keeps the quote", `msg="app --token abc" level=info`, `msg="app --token [hidden]" level=info`},
		{"secure string in a parameter", `New-ADUser -AccountPassword (ConvertTo-SecureString "hunter2" -AsPlainText -Force) -Name x`, `New-ADUser -AccountPassword (ConvertTo-SecureString "[hidden]" -AsPlainText -Force) -Name x`},
		{"bare secure string", `$p = ConvertTo-SecureString 'hunter2' -AsPlainText -Force`, `$p = ConvertTo-SecureString '[hidden]' -AsPlainText -Force`},
		{"secure string -String", `ConvertTo-SecureString -String "hunter2" -AsPlainText`, `ConvertTo-SecureString -String "[hidden]" -AsPlainText`},
		{"keytool storepass", `keytool -importcert -storepass hunter2 -keypass k2`, `keytool -importcert -storepass [hidden] -keypass [hidden]`},
		{"openssl passin", `openssl rsa -in k -passin pass:hunter2`, `openssl rsa -in k -passin [hidden]`},
		{"cmdkey colon form", `cmdkey /add:srv /user:bob /pass:hunter2`, `cmdkey /add:srv /user:bob /pass:[hidden]`},
		{"redis --pass", `redis-cli --pass hunter2 -h x`, `redis-cli --pass [hidden] -h x`},
		{"sshpass", `sshpass -p hunter2 ssh bob@h`, `sshpass -p [hidden] ssh bob@h`},
		{"psexec", `psexec \\srv -u bob -p hunter2 cmd`, `psexec \\srv -u bob -p [hidden] cmd`},
		{"ldapsearch", `ldapsearch -x -D cn=a -w hunter2 -b dc=x`, `ldapsearch -x -D cn=a -w [hidden] -b dc=x`},
		{"schtasks", `schtasks /Create /RU bob /RP hunter2 /TN t`, `schtasks /Create /RU bob /RP [hidden] /TN t`},
		{"curl cluster", `curl -sSu bob:hunter2 https://x`, `curl -sSu bob:[hidden] https://x`},
		{"curl --user=", `curl --user=bob:hunter2 https://x`, `curl --user=bob:[hidden] https://x`},
		{"tool after a pipe, no spaces", `q|sqlcmd -P hunter2`, `q|sqlcmd -P [hidden]`},
		{"tool after &&", `a&&mysql -phunter2`, `a&&mysql -p[hidden]`},
		{"XML argument", `<Arg>--password hunter2</Arg>`, `<Arg>--password [hidden]</Arg>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Mask(tc.in, rm); got != tc.want {
				t.Fatalf("\n in: %q\ngot: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestMaskFlagsReview2KeepsProseAndParameters(t *testing.T) {
	for _, in := range []string{
		"See /token for details",
		"Use --password to set the login",
		"| --token | string | the API token |",
		"location /token {",
		"New-ADUser -TokenLifetime 3600 -PasswordNeverExpires $true -Name x",
		"vault --secret-store vault1",
		"app -Password $true",
		"app --password-policy strict -MinPasswordLength 12",
	} {
		if got := Mask(in, rm); got != in {
			t.Errorf("changed:\n in: %q\ngot: %q", in, got)
		}
	}
}

// Review of PR 208, round 3.
func TestMaskFlagsReview3Findings(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"JSON-escaped quotes around the value", `{"CommandLine":"sqlcmd -S x -P \"hunter2\""}`, `{"CommandLine":"sqlcmd -S x -P \"[hidden]\""}`},
		{"JSON-escaped quotes with a space", `{"CommandLine":"app --password \"hun ter2\" --x"}`, `{"CommandLine":"app --password \"[hidden]\" --x"}`},
		{"escaped quote after the value", `{"CommandLine":"cmd /c \"sqlcmd -S x -P hunter2\"","Pid":4}`, `{"CommandLine":"cmd /c \"sqlcmd -S x -P [hidden]\"","Pid":4}`},
		{"mysql attached, escaped quotes", `{"c":"mysql -p\"hunter2\" -h x"}`, `{"c":"mysql -p\"[hidden]\" -h x"}`},
		{"colon form keeps the JSON", `{"CommandLine":"cmdkey /add:srv /user:bob /pass:hunter2","Pid":4}`, `{"CommandLine":"cmdkey /add:srv /user:bob /pass:[hidden]","Pid":4}`},
		{"keytool colon in an array", `["keytool","-storepass:hunter2"]`, `["keytool","-storepass:[hidden]"]`},
		{"curl --user= in JSON", `{"c":"curl --user=bob:hunter2","p":1}`, `{"c":"curl --user=bob:[hidden]","p":1}`},
		{"docker login", `docker login -u bob -p hunter2 reg.io`, `docker login -u bob -p [hidden] reg.io`},
		{"az login", `az login -u x -p hunter2`, `az login -u x -p [hidden]`},
		{"helm registry login", `helm registry login reg.io -u bob -p hunter2`, `helm registry login reg.io -u bob -p [hidden]`},
		{"subshell keeps the bracket", `x=$(mysql -uroot -phunter2)`, `x=$(mysql -uroot -p[hidden])`},
		{"secure string in a JSON array", `["ConvertTo-SecureString","hunter2","-AsPlainText"]`, `["ConvertTo-SecureString","[hidden]","-AsPlainText"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Mask(tc.in, rm); got != tc.want {
				t.Fatalf("\n in: %q\ngot: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
	for _, in := range []string{`docker run -p 8080:80 nginx`, `docker ps -p x`, `az group list`} {
		if got := Mask(in, rm); got != in {
			t.Errorf("changed:\n in: %q\ngot: %q", in, got)
		}
	}
}

// A command line inside valid JSON must come out as valid JSON, whatever it holds (Sysmon, docker inspect, Kubernetes args).
func TestMaskFlagsKeepsJSONValid(t *testing.T) {
	cmds := []string{
		`sqlcmd -S x -U sa -P hunter2 -Q "select 1"`, `cmd /c "sqlcmd -S x -P hunter2"`, `mysql -phunter2`, `mysql -p"hun ter2" -h x`,
		`app --password hunter2`, `app --password "a b" --x`, `cmdkey /add:srv /user:bob /pass:hunter2`, `keytool -storepass:hunter2`,
		`curl --user=bob:hunter2 https://x`, `curl -u bob:hunter2 https://x`, `docker login -p hunter2`, `x=$(mysql -phunter2)`,
		`powershell -c "ConvertTo-SecureString 'hunter2' -AsPlainText"`, `app --token`, `app --token \`, `app -P`, `sqlcmd -P "`,
	}
	for _, c := range cmds {
		for _, doc := range []any{
			map[string]any{"CommandLine": c, "Pid": 4},
			[]string{"a", c, "b"},
			map[string]any{"Args": strings.Fields(c)},
		} {
			in, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			out := Mask(string(in), rm)
			var back any
			if err := json.Unmarshal([]byte(out), &back); err != nil {
				t.Errorf("not valid JSON any more:\n in: %s\nout: %s\nerr: %v", in, out, err)
			}
			if strings.Contains(out, "hunter2") {
				t.Errorf("secret survived:\n in: %s\nout: %s", in, out)
			}
		}
	}
}

// WO17-F04: the tools whose spaced short option is read (sshpass, psexec, docker login, mongo tools, ldap tools) also take the value
// attached to the letter; those forms were left in the text.
func TestMaskFlagsAttachedShortOptions(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`sshpass -phunter2 ssh host`, `sshpass -p[hidden] ssh host`},
		{`sshpass -p'hunter2' ssh host`, `sshpass -p'[hidden]' ssh host`},
		{`mongosh -u u -phunter2 --host h`, `mongosh -u u -p[hidden] --host h`},
		{`mongodump -u u -phunter2`, `mongodump -u u -p[hidden]`},
		{`docker login -u u -phunter2 reg`, `docker login -u u -p[hidden] reg`},
		{`ldapsearch -x -D cn=a -whunter2 -b dc=x`, `ldapsearch -x -D cn=a -w[hidden] -b dc=x`},
		// The wrapper's own password stays masked when it also runs a program, before or after other options.
		{`sshpass -e -phunter2 ssh -p2222 h`, `sshpass -e -p[hidden] ssh -p2222 h`},
		{`sshpass -p hunter2 ssh -p 2222 h`, `sshpass -p [hidden] ssh -p 2222 h`},
		{`sshpass -f pw -phunter2 ssh h`, `sshpass -f pw -p[hidden] ssh h`},
		{`psexec \\h1,h2 -u bob -p hunter2 cmd`, `psexec \\h1,h2 -u bob -p [hidden] cmd`},
		{`psexec @hosts.txt -u bob -phunter2 cmd`, `psexec @hosts.txt -u bob -p[hidden] cmd`},
		{`sshpass -p hunter2 mysql -uroot -phunter3`, `sshpass -p [hidden] mysql -uroot -p[hidden]`},
		{`docker run --name mongo img mongosh -u u -phunter2`, `docker run --name mongo img mongosh -u u -p[hidden]`},
		// More database and LDAP tools.
		{`mysqlimport -uroot -phunter2 db f.csv`, `mysqlimport -uroot -p[hidden] db f.csv`},
		{`mysqlcheck -uroot -phunter2 --all-databases`, `mysqlcheck -uroot -p[hidden] --all-databases`},
		{`mariadb-admin.exe -uroot -phunter2 status`, `mariadb-admin.exe -uroot -p[hidden] status`},
		{`mongofiles -u u -p hunter2 list`, `mongofiles -u u -p [hidden] list`},
		{`mongostat -u u -phunter2`, `mongostat -u u -p[hidden]`},
		{`ldapcompare -x -D cn=a -w hunter2 cn=b uid:x`, `ldapcompare -x -D cn=a -w [hidden] cn=b uid:x`},
		{`ldapmodrdn -x -D cn=a -whunter2 cn=b cn=c`, `ldapmodrdn -x -D cn=a -w[hidden] cn=b cn=c`},
		{`ldappasswd -x -D cn=a -w hunter1 -a hunter2 -s hunter3 uid=b`, `ldappasswd -x -D cn=a -w [hidden] -a [hidden] -s [hidden] uid=b`},
		{`ldappasswd -x -ahunter2 -shunter3 uid=b`, `ldappasswd -x -a[hidden] -s[hidden] uid=b`},
	} {
		if got := Mask(tc.in, rm); got != tc.want {
			t.Errorf("\n in: %s\ngot: %s\nwant: %s", tc.in, got, tc.want)
		}
	}
	// A port attached to "-p" stays where no tool reads "-p" as a password: also the program that sshpass or psexec runs, and a
	// container named after a tool.
	for _, in := range []string{`ssh -p2222 host`, `psql -p5432 -h x`, `docker run -p80:80 img`, `ldapsearch -W -x`,
		`sshpass -e ssh -p2222 h`, `sshpass -f pw rsync -prv -e "ssh -p2222" a b`, `sshpass -e /usr/bin/ssh -p2222 h`,
		`sshpass -d 3 cp -pr a b`, `sshpass -e ps -p1234`,
		`docker run --name mongo -p27017:27017 img`, `docker run --name=mongo -p27017:27017 img`} {
		if got := Mask(in, rm); got != in {
			t.Errorf("changed %q to %q", in, got)
		}
	}
}

// Second review of the wrapper scope: inputs where the scope ended too early and showed the wrapper's password, which develop hid.
// Until the wrapper's own password source has been read, its "-p" is a password to the end of the command.
func TestMaskFlagsWrapperScopeFailsClosed(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		// A quoted value with spaces on a wrapper option.
		{`psexec \\h -w "C:\Program Files\App" -u u -p hunter2 cmd`, `psexec \\h -w "C:\Program Files\App" -u u -p [hidden] cmd`},
		{`psexec \\h -u u -w "C:\Program Files\App" -p hunter2 cmd`, `psexec \\h -u u -w "C:\Program Files\App" -p [hidden] cmd`},
		{`psexec \\h -u "DOMAIN\John Smith" -p hunter2 cmd`, `psexec \\h -u "DOMAIN\John Smith" -p [hidden] cmd`},
		{`psexec \\h -u 'a b' -p hunter2 cmd`, `psexec \\h -u 'a b' -p [hidden] cmd`},
		{`psexec \\h -r "my svc" -u u -p hunter2 cmd`, `psexec \\h -r "my svc" -u u -p [hidden] cmd`},
		{`sshpass -P "Enter passphrase" -p hunter2 ssh h`, `sshpass -P "Enter passphrase" -p [hidden] ssh h`},
		{`sshpass -f "/my dir/pw" -p hunter2 ssh h`, `sshpass -f "/my dir/pw" -p [hidden] ssh h`},
		// psexec -i takes a session number only when one follows; -g takes a value.
		{`psexec \\h -i -u u -p hunter2 cmd`, `psexec \\h -i -u u -p [hidden] cmd`},
		{`psexec \\h -i 1 -u u -p hunter2 cmd`, `psexec \\h -i 1 -u u -p [hidden] cmd`},
		{`Start-Process psexec -ArgumentList '-i -u u -p hunter2 \\h cmd'`, `Start-Process psexec -ArgumentList '-i -u u -p [hidden] \\h cmd'`},
		{`psexec \\h -u u -g 1 -p hunter2 cmd`, `psexec \\h -u u -g 1 -p [hidden] cmd`},
		// An option the pass does not know, or a program before the wrapper's password: "-p" stays a password (more masking).
		{`psexec \\h -x val -u u -p hunter2 cmd`, `psexec \\h -x val -u u -p [hidden] cmd`},
		{`psexec \\srv -u bob -s ping -p2 x`, `psexec \\srv -u bob -s ping -p[hidden] x`},
		{`psexec \\h -u u -priority -p hunter2 cmd`, `psexec \\h -u u -p[hidden] -p [hidden] cmd`},
		// Options that take no value do not hide the program after them.
		{`firejail --noprofile mysql -phunter2`, `firejail --noprofile mysql -p[hidden]`},
		{`foo --rename mysql -phunter2`, `foo --rename mysql -p[hidden]`},
		{`foo --no-hostname mysql -phunter2`, `foo --no-hostname mysql -p[hidden]`},
		{`foo --profile mysql -phunter2`, `foo --profile mysql -p[hidden]`},
		{`foo --valid mysql -phunter2`, `foo --valid mysql -p[hidden]`},
		{`docker run --restore mysql -phunter2`, `docker run --restore mysql -p[hidden]`},
		// The wrapper's password, then the program: later tools in the same command are still read.
		{`sshpass -p hunter2 ssh host`, `sshpass -p [hidden] ssh host`},
		{`sshpass -phunter2 ssh -p2222 h`, `sshpass -p[hidden] ssh -p2222 h`},
		{`sshpass -e ssh h mysql -phunter2`, `sshpass -e ssh h mysql -p[hidden]`},
		{`psexec \\h -u u -p hunter2 -i 2 ping -p2 x`, `psexec \\h -u u -p [hidden] -i 2 ping -p2 x`},
		// More MySQL and MariaDB tools.
		{`mariadb-import -uroot -phunter2 db f.csv`, `mariadb-import -uroot -p[hidden] db f.csv`},
		{`mariadb-check -uroot -phunter2 db`, `mariadb-check -uroot -p[hidden] db`},
		{`mysqlbinlog -uroot -phunter2 bin.0001`, `mysqlbinlog -uroot -p[hidden] bin.0001`},
		{`mysqlslap -uroot -phunter2 -c 10`, `mysqlslap -uroot -p[hidden] -c 10`},
		{`mysqlsh -uroot -phunter2`, `mysqlsh -uroot -p[hidden]`},
		{`mariadb-show -uroot -phunter2`, `mariadb-show -uroot -p[hidden]`},
		{`mariadb-binlog -uroot -phunter2 bin.0001`, `mariadb-binlog -uroot -p[hidden] bin.0001`},
		{`mariadb-slap -uroot -phunter2`, `mariadb-slap -uroot -p[hidden]`},
		{`mariadb-upgrade -uroot -phunter2`, `mariadb-upgrade -uroot -p[hidden]`},
		{`mysql_upgrade -uroot -phunter2`, `mysql_upgrade -uroot -p[hidden]`},
	} {
		if got := Mask(tc.in, rm); got != tc.want {
			t.Errorf("\n in: %s\ngot: %s\nwant: %s", tc.in, got, tc.want)
		}
		var c Carry
		if got := c.Line(tc.in, rm); strings.Contains(got, "hunter2") {
			t.Errorf("Carry let the password through: %s", got)
		}
	}
	// The program's own options stay once the wrapper's password has been read, and a container named after a tool stays.
	for _, in := range []string{`sshpass -e ssh -p2222 h`, `sshpass -f pw rsync -prv -e "ssh -p2222" a b`, `sshpass -d 3 cp -pr a b`,
		`sshpass -f "/my dir/pw" ssh -p2222 h`, `docker run --name mongo -p27017:27017 img`,
		`docker run --name=mongo -p27017:27017 img`, `docker run --hostname mongo -p27017:27017 img`} {
		if got := Mask(in, rm); got != in {
			t.Errorf("changed %q to %q", in, got)
		}
		var c Carry
		if got := c.Line(in, rm); got != in {
			t.Errorf("Carry changed %q to %q", in, got)
		}
	}
}
