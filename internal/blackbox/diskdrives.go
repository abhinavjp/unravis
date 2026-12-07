package blackbox

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// diskdrives.go: which drives and shares the Disk space card watches (FID-22).
//
// It extends the BL-802 volume read (volumes.go). It is not a new collector: no new timer, no new sample field, no new
// agent. The one new thing the recorder reads is a network share, and a share is read on its own low-priority goroutine
// (diskshare.go), never on the sample path.
//
// Three rules hold everywhere in this file group:
//   - Absent changes nothing. Config.DiskDrives == nil keeps today's behaviour byte for byte: every fixed drive is still
//     written into Sample.Volumes (BL-802) and /status carries no "disks". For the picker an absent field reads as the mode
//     "recording" (DiskDrivesSettings.EffectiveMode), because that is what the Disk space card shows today.
//   - The floor stays with the recording drive. Config.MinFreePercent and housekeeping read the recording folder's drive only
//     (Recorder.checkDisk, Store.Housekeep). Nothing in this group touches them; only the recording drive can stop a recording.
//   - Load, not duration (owner rule, 29 Nov). A slow share is never an error and never times out a sample. See diskshare.go.

// CapDiskDrives is the capability a recorder reports when it reads "diskDrives" from blackbox.json and carries "disks" in /status.
// LoadConfig refuses unknown keys, so a recorder without this capability would reject a settings file that holds the key: the
// caller must offer an update instead of writing it (SupportsDiskDrives).
const CapDiskDrives = "disk.drives"

// SupportsDiskDrives says whether a recorder that reported these capabilities reads "diskDrives".
func SupportsDiskDrives(capabilities []string) bool {
	for _, c := range capabilities {
		if c == CapDiskDrives {
			return true
		}
	}
	return false
}

// The three modes of DiskDrivesSettings.
const (
	// DiskModeRecording watches only the drive that holds the recordings.
	DiskModeRecording = "recording"
	// DiskModeAll watches every fixed drive of this PC, including one added later.
	DiskModeAll = "all"
	// DiskModeSelected watches the recording drive plus the listed letters.
	DiskModeSelected = "selected"
)

// MaxDiskEntries bounds the drives and paths watched at once: letters, shares and the recording drive together. It is the same
// number as MaxVolumes (BL-802) on purpose: one budget, not two.
const MaxDiskEntries = MaxVolumes

// maxDiskPathLen is the longest share or folder path accepted, in characters (the prototype's rule).
const maxDiskPathLen = 260

// DiskDrivesSettings is the "diskDrives" key of blackbox.json: which drives and shares the Disk space card watches.
//
//	{"mode": "selected", "letters": ["D", "E"], "shares": ["\\\\fileserver\\backups", "E:\\Archive"]}
//
// Mode is required when the object is present. Letters is only allowed with mode "selected" (it is refused, not ignored, with
// the other two so a stale list cannot hide). The recording drive is always watched, listed or not, and counts toward the 16.
// Shares are full paths: a network share (\\server\share, optionally with a folder below it) or a folder on a drive letter
// (E:\Archive). Each is read on its own goroutine and is stored in the one spelling NormalizeDiskPath returns.
type DiskDrivesSettings struct {
	Mode    string   `json:"mode"`
	Letters []string `json:"letters,omitempty"`
	Shares  []string `json:"shares,omitempty"`
}

// EffectiveMode is what the picker shows for this setting: an absent object reads as "recording".
func (d *DiskDrivesSettings) EffectiveMode() string {
	if d == nil || d.Mode == "" {
		return DiskModeRecording
	}
	return d.Mode
}

// RecordingLetter is the drive letter ("D") of the recordings folder, or "" when the folder is not on a lettered drive.
func RecordingLetter(folder string) string {
	f := strings.TrimSpace(folder)
	if len(f) >= 2 && f[1] == ':' && isASCIILetter(f[0]) {
		return strings.ToUpper(f[:1])
	}
	return ""
}

// validate checks the setting. rec is the recording drive letter ("" when unknown); it counts toward the 16 and a path may not
// repeat it.
func (d *DiskDrivesSettings) validate(rec string) error {
	switch d.Mode {
	case DiskModeRecording, DiskModeAll, DiskModeSelected:
	default:
		return invalidf(`"diskDrives.mode" must be recording, all or selected`)
	}
	if d.Mode != DiskModeSelected && len(d.Letters) > 0 {
		return invalidf(`"diskDrives.letters" is only used when "diskDrives.mode" is selected: leave it out`)
	}
	if len(d.Letters)+len(d.Shares) > MaxDiskEntries {
		return invalidf(`"diskDrives" may list at most %d drives and paths`, MaxDiskEntries)
	}
	letters := map[string]bool{}
	for _, l := range d.Letters {
		if len(l) != 1 || l[0] < 'A' || l[0] > 'Z' {
			return invalidf(`"diskDrives.letters" entry %q must be one capital letter, A to Z`, l)
		}
		if letters[l] {
			return invalidf(`"diskDrives.letters" lists %s twice`, l)
		}
		letters[l] = true
	}
	seen := map[string]bool{}
	for _, p := range d.Shares {
		n, err := NormalizeDiskPath(p)
		if err != nil {
			return invalidf(`"diskDrives.shares" entry %s: %s`, quoteDiskPath(p), err.Error())
		}
		if n != p {
			return invalidf(`"diskDrives.shares" entry %s must be written as %s`, quoteDiskPath(p), quoteDiskPath(n))
		}
		key := strings.ToLower(n)
		if seen[key] {
			return invalidf(`"diskDrives.shares" lists %s twice`, n)
		}
		seen[key] = true
		if root, ok := diskRootLetter(n); ok && (letters[root] || root == rec) {
			return invalidf(`"diskDrives.shares" entry %q is a whole drive that is already watched`, n)
		}
	}
	// The recording drive counts too: it is always watched.
	n := len(d.Shares)
	switch d.Mode {
	case DiskModeSelected:
		n += len(letters)
		if rec != "" && !letters[rec] {
			n++
		}
	case DiskModeRecording:
		if rec != "" {
			n++
		}
	case DiskModeAll:
		if rec != "" {
			n++
		}
	}
	if n > MaxDiskEntries {
		return invalidf(`"diskDrives" may watch at most %d drives and paths, counting the recording drive`, MaxDiskEntries)
	}
	return nil
}

// quoteDiskPath quotes a path for an error message. A path with "@" may carry a user name and password
// (\\user:pw@host\share), so it is never echoed: the message says "that path" instead.
func quoteDiskPath(p string) string {
	if strings.Contains(p, "@") {
		return "that path"
	}
	return strconv.Quote(p)
}

// diskRootLetter reports the letter of a bare drive root such as D:\.
func diskRootLetter(p string) (string, bool) {
	if len(p) == 3 && p[1] == ':' && p[2] == '\\' && p[0] >= 'A' && p[0] <= 'Z' {
		return p[:1], true
	}
	return "", false
}

var scriptLikeRe = regexp.MustCompile("(?i)[\r\n;`]|&&|\\$\\(|^(rm|del|cmd|powershell|curl|wget)\\s")

const fullPathHelp = `Use a full path such as \\fileserver\backups or D:\Archive. `

// NormalizeDiskPath checks a share or folder path the way the Disk space picker does and returns the one spelling that is stored:
// drive letter in capitals, no repeated or trailing backslashes, "." and ".." resolved (a ".." can never climb above its share).
// The error text is the plain sentence shown to the person; it never echoes a path back beyond what they typed.
func NormalizeDiskPath(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", diskPathErr(`Type a path, such as \\fileserver\backups.`)
	}
	if scriptLikeRe.MatchString(t) {
		return "", diskPathErr("That looks like a script, not a path.")
	}
	for _, r := range t {
		if r < 0x20 {
			return "", diskPathErr("A path cannot contain control characters.")
		}
	}
	if utf8.RuneCountInString(t) > maxDiskPathLen {
		return "", diskPathErr("A path can have up to 260 characters.")
	}
	if strings.Contains(t, "/") {
		return "", diskPathErr(`Use backslashes (\), not slashes (/). For example \\fileserver\backups.`)
	}
	unc := strings.HasPrefix(t, `\\`)
	loc := len(t) >= 2 && t[1] == ':' && isASCIILetter(t[0])
	if !unc && !loc {
		switch {
		case t[0] == '\\':
			return "", diskPathErr(fullPathHelp + "Yours starts with one backslash. A server name starts with two.")
		case t == "." || t == ".." || strings.HasPrefix(t, `.\`) || strings.HasPrefix(t, `..\`):
			return "", diskPathErr(fullPathHelp + "Yours is a relative path, so it does not say which drive or server it is on.")
		}
		return "", diskPathErr(fullPathHelp + "Yours has no drive letter or server name.")
	}
	body := t[2:]
	if loc && body != "" && body[0] != '\\' {
		return "", diskPathErr(fullPathHelp + "Yours needs a backslash right after the drive letter.")
	}
	if unc {
		parts := strings.Split(body, `\`)
		if parts[0] == "" {
			return "", diskPathErr(fullPathHelp + "Yours has no server name after the two backslashes. Check for a third backslash.")
		}
		if strings.Trim(parts[0], ".") == "" {
			return "", diskPathErr(fullPathHelp + "A server name cannot be . or ..")
		}
		if strings.ContainsAny(parts[0], " \t") {
			return "", diskPathErr(fullPathHelp + "A server name cannot have spaces.")
		}
		if len(parts) < 2 || parts[1] == "" {
			return "", diskPathErr(fullPathHelp + `Yours has a server name but no share name. Add one, such as \\fileserver\backups.`)
		}
	}
	if strings.ContainsAny(body, `*?"<>|:`) {
		return "", diskPathErr(`A path cannot contain any of these characters: * ? " < > | : Remove them and try again.`)
	}
	rest, drive, keep := t, "", 0
	if unc {
		rest, keep = t[2:], 2
	} else {
		drive, rest = strings.ToUpper(t[:1])+":", t[2:]
	}
	var out []string
	for _, seg := range strings.Split(rest, `\`) {
		switch seg {
		case "", ".":
		case "..":
			if len(out) > keep {
				out = out[:len(out)-1]
			} else if unc {
				return "", diskPathErr("That path goes above its share. Check the .. parts.")
			}
		default:
			out = append(out, seg)
		}
	}
	if unc {
		return `\\` + strings.Join(out, `\`), nil
	}
	return drive + `\` + strings.Join(out, `\`), nil
}

type diskPathErr string

func (e diskPathErr) Error() string { return string(e) }

// diskSel is the resolved selection: what Config.DiskDrives means for this recorder. The zero value is the legacy behaviour
// (active false): nothing is filtered and nothing new is reported.
type diskSel struct {
	active  bool
	mode    string
	rec     string // recording drive letter, "" when the folder is not on a lettered drive
	letters map[string]bool
	shares  []string
}

// diskSelection resolves Config.DiskDrives. Validate has already run; a value it would refuse is read leniently.
func (c Config) diskSelection() diskSel {
	d := c.DiskDrives
	if d == nil {
		return diskSel{}
	}
	s := diskSel{active: true, mode: d.EffectiveMode(), rec: RecordingLetter(c.Folder), letters: map[string]bool{}, shares: d.Shares}
	for _, l := range d.Letters {
		s.letters[strings.ToUpper(l)] = true
	}
	return s
}

// wantsLetter says whether the drive with this letter is watched (the recording drive always is).
func (s diskSel) wantsLetter(l string) bool {
	if !s.active || s.mode == DiskModeAll {
		return true
	}
	return l == s.rec || (s.mode == DiskModeSelected && s.letters[l])
}

// DiskLetterSkip reports a letter the lister need not even classify: with "recording" or "selected" every other letter is left alone, so
// the read costs one GetDriveType and one GetDiskFreeSpaceEx per watched drive and nothing for the rest. With "all" (or absent)
// every letter is classified, because only the drive type says which are fixed.
func (c Config) DiskLetterSkip() func(letter string) bool {
	s := c.diskSelection()
	if !s.active || s.mode == DiskModeAll {
		return nil
	}
	return func(l string) bool { return !s.wantsLetter(l) }
}
