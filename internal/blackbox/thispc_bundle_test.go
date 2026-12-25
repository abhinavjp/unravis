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
	if !OpBundle.NeedsAdmin() || !OpBundle.NeedsGuard() {
		t.Error("the bundle runs elevated, so it needs administrator rights and the program check before the Windows prompt")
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

// The bundle runs elevated, so the program beside Unravis is checked before Windows is asked: a changed program is never run as administrator.
func TestBundleGuardRefusalStopsBeforePrompt(t *testing.T) {
	f := &guardElev{fakeElev: fakeElev{answer: `{"ok":true,"path":"D:\\UnravisBlackbox\\snapshots\\b.zip"}`}}
	tp := &ThisPC{
		Elev:     f,
		Program:  `C:\Unravis\unravis-blackbox.exe`, // winok: fake elevator, the path is never opened
		TempRoot: t.TempDir(),
		Guard:    func(string) (func(), error) { return nil, errors.New("guard refused") },
	}
	_, err := tp.Bundle(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != ReasonHelperChanged {
		t.Fatalf("got %v, want helper-changed", err)
	}
	if f.ran {
		t.Fatal("Windows was asked although the program check refused")
	}
}

// Only a zip directly inside a snapshots folder is taken as saved; anything else the helper answers is a failure.
func TestBundlePathOK(t *testing.T) {
	for p, want := range map[string]bool{
		`D:\UnravisBlackbox\snapshots\WEB-A-bundle-2026-12-25-0900.zip`: true,
		`C:/ProgramData/UnravisBlackbox/snapshots/x.zip`:                true,
		`/var/rec/snapshots/x.ZIP`:                                      true,
		`snapshots\x.zip`:                                               false,
		`D:\UnravisBlackbox\x.zip`:                                      false,
		`D:\UnravisBlackbox\snapshots\x.txt`:                            false,
		`D:\a\snapshots\..\x.zip`:                                       false,
		`D:\a\snapshots\.zip`:                                           false,
		"D:\\a\\snapshots\\x.zip\n<b>":                                  false,
		"":                                                              false,
	} {
		if got := bundlePathOK(p); got != want {
			t.Errorf("%q: got %v, want %v", p, got, want)
		}
	}
	f := &fakeElev{answer: `{"ok":true,"path":"<img src=x>"}`}
	if _, err := newThisPC(f, t).Bundle(t.Context()); err == nil {
		t.Fatal("an answer that is not a zip in snapshots was taken as saved")
	}
}
