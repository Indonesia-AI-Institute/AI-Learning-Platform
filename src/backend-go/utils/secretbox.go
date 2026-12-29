package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
)

// SecretBox seals short secrets (AI provider keys) for storage with
// AES-256-GCM under ENCRYPTION_KEY (PRD NFR Secrets, D-027 Q-1). A sealed
// value is the key ID, the nonce and the ciphertext with its tag, so a
// later key rotation can tell which key sealed it.
type SecretBox struct {
	aead cipher.AEAD
}

// secretKeyID marks values sealed with the current ENCRYPTION_KEY.
const secretKeyID byte = 1

var ErrSecretUnreadable = errors.New("the stored secret cannot be read with this ENCRYPTION_KEY")

func NewSecretBox(key []byte) (*SecretBox, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes, got %d", len(key))
	}
	block, _ := aes.NewCipher(key)  // fails only on the key's length, checked above
	aead, _ := cipher.NewGCM(block) // fails only on a block size that is not AES's
	return &SecretBox{aead: aead}, nil
}

func (b *SecretBox) Seal(plain string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := append([]byte{secretKeyID}, nonce...)
	return b.aead.Seal(out, nonce, []byte(plain), []byte{secretKeyID}), nil
}

func (b *SecretBox) Open(sealed []byte) (string, error) {
	n := b.aead.NonceSize()
	if len(sealed) < 1+n+b.aead.Overhead() || sealed[0] != secretKeyID {
		return "", ErrSecretUnreadable
	}
	plain, err := b.aead.Open(nil, sealed[1:1+n], sealed[1+n:], sealed[:1])
	if err != nil {
		return "", ErrSecretUnreadable
	}
	return string(plain), nil
}
