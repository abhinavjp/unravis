//go:build windows

package blackbox

import (
	"testing"
	"time"
)

func TestNewSQLPortSourceWindows(t *testing.T) {
	src := NewSQLPortSource()
	instances, err := src.Instances()
	if err != nil {
		t.Fatalf("Instances() error = %v", err)
	}
	// Tolerate "SQL Server not installed" (empty list) as well as installed instances.
	candidates, err := DetectSQLPorts(src, func(int, time.Duration) error { return nil })
	if err != nil {
		t.Fatalf("DetectSQLPorts() error = %v", err)
	}
	_ = instances
	_ = candidates
}
