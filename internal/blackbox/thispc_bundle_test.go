package blackbox

import (
	"errors"
	"slices"
	"testing"
)

// BL-AUD-086: the doctor's support bundle runs the recorder's own bundle command with Windows approval, always for the last 2 hours,
// with nothing from the request on the command line, and returns where the zip is.
func TestBundleAsksWindowsAndSavesTheLastTwoHours(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"path":"D:\\UnravisBlackbox\\snapshots\\bundle-2h-0900.zip","manifest":"D:\\UnravisBlackbox\\snapshots\\bundle-2h-0900.manifest.json","files":6,"bytes":3000000,"zipBytes":1204567,"sha256":"ab12"}`}
	out, err := newThisPC(f, t).Bundle(t.Context())
	if err != nil || out.Path != `D:\UnravisBlackbox\snapshots\bundle-2h-0900.zip` || out.ZipBytes != 1204567 || out.Files != 6 || out.SHA256 != "ab12" {
		t.Fatalf("%+v %v", out, err)
	}
	if !f.calls[0].elevated || !slices.Equal(f.calls[0].args, []string{"bundle", "--json", "--since", "2h"}) {
		t.Fatalf("%+v", f.calls[0])
	}
	if !OpBundle.NeedsAdmin() || OpBundle.NeedsGuard() {
		t.Error("the bundle needs administrator rights and changes no setting")
	}
	// A refusal keeps the recorder's reason; an answer with no zip is a failure, never a saved bundle.
	f.answer = `{"ok":false,"reason":"drive-full","message":"x"}`
	_, err = newThisPC(f, t).Bundle(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != "drive-full" {
		t.Fatalf("%v", err)
	}
	f.answer = `{"ok":true}`
	if _, err = newThisPC(f, t).Bundle(t.Context()); err == nil {
		t.Fatal("an answer with no zip was taken as saved")
	}
	// Extra settings never ride along with the bundle.
	if _, err := newThisPC(f, t).do(t.Context(), HelperRequest{Op: OpBundle, ConfirmName: "x"}); !errors.As(err, &te) || te.Reason != ReasonInvalid {
		t.Fatalf("extra settings: %v", err)
	}
}
