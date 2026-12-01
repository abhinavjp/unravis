package blackbox

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeVolumes struct {
	list  []VolumeRead
	calls int
}

func (f *fakeVolumes) Volumes() []VolumeRead { f.calls++; return f.list }

func fixedVol(letter string) VolumeRead {
	return VolumeRead{Letter: letter, Fixed: true, Info: DiskInfo{Free: 25, Total: 100}}
}

func TestVolumesOnlyFixedAndReadable(t *testing.T) {
	f := &fakeVolumes{list: []VolumeRead{
		fixedVol("C"),
		{Letter: "E"}, // removable
		{Letter: "D", Fixed: true, Err: errors.New("not ready")},
		fixedVol("F"),
	}}
	c := volumeCache{lister: f}
	got := c.get(time.Unix(1000, 0))
	if len(got) != 2 || got[0].D != "C" || got[1].D != "F" {
		t.Fatalf("got %+v, want only C and F", got)
	}
	if got[0].P != 25 || got[0].F != 25 {
		t.Fatalf("got %+v, want 25 percent and 25 bytes", got[0])
	}
}

func TestVolumesCapAt16(t *testing.T) {
	var l []VolumeRead
	for i := 0; i < 17; i++ {
		l = append(l, fixedVol(string(rune('A'+i))))
	}
	got := fixedVolumes(l)
	if len(got) != MaxVolumes || got[len(got)-1].D != "P" {
		t.Fatalf("got %d volumes, last %+v; want 16 and the 17th (Q) dropped", len(got), got[len(got)-1])
	}
}

func TestVolumesCachedForAMinute(t *testing.T) {
	f := &fakeVolumes{list: []VolumeRead{fixedVol("C")}}
	c := volumeCache{lister: f}
	t0 := time.Unix(1000, 0)
	for _, d := range []time.Duration{0, 20 * time.Second, 40 * time.Second} {
		c.get(t0.Add(d))
	}
	if f.calls != 1 {
		t.Fatalf("lister called %d times over 3 samples in a minute, want 1", f.calls)
	}
	c.get(t0.Add(61 * time.Second))
	if f.calls != 2 {
		t.Fatalf("lister called %d times after a minute, want 2", f.calls)
	}
}

func TestVolumesNilListerRecordsNone(t *testing.T) {
	var c volumeCache
	if got := c.get(time.Now()); got != nil {
		t.Fatalf("got %+v, want none", got)
	}
}

func TestVolumesJSONUnder1KB(t *testing.T) {
	var l []VolumeRead
	for i := 0; i < 16; i++ {
		l = append(l, VolumeRead{Letter: string(rune('A' + i)), Fixed: true, Info: DiskInfo{Free: 999999999999, Total: 3000000000001}})
	}
	b, err := json.Marshal(Sample{Volumes: fixedVolumes(l)})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) >= 1024 {
		t.Fatalf("16 volumes add %d bytes, want under 1024", len(b))
	}
	t.Logf("16 volumes, whole sample line: %d bytes", len(b))
}

func TestVolumesOmittedWhenEmpty(t *testing.T) {
	b, _ := json.Marshal(Sample{})
	if string(b) != `{"v":0,"run":"","seq":0,"t":"0001-01-01T00:00:00Z"}` {
		t.Fatalf("empty sample changed: %s", b)
	}
}
