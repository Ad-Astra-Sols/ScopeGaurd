package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

func New(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("master key must be 32 bytes")
	}
	b, _ := aes.NewCipher(key)
	return cipher.NewGCMWithRandomNonce(b)
}
