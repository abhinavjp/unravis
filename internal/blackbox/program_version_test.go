package blackbox

import "testing"

func TestUpdateAvailableRules(t *testing.T) {
	cases := []struct {
		recorder, program string
		want              bool
	}{
		{"1.0.0", "1.0.0", false},
		{"0.9.0", "1.0.0", true},
		{"dev", "1.0.0", true},
		{"1.0.0", "dev", true},
		{"", "1.0.0", true}, // an older or stopped recorder reports nothing
		{"1.0.0", "", false},
		{"", "", false},
		{"1.2.0", "1.1.9", false},    // Unravis rolled back, newer recorder kept: no downgrade offer
		{"v1.10.0", "v1.9.0", false}, // numeric, not text, order
		{"1.9.0", "v1.10.0", true},
		{"1.0", "1.0.0", false},       // missing parts count as zero
		{"1.0.0-rc1", "1.0.0", false}, // a suffix does not make it older
		{"abc", "1.0.0", true},        // not comparable: any difference offers it
	}
	for _, c := range cases {
		if got := UpdateAvailable(c.recorder, c.program); got != c.want {
			t.Fatalf("UpdateAvailable(%q, %q) = %v, want %v", c.recorder, c.program, got, c.want)
		}
	}
}

// WO05-F01: every release of this product is a pre-release ("0.1.0-rc.90"), so a
// comparison that ignored the suffix called every rc the same release and never
// offered the update. Two suffixes on the same numbers are ordered by semver.
func TestUpdateAvailableOrdersPreReleases(t *testing.T) {
	cases := []struct {
		recorder, program string
		want              bool
	}{
		{"0.1.0-rc.86", "0.1.0-rc.90", true},
		{"0.1.0-rc.90", "0.1.0-rc.86", false}, // a newer recorder is never downgraded
		{"0.1.0-rc.90", "0.1.0-rc.90", false},
		{"0.1.0-rc.9", "0.1.0-rc.10", true},        // numbers, not text
		{"v0.1.0-rc.90", "0.1.0-rc.90+abc", false}, // "v" and build metadata are not a difference
		{"0.1.0-rc.90", "0.1.1-rc.1", true},        // the numbers decide first
		{"0.1.1-rc.1", "0.1.0-rc.90", false},
		{"1.0.0-alpha", "1.0.0-alpha.1", true}, // a shorter list is older
		{"1.0.0-alpha.1", "1.0.0-beta", true},
		{"1.0.0-rc1", "1.0.0-rc2", true},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", true},       // a number is below text
		{"0.1.0-rc.91", "0.1.0-rc.90-5-gabc1234", false},  // a local build past rc.90 is not newer than rc.91
		{"0.1.0-rc.91", "0.1.0-rc.91-dirty", false},       // nor is a dirty build of the same release
		{"0.1.0-rc.90", "0.1.0-rc.90-12-gdef5678", false}, // a local build of the same release is the same release
		{"0.1.0-rc.90", "0.1.0-rc.91-3-g0a1b2c3-dirty", true},
	}
	for _, c := range cases {
		if got := UpdateAvailable(c.recorder, c.program); got != c.want {
			t.Errorf("UpdateAvailable(%q, %q) = %v, want %v", c.recorder, c.program, got, c.want)
		}
	}
}
