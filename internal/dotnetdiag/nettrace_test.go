package dotnetdiag

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

// readAll reads a whole stream and returns how many counter values it gave.
func readAll(b []byte) (n int, done bool, err error) {
	s := newStreamReader(bytes.NewReader(b), func(string, values) { n++ })
	if _, err = s.preamble(); err != nil {
		return n, false, err
	}
	for {
		done, err = s.object()
		if err != nil || done {
			return n, done, err
		}
	}
}

// counters-net8.nettrace is a counter session captured from a .NET 8 ASP.NET Core program under load.
func TestNetTraceRealStream(t *testing.T) {
	b, err := os.ReadFile("testdata/counters-net8.nettrace")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	s := newStreamReader(bytes.NewReader(b), func(p string, v values) {
		got[p+"/"+v.name] = v.mean + v.increment
		if !(v.secs > 0) {
			t.Errorf("%s: no interval", v.name)
		}
	})
	if _, err := s.preamble(); err != nil {
		t.Fatal(err)
	}
	for {
		done, err := s.object()
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	for _, c := range counterTable {
		if _, ok := got[c.provider+"/"+c.name]; !ok {
			t.Errorf("%s %s not read", c.provider, c.name)
		}
	}
	if got[providerHosting+"/requests-per-second"] <= 0 {
		t.Error("the captured program was under load")
	}
}

func TestNetTraceCutAndDamagedStreams(t *testing.T) {
	b, err := os.ReadFile("testdata/counters-net8.nettrace")
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(b); n += 97 {
		if _, done, err := readAll(b[:n]); done || err == nil {
			t.Fatalf("a stream cut at %d was accepted", n)
		}
	}
	for i := PreambleLen; i < len(b); i += 41 {
		c := bytes.Clone(b)
		c[i] ^= 0xff
		_, _, _ = readAll(c) // must neither panic nor hang
	}
}

func FuzzNetTrace(f *testing.F) {
	b, err := os.ReadFile("testdata/counters-net8.nettrace")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(b[:PreambleLen+600])
	f.Add(b)
	f.Fuzz(func(_ *testing.T, b []byte) { _, _, _ = readAll(b) })
}

// Nested empty objects cost no payload, so the field limit counts all levels of one record.
func TestNetTraceFieldLimitCountsNesting(t *testing.T) {
	var b []byte
	b = binary.LittleEndian.AppendUint32(b, 40)
	for range 40 {
		b = binary.LittleEndian.AppendUint32(b, tcObject)
		b = binary.LittleEndian.AppendUint32(b, 40)
		for range 40 {
			b = binary.LittleEndian.AppendUint32(b, tcInt32)
			b = append(b, 0, 0)
		}
		b = append(b, 0, 0)
	}
	c, left := &cursor{b: b}, maxFields
	if f := readFields(c, 0, &left); f != nil || !c.bad {
		t.Fatal("1,640 fields were kept")
	}
}
