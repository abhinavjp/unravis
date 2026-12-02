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

// The same fixed vectors are in web/tests/updateRestart.test.cjs: the page and the app must compute the same proofs.
const (
	vectorToken = "return-proof-token-0123456789abcdef"
	vectorNonce = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	vectorPort  = 51234
)

func TestReturnProofVectorsAreFixedAndDistinct(t *testing.T) {
	client := ReturnClientProof(vectorToken, vectorPort, vectorNonce)
	server := ReturnServerProof(vectorToken, vectorPort, vectorNonce)
	if client != "1cf55c14c8f2831b324deb2a1a1959307f51c4910ba5bcbaa53bb4fe97dbe828" || server != "9cc6df610899e75911670288c82cff035194bb6785d58fa6ee7fae0bd3a145b5" {
		t.Fatalf("client=%s server=%s", client, server)
	}
	if !VerifyReturnClient(vectorToken, vectorPort, vectorNonce, client) {
		t.Fatal("the client proof must verify")
	}
	for name, ok := range map[string]bool{
		"the server proof":  VerifyReturnClient(vectorToken, vectorPort, vectorNonce, server),
		"another port":      VerifyReturnClient(vectorToken, vectorPort+1, vectorNonce, client),
		"another token":     VerifyReturnClient("other-token-0123456789abcdef0123456789", vectorPort, vectorNonce, client),
		"another nonce":     VerifyReturnClient(vectorToken, vectorPort, strings.Repeat("0", 64), client),
		"an empty token":    VerifyReturnClient("", vectorPort, vectorNonce, client),
		"a short proof":     VerifyReturnClient(vectorToken, vectorPort, vectorNonce, client[:10]),
		"a malformed nonce": VerifyReturnClient(vectorToken, vectorPort, "xyz", client),
	} {
		if ok {
			t.Errorf("%s must not verify", name)
		}
	}
}
