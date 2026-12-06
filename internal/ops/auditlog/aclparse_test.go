package auditlog

import (
	"reflect"
	"testing"
)

const meSID = "S-1-5-21-1111111111-2222222222-3333333333-1001"

func TestUntrustedWritersReadsTheDACL(t *testing.T) {
	cases := []struct {
		name string
		sddl string
		want []string
	}{
		{"a new folder: SYSTEM, Administrators and me", "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + meSID + ")", nil},
		{"the same with SIDs written out", "D:P(A;OICI;FA;;;S-1-5-18)(A;OICI;FA;;;S-1-5-32-544)", nil},
		{"users may write", "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FW;;;BU)", []string{"BU"}},
		{"authenticated users with a write mask", "D:P(A;;0x2;;;AU)", []string{"AU"}},
		{"everyone with generic all", "D:(A;;GA;;;WD)", []string{"WD"}},
		{"append only is still a write", "D:(A;;0x4;;;IU)", []string{"IU"}},
		{"delete", "D:(A;;SD;;;BU)", []string{"BU"}},
		{"write dac", "D:(A;;WD;;;BU)", []string{"BU"}},
		{"write owner", "D:(A;;WO;;;BU)", []string{"BU"}},
		{"another user", "D:P(A;OICI;FA;;;S-1-5-21-9-9-9-1200)", []string{"S-1-5-21-9-9-9-1200"}},
		{"read and execute only is fine", "D:P(A;OICI;FRFX;;;BU)(A;;0x120089;;;AU)(A;;0x100001;;;WD)", nil},
		{"a deny entry takes rights away", "D:P(D;OICI;FA;;;BU)(A;OICI;FA;;;SY)", nil},
		{"creator owner on files", "D:P(A;OICIIO;FA;;;CO)(A;OICI;FA;;;SY)", nil},
		{"an unknown right code fails closed", "D:(A;;ZZ;;;BU)", []string{"BU"}},
		{"an unreadable entry fails closed", "D:(A;;FA)", []string{"?"}},
		{"a conditional entry", "D:(XA;;FA;;;WD;(Member_of {SID(BA)}))", []string{"WD"}},
		{"no DACL at all (everyone has access)", "O:BAG:SY", []string{"?"}},
		{"nothing", "", []string{"?"}},
		{"NO_ACCESS_CONTROL", "D:NO_ACCESS_CONTROL", []string{"?"}},
		{"an empty DACL", "D:P", nil},
		{"upper and lower case hex", "D:(A;;0X2;;;BU)(A;;0x4;;;BU)", []string{"BU", "BU"}},
		{"the owner is only read from the DACL part", "O:BAG:SYD:P(A;OICI;FA;;;SY)", nil},
	}
	for _, c := range cases {
		got := untrustedWriters(c.sddl, meSID)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q gave %v, want %v", c.name, c.sddl, got, c.want)
		}
	}
	if got := untrustedWriters("D:P(A;OICI;FA;;;"+meSID+")", "S-1-5-21-1-1-1-1"); len(got) != 1 {
		t.Errorf("a user who is not the trusted one: %v", got)
	}
}
