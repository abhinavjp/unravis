package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1018: processScope is a field of blackbox_get_record and blackbox_set_record (recorder area only), plan only like the rest.

func TestScopeWordsAreTheOnesEveryDoorShows(t *testing.T) {
	if bbrScopeWords != blackbox.ProcessScopeCostWords("all") {
		t.Fatalf("the tool's words and the recorder's words differ:\n%s\n%s", bbrScopeWords, blackbox.ProcessScopeCostWords("all"))
	}
	for _, tool := range blackboxRecordTools() {
		d := tool["description"].(string)
		if tool["name"] == "blackbox_set_record" || tool["name"] == "blackbox_get_record" {
			for _, w := range []string{"processScope", "disk", "default"} {
				if !strings.Contains(d, w) {
					t.Errorf("%s does not say %q", tool["name"], w)
				}
			}
		}
	}
	if bbrScopeOld != "Update the Blackbox on this PC first. Older recorders cannot record every process." {
		t.Fatal("the too-old words moved: the server sends the same sentence (internal/server recordScopeOld)")
	}
}

func TestSetRecordSendsTheProcessScopeAndGetRecordReadsIt(t *testing.T) {
	f := newBbrFake(t)
	m := bbrCall(t, f.bridge(), "blackbox_set_record", `{"area":"recorder","processScope":"all"}`)
	if m["applied"] != false {
		t.Fatalf("applied = %v", m["applied"])
	}
	const key = "POST /api/blackbox/this-pc/record/plan"
	var sent map[string]any
	if err := json.Unmarshal([]byte(f.bodies[key]), &sent); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"area": "recorder", "tick": []any{}, "untick": []any{}, "processScope": "all"}
	if !reflect.DeepEqual(sent, want) {
		t.Errorf("plan body %v, want %v", sent, want)
	}
	if got := bbrCall(t, f.bridge(), "blackbox_get_record", `{"area":"recorder"}`); got["processScope"] != "all" {
		t.Errorf("get_record = %v", got)
	}
	if got := bbrCall(t, f.bridge(), "blackbox_get_record", `{"area":"sql"}`); got["processScope"] != nil {
		t.Errorf("sql area has a scope: %v", got["processScope"])
	}
}

func TestSetRecordRefusesABadScopeWithZeroRequests(t *testing.T) {
	f := newBbrFake(t)
	for _, args := range []string{`{"area":"recorder","processScope":"everything"}`, `{"area":"sql","processScope":"all"}`} {
		_, err := f.bridge().call(context.Background(), "blackbox_set_record", json.RawMessage(args))
		var ce *CodedError
		if !errors.As(err, &ce) || ce.Code != CodeInvalidArguments {
			t.Errorf("%s: %v", args, err)
		}
	}
	if f.count() != 0 {
		t.Fatalf("%d requests for refused input", f.count())
	}
}

func TestScopeOldRecorderIsAnsweredWithFixedWords(t *testing.T) {
	f := newBbrFake(t)
	f.status, f.reason, f.errMsg, f.what = 409, "recorder-too-old", "PLANTED-ERROR", bbrScopeOld
	_, err := f.bridge().call(context.Background(), "blackbox_set_record", json.RawMessage(`{"area":"recorder","processScope":"all"}`))
	var ce *CodedError
	if !errors.As(err, &ce) || ce.Code != CodeBackendUnavailable || ce.Msg != bbrScopeOld {
		t.Fatalf("error: %v", err)
	}
}
