package blackbox

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

func diskCfg(d *DiskDrivesSettings) Config {
	c := Default()
	c.Name = "box"
	c.Folder = `D:\UnravisBlackbox`
	c.DiskDrives = d
	return c
}

func TestDiskDrivesValidate(t *testing.T) {
	needWindows(t)
	var many []string
	for i := 0; i < 17; i++ {
		many = append(many, `\\srv\s`+string(rune('a'+i)))
	}
	var letters17 []string
	for i := 0; i < 17; i++ {
		letters17 = append(letters17, string(rune('A'+i)))
	}
	cases := []struct {
		name string
		d    *DiskDrivesSettings
		bad  string // "" = valid; otherwise a part of the message
	}{
		{"absent", nil, ""},
		{"recording", &DiskDrivesSettings{Mode: "recording"}, ""},
		{"all with a share", &DiskDrivesSettings{Mode: "all", Shares: []string{`\\fileserver\backups`}}, ""},
		{"selected", &DiskDrivesSettings{Mode: "selected", Letters: []string{"C", "E"}, Shares: []string{`E:\Archive`}}, ""},
		{"selected lists the recording drive", &DiskDrivesSettings{Mode: "selected", Letters: []string{"D"}}, ""},
		{"no mode", &DiskDrivesSettings{}, "mode"},
		{"bad mode", &DiskDrivesSettings{Mode: "some"}, "mode"},
		{"letters outside selected", &DiskDrivesSettings{Mode: "all", Letters: []string{"C"}}, "only used"},
		{"lowercase letter", &DiskDrivesSettings{Mode: "selected", Letters: []string{"c"}}, "capital"},
		{"two letters", &DiskDrivesSettings{Mode: "selected", Letters: []string{"CD"}}, "capital"},
		{"digit", &DiskDrivesSettings{Mode: "selected", Letters: []string{"1"}}, "capital"},
		{"duplicate letter", &DiskDrivesSettings{Mode: "selected", Letters: []string{"C", "C"}}, "twice"},
		{"17 letters", &DiskDrivesSettings{Mode: "selected", Letters: letters17}, "at most 16"},
		{"17 shares", &DiskDrivesSettings{Mode: "all", Shares: many}, "at most 16"},
		{"empty share", &DiskDrivesSettings{Mode: "all", Shares: []string{""}}, "Type a path"},
		{"relative share", &DiskDrivesSettings{Mode: "all", Shares: []string{`backups\x`}}, "no drive letter or server"},
		{"not normalised", &DiskDrivesSettings{Mode: "all", Shares: []string{`\\fileserver\backups\`}}, "must be written as"},
		{"duplicate share, other case", &DiskDrivesSettings{Mode: "all", Shares: []string{`\\fileserver\backups`, `\\FILESERVER\Backups`}}, "twice"},
		{"drive root already watched", &DiskDrivesSettings{Mode: "selected", Letters: []string{"E"}, Shares: []string{`E:\`}}, "already watched"},
		{"recording drive root", &DiskDrivesSettings{Mode: "recording", Shares: []string{`D:\`}}, "already watched"},
	}
	for _, c := range cases {
		err := diskCfg(c.d).Validate()
		switch {
		case c.bad == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.bad != "" && (err == nil || !strings.Contains(err.Error(), c.bad)):
			t.Errorf("%s: err = %v, want it to mention %q", c.name, err, c.bad)
		case err != nil && !errors.Is(err, ErrInvalidConfig):
			t.Errorf("%s: %v does not wrap ErrInvalidConfig", c.name, err)
		}
	}
}

// The recording drive counts toward the 16: 16 other letters plus the recording drive is 17.
func TestDiskDrivesRecordingDriveCountsToward16(t *testing.T) {
	needWindows(t)
	var l []string
	for i := 0; i < 16; i++ {
		l = append(l, string(rune('A'+i)+0)) // A..P: D is the recording drive and is in the list
	}
	if err := diskCfg(&DiskDrivesSettings{Mode: "selected", Letters: l}).Validate(); err != nil {
		t.Fatalf("16 letters that include the recording drive: %v", err)
	}
	l = append([]string(nil), l...)
	l = append(l[:3], l[4:]...) // drop D, add Q: 15 + Q = 16 listed, and D is implied => 17
	l = append(l, "Q")
	if err := diskCfg(&DiskDrivesSettings{Mode: "selected", Letters: l}).Validate(); err == nil || !strings.Contains(err.Error(), "counting the recording drive") {
		t.Fatalf("17 with the implied recording drive: %v", err)
	}
}

// Absent changes nothing: an old blackbox.json reads the same, and a new Config marshals without the key.
func TestDiskDrivesAbsentChangesNothing(t *testing.T) {
	needWindows(t)
	b, err := Default().Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "diskDrives") {
		t.Fatalf("a default settings file must not carry diskDrives:\n%s", b)
	}
	old := `{"name":"box","folder":"D:\\UnravisBlackbox","intervalSeconds":15,"keepDays":7,"maxGB":2,"minFreePercent":10,"port":9120,"bind":"127.0.0.1","record":{"processes":true,"logsCatalogue":true},"logPaths":["C:\\inetpub\\logs\\LogFiles"],"probe":{"enabled":false}}`
	c, err := ParseConfig([]byte(old))
	if err != nil {
		t.Fatal(err)
	}
	if c.DiskDrives != nil || c.diskSelection().active {
		t.Fatalf("an old file must read as no selection: %+v", c.DiskDrives)
	}
	if c.DiskDrives.EffectiveMode() != DiskModeRecording {
		t.Fatalf("an absent selection reads as %q in the picker", c.DiskDrives.EffectiveMode())
	}
	if c.DiskLetterSkip() != nil {
		t.Fatal("an absent selection must classify every letter, as before")
	}
}

func TestDiskDrivesRoundTripAndUnknownField(t *testing.T) {
	needWindows(t)
	c := diskCfg(&DiskDrivesSettings{Mode: "selected", Letters: []string{"C", "E"}, Shares: []string{`\\fileserver\backups`}})
	b, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"diskDrives"`) || !strings.Contains(string(b), `"letters"`) {
		t.Fatalf("saved file lacks the key:\n%s", b)
	}
	got, err := ParseConfig(b)
	if err != nil || got.DiskDrives == nil || got.DiskDrives.Mode != "selected" || len(got.DiskDrives.Letters) != 2 || got.DiskDrives.Shares[0] != `\\fileserver\backups` {
		t.Fatalf("round trip: %+v, %v", got.DiskDrives, err)
	}
	bad := strings.Replace(string(b), `"mode"`, `"mood": 1, "mode"`, 1)
	if _, err := ParseConfig([]byte(bad)); err == nil {
		t.Fatal("an unknown key inside diskDrives must be refused")
	}
	if c.MinFreePercent != got.MinFreePercent {
		t.Fatal("the floor is not part of the selection")
	}
}

func TestDiskDrivesCapability(t *testing.T) {
	if !SupportsDiskDrives(RecorderCapabilities()) {
		t.Fatalf("this build must report %s: %v", CapDiskDrives, RecorderCapabilities())
	}
	if SupportsDiskDrives(nil) || SupportsDiskDrives([]string{CapSQLPerItemChecks}) {
		t.Fatal("an older recorder reports no disk.drives")
	}
	if strings.ContainsAny(CapDiskDrives, " \t") {
		t.Fatal("a capability is one plain word")
	}
}

func TestNormalizeDiskPath(t *testing.T) {
	ok := map[string]string{
		`\\fileserver\backups`:        `\\fileserver\backups`,
		`  \\fileserver\backups  `:    `\\fileserver\backups`,
		`\\fileserver\backups\`:       `\\fileserver\backups`,
		`\\fileserver\backups\\x\..`:  `\\fileserver\backups`,
		`\\fileserver\backups\.\a\b`:  `\\fileserver\backups\a\b`,
		`e:\archive`:                  `E:\archive`,
		`E:\Archive\`:                 `E:\Archive`,
		`E:\a\..\b`:                   `E:\b`,
		`E:\`:                         `E:\`,
		`\\fileserver\my backups\old`: `\\fileserver\my backups\old`,
	}
	for in, want := range ok {
		got, err := NormalizeDiskPath(in)
		if err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := map[string]string{
		``:                               "Type a path",
		"\\\\a\\b;rm":                    "script",
		`cmd /c dir`:                     "script",
		`\\fileserver\backups/x`:         "backslashes",
		`\backups`:                       "starts with one backslash",
		`..\x`:                           "relative path",
		`backups`:                        "no drive letter or server name",
		`E:Archive`:                      "right after the drive letter",
		`\\`:                             "no server name",
		`\\\backups`:                     "no server name",
		`\\file server\backups`:          "cannot have spaces",
		`\\fileserver`:                   "no share name",
		`\\fileserver\`:                  "no share name",
		`E:\a*b`:                         "cannot contain",
		`\\fileserver\back|ups`:          "cannot contain",
		`\\fileserver\backups\..\..`:     "above its share",
		`E:\` + strings.Repeat("a", 260): "260",
	}
	for in, want := range bad {
		_, err := NormalizeDiskPath(in)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", in, err, want)
		}
	}
}

func TestRecordingLetter(t *testing.T) {
	for in, want := range map[string]string{`D:\UnravisBlackbox`: "D", `c:\x`: "C", `\\srv\share\x`: "", ``: "", `x`: "", `1:\a`: ""} {
		if got := RecordingLetter(in); got != want {
			t.Errorf("RecordingLetter(%q) = %q, want %q", in, got, want)
		}
	}
}

// The floor is the recording drive's alone: a selection changes neither MinFreePercent nor what housekeeping reads, so the same
// low free space pauses the recording with or without one.
func TestDiskDrivesDoNotTouchTheFloor(t *testing.T) {
	stateAt := func(d *DiskDrivesSettings) string {
		g := newRig(t, func(c *Config) { c.DiskDrives = d })
		g.disk.set(3) // 3% free on the recording drive, floor 10%
		g.r.Tick(g.clk.t)
		g.tick(15 * time.Second)
		return g.r.Status(g.clk.t).State
	}
	want := stateAt(nil)
	if want != StateDiskLow {
		t.Fatalf("without a selection the low drive must pause the recording, got %q", want)
	}
	for _, d := range []*DiskDrivesSettings{{Mode: "recording"}, {Mode: "all"}, {Mode: "selected", Letters: []string{"C"}, Shares: []string{"\\a\b"}}} {
		if got := stateAt(d); got != want {
			t.Fatalf("mode %s: state %q, want %q", d.Mode, got, want)
		}
	}
}

// needWindows skips a test that writes the recording folder as a Windows path:
// on any other system that path is not a full path, so the config is refused.
func needWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
}
