// BL-1018: the recorder's own config set for record.processScope.
package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestConfigSetProcessScope(t *testing.T) {
	for _, v := range []string{"all", "top", "top5", "top10", "top20", "top50", "top100"} {
		op, err := parseSetArgs([]string{"record.processScope", v}, "")
		if err != nil || op.Verb != blackbox.OpProcessScope || op.Scope != v {
			t.Fatalf("%s: %v %+v", v, err, op)
		}
	}
	for _, bad := range [][]string{{"record.processScope"}, {"record.processScope", "top7"}, {"record.processScope", "10"}, {"record.processScope", "all", "extra"}} {
		if _, err := parseSetArgs(bad, ""); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	if _, err := parseSetArgs([]string{"record.processScope", "all"}, "15"); err == nil {
		t.Error("--every was accepted")
	}
	if !strings.Contains(configUsage, "record.processScope top5|top10|top20|top50|top100|all") {
		t.Error("the usage does not list the setting")
	}
	for _, w := range []string{"disk", "4 days", "default"} {
		if !strings.Contains(processScopeNote("all"), w) {
			t.Errorf("the note does not say %q", w)
		}
	}
	cfg := blackbox.Default()
	cfg.Name = "web-a"
	if !strings.Contains(configShowText(cfg, nil), "record.processScope top") {
		t.Error("config show does not say the scope")
	}
}
