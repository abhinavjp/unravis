//go:build windows

package blackbox

import "testing"

// The real read on this PC: the labelled read answers the same drives as the plain one, each fixed drive has a size, and the
// Skip filter leaves the other letters out.
func TestOSVolumesRealRead(t *testing.T) {
	plain := OSVolumes{}.Volumes()
	var first string
	for _, v := range plain {
		if v.Fixed {
			first = v.Letter
			break
		}
	}
	if first == "" {
		t.Skip("no fixed drive on this PC")
	}
	for _, v := range plain {
		if v.Label != "" {
			t.Fatalf("the plain read must not ask for labels: %+v", v)
		}
		if v.Type == "" {
			t.Fatalf("every drive has a type: %+v", v)
		}
		if v.Fixed && (v.Err != nil || v.Info.Total == 0) {
			t.Fatalf("fixed drive %s unreadable: %+v", v.Letter, v)
		}
	}
	only := OSVolumes{Labels: true, Skip: func(l string) bool { return l != first }}.Volumes()
	if len(only) != 1 || only[0].Letter != first || only[0].Info.Total == 0 {
		t.Fatalf("skip kept %+v, want only %s", only, first)
	}
	t.Logf("%s: label %q", first, only[0].Label)
}

// The real share reader on a folder of this PC, and Windows' own answer for a path that is not there.
func TestOSSharesRealRead(t *testing.T) {
	info, err := OSShares{}.Read(`C:\Windows`)
	if err != nil || info.Total == 0 {
		t.Fatalf("C: Windows folder: %+v, %v", info, err)
	}
	// A letter this PC does not have: Windows says path not found, and that is a definite answer.
	have := map[string]bool{}
	for _, v := range (OSVolumes{}).Volumes() {
		have[v.Letter] = true
	}
	for l := 'Z'; l >= 'A'; l-- {
		if have[string(l)] {
			continue
		}
		_, err := OSShares{}.Read(string(l) + `:\nosuch`)
		reason, definite := classifyDiskErr(err)
		if err == nil || !definite || reason != ReasonNotFound {
			t.Fatalf("%c: err %v -> %q %v, want Windows' path-not-found", l, err, reason, definite)
		}
		return
	}
}
