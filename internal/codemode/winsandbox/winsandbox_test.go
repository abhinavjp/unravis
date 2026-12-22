package winsandbox

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func full() confinement {
	return confinement{appContainer: true, lpac: true, ownContainer: true, image: true, inJob: true, jobLimits: true, jobUI: true, noWin32k: true, noFsctl: true,
		noChildren: true, noDynamic: true, aslr: true,
		strictHandle: true, noExtensions: true, noFonts: true, imageLoad: true}
}

// Every layer is needed: a worker that misses any single one is refused.
func TestEveryMissingLayerIsRefused(t *testing.T) {
	if err := full().check(); err != nil {
		t.Fatalf("the full confinement is refused: %v", err)
	}
	n := reflect.TypeFor[confinement]().NumField()
	for i := range n {
		c := full()
		f := reflect.ValueOf(&c).Elem().Type().Field(i)
		// The fields are unexported, so each is switched by name; a new field without a case here fails the test.
		switch f.Name {
		case "appContainer":
			c.appContainer = false
		case "lpac":
			c.lpac = false
		case "capabilities":
			c.capabilities = 1
		case "ownContainer":
			c.ownContainer = false
		case "image":
			c.image = false
		case "jobLimits":
			c.jobLimits = false
		case "jobUI":
			c.jobUI = false
		case "noFsctl":
			c.noFsctl = false
		case "inJob":
			c.inJob = false
		case "noWin32k":
			c.noWin32k = false
		case "noChildren":
			c.noChildren = false
		case "aslr":
			c.aslr = false
		case "noDynamic":
			c.noDynamic = false
		case "strictHandle":
			c.strictHandle = false
		case "noExtensions":
			c.noExtensions = false
		case "noFonts":
			c.noFonts = false
		case "imageLoad":
			c.imageLoad = false
		default:
			t.Fatalf("no case for %s", f.Name)
		}
		if err := c.check(); !errors.Is(err, ErrNotConfined) {
			t.Errorf("%s missing: got %v", f.Name, err)
		}
	}
}

// A build without a pin (every build until the worker ships) starts nothing.
func TestDefaultWithoutAPinIsUnavailable(t *testing.T) {
	if PinnedWorkerSHA256 != "" {
		t.Fatal("the source must not carry a pin")
	}
	s, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.exe, WorkerDirName) {
		t.Errorf("worker path %q", s.exe)
	}
	if err := s.Available(); err == nil {
		t.Fatal("an unpinned build says the sandbox is available")
	}
	if w, err := s.Start(t.Context(), struct{ AllowDegraded bool }{true}); err == nil || w != nil {
		t.Fatalf("an unpinned build started a worker: %v", err)
	}
}
