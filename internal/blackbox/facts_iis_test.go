package blackbox

import (
	"strings"
	"testing"
)

const iisConfigFixture = `<configuration><system.applicationHost>
<applicationPools>
  <add name="Payroll" managedRuntimeVersion="v4.0"><processModel identityType="SpecificUser" userName="svc" password="x1" /></add>
  <add name="Api" />
</applicationPools>
<sites>
  <site name="Payroll" id="1"><application path="/" applicationPool="Payroll" />
    <bindings><binding protocol="https" bindingInformation="*:443:payroll.example" /></bindings></site>
</sites>
</system.applicationHost></configuration>`

// BL-798: a changed binding or pool setting changes its fingerprint; a password never does.
func TestBL798IISConfigFingerprints(t *testing.T) {
	b, p, err := iisConfigFacts([]byte(iisConfigFixture))
	if err != nil || b.Count != 1 || p.Count != 2 {
		t.Fatalf("bindings %+v pools %+v err %v", b, p, err)
	}
	changed := func(old, new string) (bool, bool) {
		b2, p2, err := iisConfigFacts([]byte(strings.Replace(iisConfigFixture, old, new, 1)))
		if err != nil {
			t.Fatal(err)
		}
		return b2.Hash != b.Hash, p2.Hash != p.Hash
	}
	if bc, pc := changed(`password="x1"`, `password="x2"`); bc || pc {
		t.Fatal("a password changed a fingerprint")
	}
	if bc, pc := changed(`*:443:`, `*:444:`); !bc || pc {
		t.Fatal("a changed port must change the bindings only")
	}
	if bc, pc := changed(`v4.0`, `v2.0`); bc || !pc {
		t.Fatal("a changed runtime must change the pools only")
	}
	if _, _, err := iisConfigFacts([]byte(iisConfigFixture[:200])); err == nil {
		t.Fatal("a half-written file gave a fingerprint")
	}
}
