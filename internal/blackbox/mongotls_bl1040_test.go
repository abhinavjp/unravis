package blackbox

import (
	"fmt"
	"strings"
	"testing"
)

func TestBL1040HelperArgsCarryTheTLSFlagsInBothVariants(t *testing.T) {
	keeperReq := HelperRequest{Op: OpSetMongoCredentials, MongoHandoverID: "id", MongoHandoverPipe: "pipe", MongoAddress: "localhost:27017", MongoAuthDB: "ops", MongoAcceptWide: true,
		MongoTLS: MongoTLS{Mode: "custom", CAFile: `C:\ca.pem`}}
	want := []string{"set-mongo-credentials", "--json", "--secret-handover", "id", "--keeper-pipe", "pipe", "--mongo-address", "localhost:27017", "--auth-db", "ops",
		"--accept-wide", "--mongo-tls", "custom", "--mongo-ca-file", `C:\ca.pem`}
	if got := HelperArgs(keeperReq, ""); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("keeper variant: %v", got)
	}
	pipeReq := HelperRequest{Op: OpSetMongoCredentials, AppPipe: "p", AppNonce: "n", MongoAddress: "localhost:27017", MongoAuthDB: "ops", MongoTLS: MongoTLS{Mode: "system"}}
	wantPipe := []string{"set-mongo-credentials", "--json", "--app-pipe", "p", "--handover-nonce", "n", "--mongo-address", "localhost:27017", "--auth-db", "ops", "--mongo-tls", "system"}
	if got := HelperArgs(pipeReq, ""); fmt.Sprint(got) != fmt.Sprint(wantPipe) {
		t.Errorf("pipe variant: %v", got)
	}
	// nothing new on the line when no TLS is asked for
	plain := HelperRequest{Op: OpSetMongoCredentials, MongoHandoverID: "id", MongoHandoverPipe: "pipe", MongoAddress: "localhost:27017"}
	if got := fmt.Sprint(HelperArgs(plain, "")); strings.Contains(got, "--mongo-tls") || strings.Contains(got, "--mongo-ca-file") {
		t.Errorf("plain: %s", got)
	}
}

func TestBL1040MongoHelperTLSRules(t *testing.T) {
	for _, ok := range []MongoTLS{{}, {Mode: "off"}, {Mode: "system"}, {Mode: "insecure"}, {Mode: "custom", CAFile: `C:\a\ca.pem`}, {Mode: "custom", CAFile: "D:/ca.pem"}} {
		if err := mongoHelperTLS(ok); err != nil {
			t.Errorf("%+v refused: %v", ok, err)
		}
	}
	for _, bad := range []MongoTLS{{Mode: "strict"}, {Mode: "custom"}, {Mode: "custom", CAFile: "ca.pem"}, {Mode: "custom", CAFile: `C:ca.pem`},
		{Mode: "system", CAFile: `C:\ca.pem`}, {CAFile: `C:\ca.pem`}, {Mode: "custom", CAFile: `C:\` + strings.Repeat("a", 260)}, {Mode: "custom", CAFile: "C:\\a\nb"},
		// the helper runs elevated: no share, no device, no rooted path, no stream name
		{Mode: "custom", CAFile: `\\srv\share\ca.pem`}, {Mode: "custom", CAFile: "/etc/ca.pem"}, {Mode: "custom", CAFile: `\\?\C:\ca.pem`},
		{Mode: "custom", CAFile: `\\.\pipe\x`}, {Mode: "custom", CAFile: `C:\ca.pem:stream`}} {
		if err := mongoHelperTLS(bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func TestBL1040MongoTLSReasonsHaveWords(t *testing.T) {
	for _, r := range []string{"mongo-tls-needed", "mongo-tls-name", "mongo-tls-untrusted", "mongo-tls-invalid", "mongo-tls-refused", "mongo-ca-file", "mongo-tls-mode"} {
		s, ok := MongoReasonWords(r)
		if !ok || (r != "mongo-tls-invalid" && !strings.HasSuffix(s, "Nothing was saved.")) {
			t.Errorf("%s: %q %v", r, s, ok)
		}
	}
	if s, _ := MongoReasonWords("mongo-tls-needed"); !strings.Contains(s, "Set Encryption to On") {
		t.Errorf("tls-needed: %q", s)
	}
}
