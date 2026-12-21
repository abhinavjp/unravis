// Package timewintest holds the shared cross-door window fixture loader.
package timewintest

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// GoldenCase is one row of testdata/golden.json: the same window every door must judge the same way.
type GoldenCase struct {
	Name, From, To string
	OK             bool
}

// LoadGolden reads the shared fixture. Each door's own test calls it from its package (path relative to that package).
func LoadGolden(t testing.TB, path string) (time.Time, []GoldenCase) {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // test fixture path chosen by the calling test
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Now   time.Time
		Cases []GoldenCase
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f.Now, f.Cases
}
