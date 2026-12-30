package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/aireadable"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

type countingElevator struct {
	ran int
	exe string
}

func (c *countingElevator) Run(_ context.Context, exe string, _ []string, _ bool) ([]byte, error) {
	c.ran++
	c.exe = exe
	return nil, nil
}

func TestSelfElevationNeedsTheGuard(t *testing.T) {
	e := &countingElevator{}
	refuse := func(string) (string, func(), error) { return "", nil, blackbox.ErrUnsafeProgram }
	if _, err := elevateSelf(context.Background(), e, refuse, "unravis.exe", nil); !errors.Is(err, blackbox.ErrUnsafeProgram) || e.ran != 0 {
		t.Fatal(err, e.ran)
	}
	released := false
	// BL-1007 review MEDIUM-2: what is started is the path the guard checked and locked, not the one asked about (which may be a link).
	ok := func(string) (string, func(), error) { return "checked.exe", func() { released = e.ran == 1 }, nil }
	if _, err := elevateSelf(context.Background(), e, ok, "unravis.exe", nil); err != nil || !released {
		t.Fatal("the lock must be held until the program ended", err)
	}
	if e.exe != "checked.exe" {
		t.Fatalf("started %q, not the checked path", e.exe)
	}
}

func TestAIReadableHelperTouchesTheAnswerFileOnlyAfterValidationAndTheDecision(t *testing.T) {
	link := history.Recent{ID: "abc", URI: "mongodb://db.example:27017"}
	arg, err := aireadable.Encode(aireadable.Request{Action: aireadable.ActionMark, ID: "abc", Databases: []string{"a"}, Collection: "c", Ops: []string{"analyze"}, Fingerprint: keeper.LinkFingerprint(link)})
	if err != nil {
		t.Fatal(err)
	}
	call := func(_ context.Context, op string, _, out any) error {
		if op == keeper.OpMongoDescribe {
			*out.(*history.Recent) = link
		}
		return nil
	}
	dir := filepath.Join(t.TempDir(), "unravis-bb-out-1")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	slot, other := filepath.Join(dir, "answer.json"), filepath.Join(dir, "victim.txt")
	for _, p := range []string{slot, other} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(other, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := false
	yes := func(string, string) bool { asked = true; return true }
	if code := runAIReadableHelper([]string{arg, blackbox.AnswerFileFlag, other}, call, yes); code == 0 || asked {
		t.Fatal("an unrelated file was taken", code, asked)
	}
	if got, _ := os.ReadFile(other); string(got) != "keep me" { //nolint:gosec // a test path
		t.Fatalf("unrelated file changed: %q", got)
	}
	during := func(string, string) bool {
		if got, _ := os.ReadFile(slot); len(got) != 0 { //nolint:gosec // a test path
			t.Errorf("written before the yes: %q", got)
		}
		return true
	}
	if code := runAIReadableHelper([]string{arg, blackbox.AnswerFileFlag, slot}, call, during); code != 0 {
		t.Fatal(code)
	}
	raw, _ := os.ReadFile(slot) //nolint:gosec // a test path
	var a aireadable.Answer
	if json.Unmarshal(raw, &a) != nil || a.Result != aireadable.Done || strings.TrimSpace(string(raw)) == "" {
		t.Fatalf("%q", raw)
	}
}
