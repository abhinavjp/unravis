package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

// BL-1040: The long form wins for each alias, in both argument orders.
func TestBL1040ShortFlagPrecedence(t *testing.T) {
	cert, _ := bl1040CAPEM(t)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, []byte(cert), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, order := range []string{"long first", "short first"} {
		flags := func(long, short []string) []string {
			if order == "short first" {
				return slices.Concat(short, long)
			}
			return slices.Concat(long, short)
		}
		t.Run("Mongo/"+order, func(t *testing.T) {
			r, path, _ := redisRig(t, credJSON("alice", "mongo-password"))
			check := &mongoCall{}
			r.d.mongoCheck = check.fn
			args := flags(
				[]string{"--mongo-address", mongoAddr, "--mongo-tls", "custom", "--mongo-ca-file", ca},
				[]string{"-a", "invalid-address", "-t", "insecure", "-c", "missing.pem"},
			)
			code, out, errs := r.do(append([]string{"set-mongo-credentials", "--config", path, "--credential-stdin", "--json"}, args...)...)
			if code != exitOK || check.n != 1 || check.addr != mongoAddr || check.tl != (tlsChoice{Mode: "custom", CA: cert}) {
				t.Fatalf("Mongo did not use the long options: %d %s %s", code, out, errs)
			}
		})
		for _, verb := range []string{"set-redis-password", "set-redis-tls"} {
			t.Run(verb+"/"+order, func(t *testing.T) {
				r, path, dir := redisRig(t, "redis-password")
				check := &tlsCheckCall{}
				probe := &probeCall{}
				r.d.redisCheckTLS, r.d.redisProbe = check.fn, probe.fn
				args := flags(
					[]string{"--redis-tls", "custom", "--redis-ca-file", ca, "--redis-server-name", "redis.example.test"},
					[]string{"-t", "insecure", "-c", "missing.pem", "-n", "other.example.test"},
				)
				code, out, errs := r.do(append([]string{verb, "--config", path, "--json"}, args...)...)
				got, found, err := bbredis.LoadTLS(dir, testSealer{})
				want := bbredis.TLSSettings{Mode: "custom", CACert: cert, ServerName: "redis.example.test"}
				if code != exitOK || !found || err != nil || got != want {
					t.Fatalf("Redis did not save the long options: %d %s %s, load error %v", code, out, errs, err)
				}
				if check.n+probe.n != 1 {
					t.Fatal("expected one Redis check")
				}
			})
		}
	}
}

// BL-1040: An empty long value still takes precedence over its short form.
func TestBL1040ExplicitEmptyLongFlag(t *testing.T) {
	cert, _ := bl1040CAPEM(t)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, []byte(cert), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, verb, reason string
		flags              []string
	}{
		{"Mongo address", "set-mongo-credentials", reasonMongoAddress, []string{"--mongo-address=", "-a", mongoAddr}},
		{"Mongo CA", "set-mongo-credentials", reasonMongoCAFile, []string{"-a", mongoAddr, "-t", "custom", "-c", ca, "--mongo-ca-file="}},
		{"Redis CA", "set-redis-tls", reasonRedisCAFile, []string{"-t", "custom", "-n", "redis.example.test", "--redis-ca-file=", "-c", ca}},
		{"Redis server name", "set-redis-tls", reasonRedisTLSMode, []string{"-t", "system", "-n", "redis.example.test", "--redis-server-name="}},
		{"Redis TLS mode", "set-redis-tls", reasonRedisTLSMode, []string{"--redis-tls=", "-t", "insecure"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, path, dir := redisRig(t, credJSON("alice", "mongo-password"))
			check, probe := &mongoCall{}, &probeCall{}
			r.d.mongoCheck, r.d.redisProbe = check.fn, probe.fn
			code, out, errs := r.do(append([]string{tc.verb, "--config", path, "--json"}, tc.flags...)...)
			if code != exitFail || !strings.Contains(out, `"reason":"`+tc.reason+`"`) {
				t.Fatalf("want refusal with %s, got %d %s %s", tc.reason, code, out, errs)
			}
			if check.n != 0 || probe.n != 0 || bbredis.HasTLS(dir) || bbmongo.HasCredential(mongoDir(r, path)) {
				t.Fatal("the command tested or saved a setting")
			}
		})
	}
}

// BL-1040: An explicitly empty short TLS mode must preserve the saved file.
func TestBL1040EmptyShortRedisTLSLeavesSavedSetting(t *testing.T) {
	r, path, dir := redisRig(t, "")
	args := []string{"set-redis-tls", "--config", path, "--json", "--skip-test"}
	if code, out, errs := r.do(append(args, "-t", "insecure")...); code != exitOK {
		t.Fatalf("seed TLS: %d %s %s", code, out, errs)
	}
	before := bbredis.TLSSnapshot(dir)
	if len(before) == 0 {
		t.Fatal("missing seeded TLS setting")
	}
	code, out, errs := r.do(append(args, "-t=")...)
	if code != exitFail || !strings.Contains(out, reasonRedisTLSMode) || !bytes.Equal(before, bbredis.TLSSnapshot(dir)) {
		t.Fatalf("empty TLS mode should fail without changing the setting: %d %s %s", code, out, errs)
	}
}

// BL-1040: Only the credential and TLS setters accept their designated aliases.
func TestBL1040ShortFlagScope(t *testing.T) {
	allowed := map[string]string{"set-mongo-credentials": "atc", "set-redis-password": "atcn", "set-redis-tls": "tcn"}
	verbs := append(helpVerbs(), "help", "--version", "config show", "config set", "config validate", "config history", "config rollback")
	for _, verb := range verbs {
		if verb == "config" {
			continue // each config subcommand is tested separately
		}
		for _, short := range []string{"a", "t", "c", "n"} {
			if strings.Contains(allowed[verb], short) {
				continue
			}
			t.Run(verb+"/"+short, func(t *testing.T) {
				r := newRig(t)
				if verb == "stop" {
					r.svc.state = blackbox.SvcRunning
				} else {
					r.svc.state = blackbox.SvcStopped
				}
				before := r.svc.state
				for _, flagArgs := range [][]string{{"-" + short, "value"}, {"-" + short + "="}, {"-" + short}} {
					code, out, errs := r.do(append(strings.Fields(verb), flagArgs...)...)
					if code != exitUsage || out != "" || errs != verb+" does not take -"+short+"\n" {
						t.Fatalf("want usage error, got %d %q %q", code, out, errs)
					}
					if r.svc.state != before || len(r.svc.calls) != 0 {
						t.Fatal("the command acted on the service")
					}
				}
			})
		}
	}
}

// BL-1040: The Mongo example runs from the console with a full Windows path.
func TestBL1040ConsoleHelpExamples(t *testing.T) {
	r := newRig(t)
	for _, verb := range []string{"set-mongo-credentials", "set-redis-tls"} {
		code, out, errs := r.do("help", verb)
		if code != exitOK || !strings.Contains(out, `C:\certs\ca.pem`) || strings.Contains(out, `C:ca.pem`) {
			t.Fatalf("%s: %d %s %s", verb, code, out, errs)
		}
	}
	_, mongo, _ := r.do("help", "set-mongo-credentials")
	if !strings.Contains(mongo, "console prompts for the user and") ||
		!strings.HasSuffix(strings.TrimSpace(mongo), `-t custom -c C:\certs\ca.pem`) {
		t.Fatal("Mongo help lacks the console example")
	}
	_, redis, _ := r.do("help", "set-redis-password")
	for _, want := range []string{"--redis-tls (-t)", "--redis-ca-file (-c)", "--redis-server-name (-n)"} {
		if !strings.Contains(redis, want) {
			t.Errorf("Redis help lacks %q", want)
		}
	}
}

func swapMongoConsoleLine(t *testing.T, read func(string, int) ([]byte, error)) {
	t.Helper()
	old := promptLine
	promptLine = read
	t.Cleanup(func() { promptLine = old })
}

// BL-1040: A console login uses the echoed user prompt and hidden password prompt, then the usual sealed save.
func TestBL1040MongoConsoleSavesSealedCredentials(t *testing.T) {
	const user, password = "console-user-marker", " console-password-marker "
	rawUser, rawPassword := []byte(user), []byte(password)
	var prompts []string
	read := func(raw []byte) func(string, int) ([]byte, error) {
		return func(text string, limit int) ([]byte, error) {
			if limit != 256 {
				t.Errorf("prompt limit = %d, want 256 bytes", limit)
			}
			prompts = append(prompts, text)
			return raw, nil
		}
	}
	swapMongoConsoleLine(t, read(rawUser))
	swapConsole(t, true, read(rawPassword))
	r, path, _ := redisRig(t, "")
	r.d.stdin = nil
	check := &mongoCall{mech: mechSHA256}
	r.d.mongoCheck = check.fn
	cert, _ := bl1040CAPEM(t)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, []byte(cert), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs := r.do("set-mongo-credentials", "--config", path, "-a", mongoAddr, "-t", "custom", "-c", ca, "--json")
	if code != exitOK || !strings.Contains(out, `"saved":true`) {
		t.Fatalf("console login was not saved, exit %d", code)
	}
	if !slices.Equal(prompts, []string{"Mongo user: ", "Mongo password: "}) {
		t.Errorf("unexpected prompts %q", prompts)
	}
	if check.n != 1 || check.user != user || check.pass != password || check.tl != (tlsChoice{Mode: "custom", CA: cert}) {
		t.Error("the check did not receive the prompt answers and TLS flags")
	}
	dir := mongoDir(r, path)
	got, found, err := bbmongo.LoadCredential(dir, testSealer{})
	if err != nil || !found || got.User != user || got.Password != password || !got.TLS || got.TLSMode != "custom" || got.CACert != cert {
		t.Error("could not load the expected sealed login")
	}
	sealed, err := os.ReadFile(filepath.Join(dir, bbmongo.CredentialFile)) //nolint:gosec // test file
	if err != nil || strings.Contains(string(sealed)+out+errs, user) || strings.Contains(string(sealed)+out+errs, password) {
		t.Error("sealed file missing or a credential appeared in plaintext")
	}
	if !bytes.Equal(rawUser, make([]byte, len(rawUser))) || !bytes.Equal(rawPassword, make([]byte, len(rawPassword))) {
		t.Error("prompt buffers were not wiped")
	}
}

// BL-1040: Prompt errors and invalid input produce a fixed refusal without saving credentials.
func TestBL1040MongoConsoleRefusals(t *testing.T) {
	promptErr := errors.New("private prompt error")
	for _, tc := range []struct {
		name, user, password, reason string
		userErr, passErr             error
		console                      bool
	}{
		{name: "user prompt error", user: "user-marker", userErr: promptErr, console: true, reason: reasonMongoInvalid},
		{name: "password prompt error", user: "user-marker", password: "pass-marker", passErr: promptErr, console: true, reason: reasonMongoInvalid},
		{name: "overlong user", user: strings.Repeat("u", 129), password: "pass-marker", console: true, reason: reasonMongoUserInvalid},
		{name: "overlong password", user: "user-marker", password: strings.Repeat("p", 257), console: true, reason: reasonMongoInvalid},
		{name: "non-console", reason: reasonMongoInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rawUser, rawPassword := []byte(tc.user), []byte(tc.password)
			swapMongoConsoleLine(t, func(string, int) ([]byte, error) {
				if !tc.console {
					t.Fatal("prompted for a user without a console")
				}
				return rawUser, tc.userErr
			})
			swapConsole(t, tc.console, func(string, int) ([]byte, error) {
				if !tc.console || tc.userErr != nil {
					t.Fatal("prompted for a password without a successful user prompt")
				}
				return rawPassword, tc.passErr
			})
			r, path, _ := redisRig(t, "")
			r.d.stdin = nil
			check := &mongoCall{}
			r.d.mongoCheck = check.fn
			code, out, errs := r.do("set-mongo-credentials", "--config", path, "-a", mongoAddr, "--json")
			if code != exitFail || !strings.Contains(out, `"reason":"`+tc.reason+`"`) {
				t.Fatalf("expected %s, exit %d", tc.reason, code)
			}
			if check.n != 0 || bbmongo.HasCredential(mongoDir(r, path)) {
				t.Error("the login was checked or saved")
			}
			for _, private := range []string{tc.user, tc.password, promptErr.Error()} {
				if private != "" && strings.Contains(out+errs, private) {
					t.Error("the response included private input")
				}
			}
			if !bytes.Equal(rawUser, make([]byte, len(rawUser))) || !bytes.Equal(rawPassword, make([]byte, len(rawPassword))) {
				t.Error("prompt buffers were not wiped")
			}
		})
	}
}
