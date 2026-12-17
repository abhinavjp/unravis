package importer

import (
	"errors"
	"testing"
)

func TestHostFilerRule(t *testing.T) {
	listed := func(n string) (HostHint, bool) {
		switch n {
		case "web-a":
			return HostHint{Label: "web-a"}, true
		case "web-p":
			return HostHint{Label: "picked"}, true
		case "blank":
			return HostHint{}, true // found but no label: not a listing
		}
		return HostHint{}, false
	}
	picked := &HostHint{Label: "picked"}

	// Discovery (host map wired, no fallback): an unlisted name is refused.
	f := NewHostFiler(Options{Hosts: listed, Host: picked})
	if _, err := f.File("lnx-x"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("discovery, unlisted: %v", err)
	}
	if h, err := f.File("web-a.corp.example.test"); err != nil || h.Label != "web-a" {
		t.Fatalf("fully qualified listed name: %+v %v", h, err)
	}
	if _, err := f.File("blank"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("listing without a label: %v", err)
	}

	// Explicit import: one unlisted machine goes under the picked host, in any
	// spelling; a second one is refused.
	f = NewHostFiler(Options{Hosts: listed, Host: picked, AllowUnlistedHost: true})
	for _, n := range []string{"LNX-X", "lnx-x.", " lnx-x"} {
		if h, err := f.File(n); err != nil || h.Label != "picked" {
			t.Fatalf("explicit, unlisted %q: %+v %v", n, h, err)
		}
	}
	if _, err := f.File("lnx-y"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("explicit, second unlisted machine: %v", err)
	}
	// A listed name under the picked label after an unlisted one is refused too.
	f = NewHostFiler(Options{Hosts: listed, Host: picked, AllowUnlistedHost: true})
	if _, err := f.File("lnx-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.File("web-p"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("listed as picked after an unlisted machine: %v", err)
	}
	// ... and the other way round.
	f = NewHostFiler(Options{Hosts: listed, Host: picked, AllowUnlistedHost: true})
	if _, err := f.File("web-p"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.File("lnx-x"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("unlisted after a listed name under the picked label: %v", err)
	}
	// Explicit import with no picked host: nothing to fall back to.
	f = NewHostFiler(Options{Hosts: listed, AllowUnlistedHost: true})
	if _, err := f.File("lnx-x"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("no picked host: %v", err)
	}
	// No host map wired (unit-test path): the picked host stands for one name.
	f = NewHostFiler(Options{Host: picked})
	if h, err := f.File("lnx-x"); err != nil || h.Label != "picked" {
		t.Fatalf("no host map: %+v %v", h, err)
	}
	if _, err := f.File("lnx-y"); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("no host map, second name: %v", err)
	}
}
