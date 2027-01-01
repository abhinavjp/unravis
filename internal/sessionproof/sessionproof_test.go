package sessionproof

import (
	"strings"
	"testing"
)

func TestProofBindsTokenAddressAndNonce(t *testing.T) {
	token := "proof-token-0123456789abcdef0123456789"
	nonce, err := NewNonce()
	if err != nil || !ValidNonce(nonce) {
		t.Fatalf("nonce %q, %v", nonce, err)
	}
	proof := Compute(token, "127.0.0.1:4000", nonce)
	if strings.Contains(proof, token) || len(proof) != 64 {
		t.Fatalf("proof %q", proof)
	}
	if !Verify(token, "127.0.0.1:4000", nonce, proof) {
		t.Fatal("valid proof refused")
	}
	other, _ := NewNonce()
	for name, ok := range map[string]bool{
		"other token":   Verify(token+"x", "127.0.0.1:4000", nonce, proof),
		"other address": Verify(token, "127.0.0.1:4001", nonce, proof),
		"other nonce":   Verify(token, "127.0.0.1:4000", other, proof),
		"empty token":   Verify("", "127.0.0.1:4000", nonce, Compute("", "127.0.0.1:4000", nonce)),
		"not hex":       Verify(token, "127.0.0.1:4000", nonce, strings.Repeat("z", 64)),
		"short":         Verify(token, "127.0.0.1:4000", nonce, proof[:62]),
		"upper nonce":   Verify(token, "127.0.0.1:4000", strings.ToUpper(nonce), Compute(token, "127.0.0.1:4000", strings.ToUpper(nonce))),
	} {
		if ok {
			t.Errorf("%s: proof accepted", name)
		}
	}
	if ValidNonce(strings.Repeat("a", 63)) || ValidNonce(strings.Repeat("a", 65)) || ValidNonce("") {
		t.Error("nonce of the wrong length accepted")
	}
}

// The same fixed vectors are in web/tests/returnProof.test.cjs: the page and the app must compute the same proofs.
const (
	vectorSecret = "return-proof-secret-0123456789abcdef"
	vectorNonce  = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	vectorPort   = 51234
	vectorSalt   = "ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100"
)

func TestReturnProofVectorsAreFixedAndDistinct(t *testing.T) {
	client := ReturnClientProof(vectorSecret, vectorPort, vectorNonce)
	same := ReturnServerProof(vectorSecret, vectorPort, vectorNonce, "")
	server := ReturnServerProof(vectorSecret, vectorPort, vectorNonce, vectorSalt)
	code := ReturnLaunchCode(vectorSecret, vectorPort, vectorNonce, vectorSalt)
	got := []string{client, same, server, code}
	want := []string{"0f02f12d280c2c432d64155dfb8ced94b3940dd495262d42f37835c73a4bd0e8", "71ed281b4e8b9283763f813a18c4b49236893f846c7869411230f19be1e9b01f", "8f439c43d0155acec6d0f3f655c33568077869cf1be7755d9c0f501f476be3c6", "e3348fb4903809e348018d5a4ef382a20d441fd0284225d85f9e4762bc23663d"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("vector %d = %s, want %s", i, got[i], want[i])
		}
	}
	if !VerifyReturnClient(vectorSecret, vectorPort, vectorNonce, client) {
		t.Fatal("the client proof must verify")
	}
	for name, ok := range map[string]bool{
		"the server proof":  VerifyReturnClient(vectorSecret, vectorPort, vectorNonce, server),
		"another port":      VerifyReturnClient(vectorSecret, vectorPort+1, vectorNonce, client),
		"another secret":    VerifyReturnClient("other-secret-0123456789abcdef0123456789", vectorPort, vectorNonce, client),
		"another nonce":     VerifyReturnClient(vectorSecret, vectorPort, strings.Repeat("0", 64), client),
		"an empty secret":   VerifyReturnClient("", vectorPort, vectorNonce, client),
		"a short proof":     VerifyReturnClient(vectorSecret, vectorPort, vectorNonce, client[:10]),
		"a malformed nonce": VerifyReturnClient(vectorSecret, vectorPort, "xyz", client),
	} {
		if ok {
			t.Errorf("%s must not verify", name)
		}
	}
}
