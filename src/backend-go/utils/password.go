package utils

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"

	"golang.org/x/crypto/blowfish"
)

// Passwords are stored in passlib's "bcrypt_sha256" format, because the
// Python backend (passlib, schemes=["bcrypt_sha256"]) and this service share
// the users table: a user registered through either backend must be able to
// log in through the other.
//
//	$bcrypt-sha256$v=2,t=2b,r=12$<22-char salt>$<31-char checksum>
//
// Version 2 runs the password through HMAC-SHA256 keyed with the salt
// string, base64-encodes the digest (44 bytes, under bcrypt's 72-byte
// limit), and bcrypts that with the same salt. Version 1 used a plain
// SHA-256 digest and is accepted for verification only.

const passwordCost = 12

var (
	bcryptSHA256V2 = regexp.MustCompile(`^\$bcrypt-sha256\$v=2,t=(2a|2b),r=(\d{1,2})\$([./A-Za-z0-9]{22})\$([./A-Za-z0-9]{31})$`)
	bcryptSHA256V1 = regexp.MustCompile(`^\$bcrypt-sha256\$(2a|2b),(\d{1,2})\$([./A-Za-z0-9]{22})\$([./A-Za-z0-9]{31})$`)
	bcryptEncoding = base64.NewEncoding("./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789").WithPadding(base64.NoPadding)
	// "OrpheanBeholderScryDoubt", the bcrypt magic.
	bcryptMagic = []byte{
		0x4f, 0x72, 0x70, 0x68, 0x65, 0x61, 0x6e, 0x42,
		0x65, 0x68, 0x6f, 0x6c, 0x64, 0x65, 0x72, 0x53,
		0x63, 0x72, 0x79, 0x44, 0x6f, 0x75, 0x62, 0x74,
	}
)

// HashPassword returns a passlib bcrypt_sha256 (v2) hash.
func HashPassword(password string) (string, error) {
	return hashPasswordCost(password, passwordCost)
}

func hashPasswordCost(password string, cost int) (string, error) {
	raw := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		return "", err
	}
	// 16 bytes encode to 22 characters whose last one carries only 2 bits,
	// so it is always one of ".Oeu", the salts passlib accepts.
	salt := bcryptEncoding.EncodeToString(raw)
	sum, err := bcryptChecksum(sha256Key(password, salt, 2), salt, cost)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$bcrypt-sha256$v=2,t=2b,r=%d$%s$%s", cost, salt, sum), nil
}

// CheckPassword reports whether password matches a bcrypt_sha256 hash.
func CheckPassword(password, hash string) bool {
	version := 2
	m := bcryptSHA256V2.FindStringSubmatch(hash)
	if m == nil {
		version = 1
		if m = bcryptSHA256V1.FindStringSubmatch(hash); m == nil {
			return false
		}
	}
	cost, _ := strconv.Atoi(m[2])
	salt, want := m[3], m[4]
	got, err := bcryptChecksum(sha256Key(password, salt, version), salt, cost)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func sha256Key(password, salt string, version int) []byte {
	var digest []byte
	if version == 1 {
		d := sha256.Sum256([]byte(password))
		digest = d[:]
	} else {
		mac := hmac.New(sha256.New, []byte(salt))
		mac.Write([]byte(password))
		digest = mac.Sum(nil)
	}
	return []byte(base64.StdEncoding.EncodeToString(digest))
}

// bcryptChecksum is the bcrypt core with a caller-chosen salt, which
// golang.org/x/crypto/bcrypt does not expose (bcrypt_sha256 needs the salt
// before it can derive the key). It follows that package's implementation.
func bcryptChecksum(key []byte, salt string, cost int) (string, error) {
	if cost < 4 || cost > 31 {
		return "", errors.New("bcrypt: cost out of range")
	}
	csalt, err := bcryptEncoding.DecodeString(salt)
	if err != nil || len(csalt) != 16 {
		return "", errors.New("bcrypt: invalid salt")
	}
	// C implementations hash the key's trailing NUL too.
	ckey := append(append([]byte{}, key...), 0)
	if len(ckey) > 72 {
		ckey = ckey[:72]
	}
	c, _ := blowfish.NewSaltedCipher(ckey, csalt) // fails only on an empty key; ckey has at least the NUL
	rounds := uint64(1) << uint(cost)
	for i := uint64(0); i < rounds; i++ {
		blowfish.ExpandKey(ckey, c)
		blowfish.ExpandKey(csalt, c)
	}
	data := append([]byte{}, bcryptMagic...)
	for i := 0; i < 24; i += 8 {
		for j := 0; j < 64; j++ {
			c.Encrypt(data[i:i+8], data[i:i+8])
		}
	}
	// Like every bcrypt implementation, only 23 of the 24 bytes are kept.
	return bcryptEncoding.EncodeToString(data[:23]), nil
}
