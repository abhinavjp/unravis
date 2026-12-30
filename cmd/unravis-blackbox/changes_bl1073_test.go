package main

import (
	"bytes"
	"testing"
)

func TestBL1073ChangesVerbsTakeOnlyTheirOwnFlags(t *testing.T) {
	for _, args := range [][]string{
		{"changes-undo"},
		{"changes-undo", "--expect-seq", "0"},
		{"changes-undo", "--expect-seq", "1", "--config", "x"},
		{"changes-list", "--expect-seq", "1"},
		{"changes-list", "--confirm-query-text"},
		{"config", "rollback", "--expect-seq", "1"},
	} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut, realDeps()); code != exitUsage {
			t.Errorf("%v: exit %d, want usage (%s)", args, code, errOut.String())
		}
	}
}
