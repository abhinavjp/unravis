package main

import (
	"errors"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// Every settings line the doctor offers to copy is one this program's own parser and settings rules accept.
func TestDoctorCollectionSettingLinesAreRealCommands(t *testing.T) {
	groups := []string{}
	for _, col := range blackbox.Catalogue() {
		if col.Group != "" && !col.Always && col.ID != "counters.extra" {
			groups = append(groups, col.Group)
		}
	}
	for _, kind := range bbsql.ExtrasForProfile(bbsql.ProfileEverything) {
		groups = append(groups, "sql:"+kind)
	}
	for _, group := range groups {
		c, ok := blackbox.RebuildCollection(group, blackbox.CollectionOff)
		if !ok || len(c.Fix) != 1 {
			t.Fatalf("%s: %+v", group, c)
		}
		_, cmd, found := strings.Cut(c.Fix[0], "unravis-blackbox config set ")
		if !found {
			t.Fatalf("%s: not a config set line: %q", group, c.Fix[0])
		}
		op, err := parseSetArgs(strings.Fields(cmd), "")
		if err != nil {
			t.Errorf("%s: %q does not parse: %v", group, c.Fix[0], err)
			continue
		}
		cfg := blackbox.Default()
		cfg.Name, cfg.Folder, cfg.LogPaths = "prod-box", t.TempDir(), []string{t.TempDir()} // the defaults are Windows paths
		if _, err := op.Apply(cfg); err != nil {
			t.Errorf("%s: %q is refused: %v (%v)", group, c.Fix[0], err, errors.Unwrap(err))
		}
	}
}
