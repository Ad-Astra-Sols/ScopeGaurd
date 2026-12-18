package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func Valid(secret, signature string, body []byte) bool {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	return secret != "" && hmac.Equal([]byte(signature), []byte("sha256="+hex.EncodeToString(h.Sum(nil))))
}
