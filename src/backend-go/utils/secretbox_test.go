package utils

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestSecretBox(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	box, err := NewSecretBox(key)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := NewSecretBox(bytes.Repeat([]byte{8}, 32))
	sealed, err := box.Seal("sk-or-v1-secret")
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	wrongID := bytes.Clone(sealed)
	wrongID[0] = 2

	cases := []struct {
		name    string
		box     *SecretBox
		sealed  []byte
		want    string
		wantErr bool
	}{
		{"round trip", box, sealed, "sk-or-v1-secret", false},
		{"another key cannot read it", other, sealed, "", true},
		{"tampered ciphertext", box, tampered, "", true},
		{"unknown key ID", box, wrongID, "", true},
		{"too short", box, sealed[:5], "", true},
		{"empty", box, nil, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.box.Open(c.sealed)
			if c.wantErr {
				if !errors.Is(err, ErrSecretUnreadable) {
					t.Fatalf("err = %v, want ErrSecretUnreadable", err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("Open = %q, %v; want %q", got, err, c.want)
			}
		})
	}

	t.Run("plaintext never stored", func(t *testing.T) {
		if strings.Contains(string(sealed), "secret") {
			t.Fatal("sealed value holds the plaintext")
		}
	})
	t.Run("each seal has its own nonce", func(t *testing.T) {
		again, _ := box.Seal("sk-or-v1-secret")
		if bytes.Equal(again, sealed) {
			t.Fatal("two seals of one value are equal")
		}
	})
	t.Run("key must be 32 bytes", func(t *testing.T) {
		if _, err := NewSecretBox([]byte("short")); err == nil {
			t.Fatal("short key accepted")
		}
	})
}
