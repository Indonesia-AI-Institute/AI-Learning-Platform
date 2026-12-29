package utils

import (
	"crypto/rand"
	"errors"
	"io"
	"testing"
)

type noRandom struct{}

func (noRandom) Read([]byte) (int, error) { return 0, errors.New("no random bytes") }

// withoutRandom makes the system's randomness fail for one test.
func withoutRandom(t *testing.T) {
	t.Helper()
	was := rand.Reader
	rand.Reader = noRandom{}
	t.Cleanup(func() { rand.Reader = was })
}

var _ io.Reader = noRandom{}

func TestNothingIsMadeWithoutRandomness(t *testing.T) {
	box, err := NewSecretBox(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	withoutRandom(t)
	for _, c := range []struct {
		name string
		make func() (any, error)
	}{
		{"password hash", func() (any, error) { return HashPassword("a password") }},
		{"sealed secret", func() (any, error) { return box.Seal("key") }},
		{"setup code", func() (any, error) { return NewSetupCode() }},
		{"temporary password", func() (any, error) { return NewTemporaryPassword() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, err := c.make(); err == nil {
				t.Fatalf("got %q without an error", got)
			}
		})
	}
}
