package scrub

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/secretscrub"
)

// WIN-1223-1: no reader may show the user name inside a profile folder, for any user of the PC.
func TestWIN12231ProfileFoldersMaskedAtReadTime(t *testing.T) {
	const m = "%USERPROFILE%"
	cases := []struct{ name, in, want string }{
		{"backslash", `copy C:\Users\plantedone\AppData\x.log done`, `copy ` + m + `\AppData\x.log done`},
		{"forward slash", `copy C:/Users/plantedone/AppData/x.log`, `copy ` + m + `/AppData/x.log`},
		{"json doubled", `{"dir":"C:\\Users\\plantedone\\AppData","a":1}`, `{"dir":"` + m + `\\AppData","a":1}`},
		{"json after an escaped newline", `{"e":"x\nC:\\Users\\plantedone\\a"}`, `{"e":"x\n` + m + `\\a"}`},
		{"8.3 name", `open C:\Users\PLANTE~1\AppData`, `open ` + m + `\AppData`},
		{"different case", `open c:\USERS\PlantedOne\AppData`, `open ` + m + `\AppData`},
		{"other drive", `open d:\users\plantedtwo\x`, `open ` + m + `\x`},
		{"extended and admin share", `\\?\C:\Users\plantedone\x \\host\c$\Users\plantedtwo\y`, `\\?\` + m + `\x \\host\` + m + `\y`},
		{"device path", `\Device\HarddiskVolume3\Users\plantedone\x`, m + `\x`},
		{"old profile root", `C:\DOCUME~1\plantedone\x and C:\Documents and Settings\plantedtwo\y`, m + `\x and ` + m + `\y`},
		{"name with a space", `open C:\Users\Planted Person\AppData`, `open ` + m + `\AppData`},
		{"end of line with a space", `profile C:\Users\Planted Person`, `profile ` + m},
		{"apostrophe", `'C:\Users\O'Planted\x' and 'C:\Users\plantedone'`, `'` + m + `\x' and '` + m + `'`},
		{"quoted end", `dir="C:\Users\plantedone" ok`, `dir="` + m + `" ok`},
		{"trailing full stop", `left in C:\Users\plantedone.`, `left in ` + m + `.`},
		{"public stays", `C:\Users\Public\x C:\Users\Default\y C:\Users\All Users\z`, `C:\Users\Public\x C:\Users\Default\y C:\Users\All Users\z`},
		{"public prefix is a person", `C:\Users\Publican\x`, m + `\x`},
		{"url route stays", `GET /api/users/123 200`, `GET /api/users/123 200`},
	}
	for _, c := range cases {
		for door, got := range map[string]string{
			"Clean":     Clean(c.in, 2000),
			"CleanLine": CleanLine(&secretscrub.Carry{}, c.in, 2000),
		} {
			if got != c.want {
				t.Errorf("%s (%s): got %q want %q", c.name, door, got, c.want)
			}
			if again := Clean(got, 2000); again != got {
				t.Errorf("%s (%s): not stable: %q", c.name, door, again)
			}
		}
	}

	// The cut comes after the mask: a cut inside the name must not leave a part of it.
	if got := Clean(`aaaa C:\Users\plantedone\x`, 17); strings.Contains(strings.ToLower(got), "plan") {
		t.Errorf("cut left part of the name: %q", got)
	}

	// The mask runs after the secret scrub, so it cannot take a key away from the lines below.
	var carry secretscrub.Carry
	CleanLine(&carry, `file C:\Users\plantedone password:`, 2000)
	if got := CleanLine(&carry, "  Zx9PlantedSecret77", 2000); strings.Contains(got, "Zx9PlantedSecret77") {
		t.Errorf("secret on the next line kept: %q", got)
	}
}

// WIN-1223-1: a profile folder that is not under Users is still known for the person who reads.
func TestWIN12231OwnProfileOutsideUsers(t *testing.T) {
	t.Setenv("USERPROFILE", `E:\Homes\plantedone`)
	got := Clean(`a e:/homes/PlantedOne/x b E:\\Homes\\plantedone c E:\Homes\plantedonex\y`, 2000)
	want := `a %USERPROFILE%/x b %USERPROFILE% c E:\Homes\plantedonex\y`
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// WIN-1223-1: a name with no separator after it must not take the drive letter of the next path with it.
func TestWIN12231TwoProfilePathsOnOneLine(t *testing.T) {
	for _, in := range []string{
		`copy C:\Users\plantedone to C:\Users\plantedtwo\x`,
		`copy C:/Users/plantedone to C:/Users/plantedtwo/x`,
		`copy C:\\Users\\plantedone to C:\\Users\\plantedtwo\\x`,
		`C:\Users\plantedone;C:\Users\plantedtwo`,
		`C:\Users\plantedone,D:\Users\plantedtwo C:\Users\plantedthree`,
		`'C:\Users\plantedone' to 'C:\Users\plantedtwo'`,
		`C:\Users\Public to C:\Users\plantedtwo\x`,
	} {
		got := Clean(in, 2000)
		if strings.Contains(got, "planted") {
			t.Errorf("%q: a name is left: %q", in, got)
		}
		if again := Clean(got, 2000); again != got {
			t.Errorf("%q: not stable: %q", in, again)
		}
	}
}
