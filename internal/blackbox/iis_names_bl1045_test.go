package blackbox

import "testing"

// BL-1045: a site with no name of its own shows its number only, never "12, W3SVC12".
func TestBL1045IISShownName(t *testing.T) {
	for _, c := range []struct{ id, name, want string }{
		{"12", "Shop", "Shop"}, {"12", "", ""}, {"12", "12", ""}, {"012", "12", ""}, {"12", "W3SVC12", ""}, {"12", "w3svc12", ""}, {"2", "12", "12"},
	} {
		if got := iisShownSiteName(c.id, c.name); got != c.want {
			t.Errorf("iisShownSiteName(%q, %q) = %q, want %q", c.id, c.name, got, c.want)
		}
	}
	if IISShownName("W3SVC12", "12") != "" || IISShownName("W3SVC12", "Shop") != "Shop" {
		t.Error("IISShownName")
	}
	if got := iisSiteShown("12", "Shop"); got != "Shop (W3SVC12)" {
		t.Errorf("named: %q", got)
	}
	if got := iisSiteShown("12", "12"); got != "W3SVC12" {
		t.Errorf("nameless: %q", got)
	}
	if got := iisSiteShown("0", ""); got != "W3SVC0" {
		t.Errorf("zero: %q", got)
	}
}
