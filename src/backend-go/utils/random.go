package utils

import (
	"crypto/rand"
	"crypto/subtle"
	"math/big"
	"strings"
)

// setupCodeAlphabet is Crockford's base32: no I, L, O or U, so a code read
// off a log can be typed back without guessing. 12 characters are 60 bits.
const setupCodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// tempPasswordAlphabet leaves out look-alikes (0/o, 1/l/i) because an admin
// reads the password out to its owner.
const tempPasswordAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func randomString(alphabet string, n int) (string, error) {
	max := big.NewInt(int64(len(alphabet)))
	var b strings.Builder
	for range n {
		i, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[i.Int64()])
	}
	return b.String(), nil
}

// grouped inserts a hyphen every four characters: XXXX-XXXX-XXXX.
func grouped(s string) string {
	var parts []string
	for len(s) > 4 {
		parts = append(parts, s[:4])
		s = s[4:]
	}
	return strings.Join(append(parts, s), "-")
}

// NewSetupCode returns a random first-run setup code, XXXX-XXXX-XXXX.
func NewSetupCode() (string, error) {
	s, err := randomString(setupCodeAlphabet, 12)
	return grouped(s), err
}

// NewTemporaryPassword returns a random password an admin hands to a user,
// xxxx-xxxx-xxxx (about 59 bits), long enough for the 8-character minimum.
func NewTemporaryPassword() (string, error) {
	s, err := randomString(tempPasswordAlphabet, 12)
	return grouped(s), err
}

// NormalizeSetupCode makes a typed code comparable: case, spaces and
// hyphens do not matter.
func NormalizeSetupCode(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, strings.TrimSpace(s))
}

// SetupCodesMatch compares two codes in constant time after normalizing.
func SetupCodesMatch(want, got string) bool {
	w, g := NormalizeSetupCode(want), NormalizeSetupCode(got)
	return w != "" && subtle.ConstantTimeCompare([]byte(w), []byte(g)) == 1
}
