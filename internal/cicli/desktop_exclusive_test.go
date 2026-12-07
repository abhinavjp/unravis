package cicli

import (
	"os"
	"reflect"
	"testing"
)

func TestEngineCommandPreservesChildPrefix(t *testing.T) {
	saved := ChildPrefix
	t.Cleanup(func() { ChildPrefix = saved })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range [][]string{nil, {"ci"}} {
		ChildPrefix = prefix
		if got, want := engineCommand(), append([]string{exe}, prefix...); !reflect.DeepEqual(got, want) {
			t.Fatalf("engine command = %v, want %v", got, want)
		}
	}
}
