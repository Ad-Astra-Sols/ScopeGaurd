package webhook

import "testing"

func TestSignature(t *testing.T) {
	body := []byte("Hello, World!")
	sig := "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17"
	key := "It's a Secret to Everybody"
	if !Valid(key, sig, body) || Valid("", sig, body) || Valid(key, "", body) || Valid(key, sig, nil) {
		t.Fatal("signature validation")
	}
}
