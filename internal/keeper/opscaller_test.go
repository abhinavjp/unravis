package keeper

import (
	"errors"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/datadir"
)

const (
	testImage  = `C:\Program Files\Unravis\bin\unravis.exe`
	testHash   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testSigner = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type fakeProc struct {
	log     *[]string
	sid     string
	image   string
	info    OpsImage
	running bool
	started time.Time
	closed  *int
}

func (p *fakeProc) SID() (string, error)   { *p.log = append(*p.log, "sid"); return p.sid, nil }
func (p *fakeProc) Image() (string, error) { *p.log = append(*p.log, "image"); return p.image, nil }
func (p *fakeProc) Inspect(string) (OpsImage, error) {
	*p.log = append(*p.log, "inspect")
	return p.info, nil
}
func (p *fakeProc) StartedAt() (time.Time, error) { return p.started, nil }
func (p *fakeProc) Running() bool                 { return p.running }
func (p *fakeProc) Close()                        { *p.closed++ }

type fakeOS struct {
	log     []string
	pin     datadir.ReaderPin
	pinErr  error
	proc    fakeProc
	holdErr error
	closed  int
}

func newFakeOS() *fakeOS {
	f := &fakeOS{pin: datadir.ReaderPin{Path: testImage, SHA256: testHash, Signers: []string{testSigner}}}
	f.proc = fakeProc{log: &f.log, sid: systemSIDString, image: testImage, info: OpsImage{SHA256: testHash, Signer: testSigner}, running: true, closed: &f.closed}
	return f
}

func (f *fakeOS) Pin() (datadir.ReaderPin, error) {
	f.log = append(f.log, "pin")
	return f.pin, f.pinErr
}
func (f *fakeOS) Hold(uint32) (OpsProc, error) {
	f.log = append(f.log, "hold")
	if f.holdErr != nil {
		return nil, f.holdErr
	}
	return &f.proc, nil
}

var systemCallerForTest = Caller{SID: systemSIDString, PID: 4, Session: 0}

func denied(t *testing.T, err error, step int) {
	t.Helper()
	d, ok := IsOpsDenied(err)
	if !ok || d.Step != step {
		t.Fatalf("want refused at step %d, got %v", step, err)
	}
}

func TestOpsCallerAcceptsOnlyTheInstalledSignedReaderAsSystem(t *testing.T) {
	f := newFakeOS()
	if err := CheckOpsCaller(f, systemCallerForTest, time.Time{}); err != nil {
		t.Fatalf("the installed, signed reader as SYSTEM: %v", err)
	}
	if f.closed != 1 {
		t.Fatal("the held process must be closed")
	}
	cases := map[string]struct {
		mut  func(*fakeOS)
		call Caller
		step int
	}{
		"pipe SID is a person":   {func(*fakeOS) {}, Caller{SID: "S-1-5-21-1-2-3-1001", PID: 4}, 1},
		"pipe SID is empty":      {func(*fakeOS) {}, Caller{PID: 4}, 1},
		"process SID differs":    {func(f *fakeOS) { f.proc.sid = "S-1-5-21-1-2-3-1001" }, systemCallerForTest, 2},
		"process cannot be held": {func(f *fakeOS) { f.holdErr = errors.New("access denied") }, systemCallerForTest, 2},
		"no installer record":    {func(f *fakeOS) { f.pinErr = datadir.ErrNoReaderPin }, systemCallerForTest, 3},
		"another program":        {func(f *fakeOS) { f.proc.image = `C:\Users\x\evil.exe` }, systemCallerForTest, 3},
		"another hash":           {func(f *fakeOS) { f.proc.info.SHA256 = strings.Repeat("c", 64) }, systemCallerForTest, 3},
		"unsigned":               {func(f *fakeOS) { f.proc.info.Signer = "" }, systemCallerForTest, 3},
		"another signer":         {func(f *fakeOS) { f.proc.info.Signer = strings.Repeat("d", 64) }, systemCallerForTest, 3},
		"exited during check":    {func(f *fakeOS) { f.proc.running = false }, systemCallerForTest, 4},
	}
	for name, c := range cases {
		f := newFakeOS()
		c.mut(f)
		denied(t, CheckOpsCaller(f, c.call, time.Time{}), c.step)
		t.Logf("%s: ok", name)
	}
	if err := CheckOpsCaller(nil, systemCallerForTest, time.Time{}); err == nil {
		t.Fatal("no probe must refuse")
	}
}

// The file is parsed (hash, WinVerifyTrust) only after the SID checks pass: a caller that fails them never makes the keeper open its file.
func TestOpsCallerTouchesNoFileBeforeTheSIDChecks(t *testing.T) {
	f := newFakeOS()
	_ = CheckOpsCaller(f, Caller{SID: "S-1-5-21-1-2-3-1001", PID: 4}, time.Time{})
	if len(f.log) != 0 {
		t.Fatalf("a person's caller made the keeper do %v", f.log)
	}
	f = newFakeOS()
	f.proc.sid = "S-1-5-21-1-2-3-1001"
	_ = CheckOpsCaller(f, systemCallerForTest, time.Time{})
	for _, step := range f.log {
		if step == "inspect" || step == "image" || step == "pin" {
			t.Fatalf("a caller whose process is not SYSTEM reached %q (%v)", step, f.log)
		}
	}
	f = newFakeOS()
	_ = CheckOpsCaller(f, systemCallerForTest, time.Time{})
	want := []string{"hold", "sid", "pin", "image", "inspect"}
	if strings.Join(f.log, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", f.log, want)
	}
}

func TestOpsCallerRefusesAProcessCreatedAfterThePipeConnected(t *testing.T) {
	connected := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	f := newFakeOS()
	f.proc.started = connected.Add(-time.Minute)
	if err := CheckOpsCaller(f, systemCallerForTest, connected); err != nil {
		t.Fatalf("a process older than the connection: %v", err)
	}
	f = newFakeOS()
	f.proc.started = connected.Add(time.Second) // its id was reused by a newer process
	denied(t, CheckOpsCaller(f, systemCallerForTest, connected), 2)
}

func TestSamePathOrdinal(t *testing.T) {
	if !samePathOrdinal(`C:\Program Files\Unravis\bin\unravis.exe`, `c:\PROGRAM FILES\unravis\BIN\Unravis.EXE`) {
		t.Error("ASCII case must not matter")
	}
	// The long s and the Kelvin sign fold to s and k in Go, not in the file system.
	if samePathOrdinal(`C:\Program Fileſ\x.exe`, `C:\Program Files\x.exe`) || samePathOrdinal("C:\\\u212Aelvin\\x.exe", `C:\kelvin\x.exe`) {
		t.Error("a look-alike folder passed")
	}
}
