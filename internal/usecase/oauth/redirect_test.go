package oauth

import "testing"

func TestPKCE(t *testing.T) {
	t.Parallel()
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	// RFC 7636 appendix B
	challenge := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if !pkceOK(challenge, verifier) {
		t.Fatal("rfc example should verify")
	}
	if pkceOK(challenge, "nope") {
		t.Fatal("wrong verifier")
	}
}
