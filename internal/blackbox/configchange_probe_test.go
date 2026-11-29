package blackbox

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BL-811: probe.port, probe.instance and the fetched-certificate pin go through the same checked, audited, rollback-able change path as
// every other setting.

func writeFetchedCert(t *testing.T, folder string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-sql"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	p := FetchedCertPath(folder)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, der, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProbePortChangeIsAuditedAndRollsBack(t *testing.T) {
	g := changeRig(t)
	res, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbePort, Port: 1655})
	if err != nil || res.Line.Result != "applied" {
		t.Fatalf("%+v %v", res, err)
	}
	if got := g.installedCfg(t).Probe.Port; got != 1655 {
		t.Fatalf("port %d", got)
	}
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) != 1 || h.Lines[0].Detail != "probe.port 1655" {
		t.Fatalf("%+v %v", h, err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).Probe.Port; got != 0 {
		t.Errorf("roll-back left the port at %d", got)
	}
}

func TestProbePortAndInstanceReplaceEachOther(t *testing.T) {
	g := changeRig(t)
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbeInstance, Instance: "SQL2022"}); err != nil {
		t.Fatal(err)
	}
	if p := g.installedCfg(t).Probe; p.Instance != "SQL2022" || p.Port != 0 {
		t.Fatalf("%+v", p)
	}
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbePort, Port: 1655}); err != nil {
		t.Fatal(err)
	}
	if p := g.installedCfg(t).Probe; p.Instance != "" || p.Port != 1655 {
		t.Fatalf("setting a port must drop the instance: %+v", p)
	}
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbeInstance, Instance: "SQL2022"}); err != nil {
		t.Fatal(err)
	}
	if p := g.installedCfg(t).Probe; p.Instance != "SQL2022" || p.Port != 0 {
		t.Fatalf("setting an instance must drop the port: %+v", p)
	}
	// Rolling back the last change brings the port (and no instance) back.
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if p := g.installedCfg(t).Probe; p.Instance != "" || p.Port != 1655 {
		t.Fatalf("%+v", p)
	}
	// Clearing works for both words.
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbePort}); err != nil {
		t.Fatal(err)
	}
	if p := g.installedCfg(t).Probe; p.Port != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestProbeChangeRefusals(t *testing.T) {
	g := changeRig(t)
	for name, op := range map[string]ChangeOp{
		"port too big":      {Verb: OpProbePort, Port: 70000},
		"port negative":     {Verb: OpProbePort, Port: -1},
		"instance with dot": {Verb: OpProbeInstance, Instance: "a.b"},
		"instance default":  {Verb: OpProbeInstance, Instance: "MSSQLSERVER"},
		"instance long":     {Verb: OpProbeInstance, Instance: strings.Repeat("a", 17)},
		"instance slash":    {Verb: OpProbeInstance, Instance: `x\y`},
		"cert word":         {Verb: OpProbeCert, Cert: `C:\x.der`},
		"cert empty":        {Verb: OpProbeCert},
		"cert no file":      {Verb: OpProbeCert, Cert: ProbeCertFetched},
	} {
		if _, err := g.m.ChangeConfig(op); !reasonIs(err, ReasonChangeRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if h, _ := g.m.History(); len(h.Lines) != 0 {
		t.Errorf("a refused change was audited: %+v", h.Lines)
	}
}

func TestProbeCertPinsOnlyTheFetchedFile(t *testing.T) {
	g := changeRig(t)
	p := writeFetchedCert(t, g.cfg.Folder)
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbeCert, Cert: ProbeCertFetched}); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).Probe.ServerCertificate; got != p {
		t.Fatalf("pin %q want %q", got, p)
	}
	h, _ := g.m.History()
	if len(h.Lines) != 1 || h.Lines[0].Detail != "probe.serverCertificate fetched" {
		t.Fatalf("%+v", h.Lines)
	}
	// Taking the pin away, then putting it back with roll-back.
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbeCert, Cert: ProbeCertOff}); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).Probe.ServerCertificate; got != "" {
		t.Fatalf("pin still %q", got)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).Probe.ServerCertificate; got != p {
		t.Fatalf("roll-back did not bring the pin back: %q", got)
	}
}

func TestProbeCertRefusesBadFiles(t *testing.T) {
	g := changeRig(t)
	p := FetchedCertPath(g.cfg.Folder)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	op := ChangeOp{Verb: OpProbeCert, Cert: ProbeCertFetched}
	// junk, empty, too big, a folder in its place
	for name, content := range map[string][]byte{"junk": []byte("not a certificate"), "empty": {}, "big": make([]byte, maxFetchedCert+1)} {
		if err := os.WriteFile(p, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := g.m.ChangeConfig(op); !reasonIs(err, ReasonChangeRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_ = os.Remove(p)
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.ChangeConfig(op); !reasonIs(err, ReasonChangeRefused) {
		t.Errorf("directory: %v", err)
	}
	if got := g.installedCfg(t).Probe.ServerCertificate; got != "" {
		t.Errorf("a refused pin was saved: %q", got)
	}
}

func TestProbeCertRefusedWhenACAPairIsSet(t *testing.T) {
	g := changeRig(t)
	writeFetchedCert(t, g.cfg.Folder)
	cur := g.installedCfg(t)
	cur.Probe.Certificate = filepath.Join(g.root, "ca.pem")
	cur.Probe.HostNameInCertificate = "sql.example"
	if _, err := g.m.ApplyConfig(cur); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProbeCert, Cert: ProbeCertFetched}); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("%v", err)
	}
}

func TestRollbackKeepsAnAdminsOtherProbeSettings(t *testing.T) {
	g := changeRig(t)
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatal(err)
	}
	// An administrator sets the CA anchors by hand afterwards; a roll-back must not take them away.
	cur := g.installedCfg(t)
	cur.Probe.Certificate = filepath.Join(g.root, "ca.pem")
	cur.Probe.HostNameInCertificate = "sql.example"
	if _, err := g.m.ApplyConfig(cur); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	p := g.installedCfg(t).Probe
	if p.Certificate == "" || p.HostNameInCertificate != "sql.example" {
		t.Errorf("roll-back removed the CA anchors: %+v", p)
	}
}

func TestProbeSettingsHoldWhateverEnabledSays(t *testing.T) {
	// probe.enabled stays false (the retired Release 1 switch); the port, instance and pin are still saved and read back.
	g := changeRig(t)
	writeFetchedCert(t, g.cfg.Folder)
	for _, op := range []ChangeOp{{Verb: OpProbePort, Port: 1655}, {Verb: OpProbeCert, Cert: ProbeCertFetched}} {
		if _, err := g.m.ChangeConfig(op); err != nil {
			t.Fatal(err)
		}
	}
	p := g.installedCfg(t).Probe
	if p.Enabled || p.Port != 1655 || p.ServerCertificate == "" {
		t.Fatalf("%+v", p)
	}
}
