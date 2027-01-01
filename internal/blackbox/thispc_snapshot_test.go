package blackbox

import (
	"errors"
	"slices"
	"testing"
)

// BL-1395: the snapshot reads and writes folders locked to administrators, so Windows is asked first, with fixed arguments only.
func TestBL1395SnapshotAsksWindowsWithFixedArguments(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"dir":"D:\\UnravisBlackbox\\snapshots\\web-b-2026","bytes":1048576,"recordings":3,"logs":0}`}
	out, err := newThisPC(f, t).Snapshot(t.Context())
	if err != nil || out.Recordings != 3 || out.Bytes != 1048576 {
		t.Fatalf("%+v %v", out, err)
	}
	if !f.calls[0].elevated || !slices.Equal(f.calls[0].args, []string{"snapshot", "--json"}) {
		t.Fatalf("%+v", f.calls[0])
	}
	if !OpSnapshot.NeedsAdmin() || !OpSnapshot.NeedsGuard() {
		t.Error("the snapshot runs elevated, so it needs administrator rights and the program check before the Windows prompt")
	}
	f.answer = `{"ok":false,"reason":"drive-full","message":"x"}`
	_, err = newThisPC(f, t).Snapshot(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != "drive-full" {
		t.Fatalf("%v", err)
	}
	if _, err := newThisPC(f, t).do(t.Context(), HelperRequest{Op: OpSnapshot, ConfirmName: "x"}); !errors.As(err, &te) || te.Reason != ReasonInvalid {
		t.Fatalf("extra settings: %v", err)
	}
}

func TestBL1395SnapshotDeclinedPromptSaysSoPlainly(t *testing.T) {
	_, err := newThisPC(&fakeElev{err: ErrDeclined}, t).Snapshot(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != ReasonDeclined || te.Message != ErrDeclined.Error() {
		t.Fatalf("%v", err)
	}
}

// A changed program beside Unravis is never run as administrator.
func TestBL1395SnapshotGuardRefusalStopsBeforePrompt(t *testing.T) {
	f := &guardElev{fakeElev: fakeElev{answer: `{"ok":true}`}}
	tp := &ThisPC{
		Elev:     f,
		Program:  `C:\Unravis\unravis-blackbox.exe`, // winok: fake elevator, the path is never opened
		TempRoot: t.TempDir(),
		Guard:    func(string) (func(), error) { return nil, errors.New("guard refused") },
	}
	_, err := tp.Snapshot(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != ReasonHelperChanged || f.ran {
		t.Fatalf("ran=%v err=%v", f.ran, err)
	}
}
