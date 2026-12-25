package dbhealth

import (
	"errors"
	"regexp"
	"testing"
)

// HOTFIX-TRUST (BL-1208): the certificate sentence depends on what was sent. A person is never told to tick a box that is already ticked, nor to tick
// one for a server on another computer (BBC-06: skipping the certificate check is for SQL Server on this PC only).

var tickAsk = regexp.MustCompile(`(?i)\btick\b`)

func withThisPC(t *testing.T, thisPC bool) {
	t.Helper()
	old := thisPCServer
	thisPCServer = func(string) bool { return thisPC }
	t.Cleanup(func() { thisPCServer = old })
}

func TestCertificateWordsByState(t *testing.T) {
	cases := []struct {
		name         string
		thisPC       bool
		trust        bool
		strict       bool
		wantTick     bool
		mustContain  []string
		mustNotMatch *regexp.Regexp
	}{
		{"another computer, not ticked", false, false, false, false, []string{"install", "this PC"}, tickAsk},
		{"another computer, ticked", false, true, false, false, []string{"install", "this PC"}, tickAsk},
		{"this PC, not ticked", true, false, false, true, []string{"Trust server certificate"}, nil},
		{"this PC, ticked", true, true, false, false, []string{"still failed"}, tickAsk},
		{"this PC, ticked, strict", true, true, true, false, []string{"Strict"}, tickAsk},
	}
	for _, c := range cases {
		got := CertificateWords(c.thisPC, c.trust, c.strict)
		if c.wantTick && !tickAsk.MatchString(got) {
			t.Errorf("%s: should ask to tick: %q", c.name, got)
		}
		if c.mustNotMatch != nil && c.mustNotMatch.MatchString(got) {
			t.Errorf("%s: asks for a tick that is not possible or already there: %q", c.name, got)
		}
		for _, s := range c.mustContain {
			if !regexp.MustCompile(regexp.QuoteMeta(s)).MatchString(got) {
				t.Errorf("%s: %q should contain %q", c.name, got, s)
			}
		}
	}
}

func TestClassifyConnectForCertificateUsesTheTarget(t *testing.T) {
	boom := errors.New("tls: failed to verify certificate: x509: certificate signed by unknown authority")
	withThisPC(t, false)
	remote := classifyConnectFor(boom, SQLTarget{Server: "bg-srv-ext-30", Encrypt: "mandatory"})
	if remote.Code != "certificate" || tickAsk.MatchString(remote.Message) {
		t.Errorf("another computer must not be told to tick: %+v", remote)
	}
	withThisPC(t, true)
	off := classifyConnectFor(boom, SQLTarget{Server: ".", Encrypt: "mandatory"})
	if !tickAsk.MatchString(off.Message) {
		t.Errorf("this PC with the tick off should be told to tick: %+v", off)
	}
	on := classifyConnectFor(boom, SQLTarget{Server: ".", Encrypt: "mandatory", TrustServerCertificate: true})
	if tickAsk.MatchString(on.Message) {
		t.Errorf("the tick is already on, so it must not be asked for again: %+v", on)
	}
	// Anything that is not a certificate failure is unchanged.
	if got := classifyConnectFor(errors.New("i/o timeout"), SQLTarget{Server: "x"}); got.Code != "timeout" {
		t.Errorf("timeout changed: %+v", got)
	}
}

// With no target (the generic classifier) the sentence names no tick at all: it cannot know whether the box is there or ticked.
func TestClassifyConnectWithoutTargetNeverAsksForATick(t *testing.T) {
	e := ClassifyConnect(errors.New("x509: certificate signed by unknown authority"))
	if e.Code != "certificate" || tickAsk.MatchString(e.Message) {
		t.Errorf("%+v", e)
	}
}
