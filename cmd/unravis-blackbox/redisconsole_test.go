package main

import (
	"errors"
	"strings"
	"testing"
)

func swapConsole(t *testing.T, isConsole bool, prompt func(string, int) ([]byte, error)) {
	t.Helper()
	oldIs, oldPrompt := stdinIsConsole, promptSecret
	stdinIsConsole, promptSecret = func() bool { return isConsole }, prompt
	t.Cleanup(func() { stdinIsConsole, promptSecret = oldIs, oldPrompt })
}

// Piped input (the deps carry a reader) is read as before, even when the console seam says console.
func TestReadRedisSecretPipedStdinIgnoresTheConsole(t *testing.T) {
	swapConsole(t, true, func(string, int) ([]byte, error) {
		t.Fatal("the console was prompted although standard input was given")
		return nil, nil
	})
	d := deps{stdin: strings.NewReader("pipedpw\r\n")}
	user, pw, reason := d.readRedisSecret(redisSource{})
	if user != "" || pw != "pipedpw" || reason != "" {
		t.Fatalf("got user=%q reason=%q (password ok: %v)", user, reason, pw == "pipedpw")
	}
}

// With no other source and a console on standard input, the password comes from the echo-off prompt.
func TestReadRedisSecretPromptsOnAConsole(t *testing.T) {
	var gotPrompt string
	var gotLimit int
	swapConsole(t, true, func(p string, limit int) ([]byte, error) {
		gotPrompt, gotLimit = p, limit
		return []byte("typedpw"), nil
	})
	user, pw, reason := deps{}.readRedisSecret(redisSource{})
	if user != "" || pw != "typedpw" || reason != "" {
		t.Fatalf("got user=%q reason=%q (password ok: %v)", user, reason, pw == "typedpw")
	}
	if gotPrompt != "Redis password: " || gotLimit != maxRedisPasswordInput {
		t.Errorf("prompt %q, limit %d", gotPrompt, gotLimit)
	}
}

func TestReadRedisSecretConsoleFailureAndBadPassword(t *testing.T) {
	for name, c := range map[string]struct {
		raw []byte
		err error
	}{
		"prompt failed": {[]byte("whatever"), errors.New("console gone")},
		"empty":         {nil, nil},
		"control char":  {[]byte("a\x01b"), nil},
	} {
		swapConsole(t, true, func(string, int) ([]byte, error) { return c.raw, c.err })
		if _, pw, reason := (deps{}).readRedisSecret(redisSource{}); pw != "" || reason != reasonRedisInvalid {
			t.Errorf("%s: reason %q", name, reason)
		}
	}
}

// The credential-on-stdin form is a document, never a prompt.
func TestReadRedisSecretCredStdinNeverPrompts(t *testing.T) {
	swapConsole(t, true, func(string, int) ([]byte, error) {
		t.Fatal("prompted for a credential document")
		return nil, nil
	})
	d := deps{stdin: strings.NewReader(credJSON("u1", "pw-one"))}
	if user, _, reason := d.readRedisSecret(redisSource{CredStdin: true}); user != "u1" || reason != "" {
		t.Errorf("user %q reason %q", user, reason)
	}
}
