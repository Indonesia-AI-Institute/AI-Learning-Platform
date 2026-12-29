package utils

import (
	"strings"
	"testing"
)

// Hashes produced by passlib 1.7.4 in the retired Python backend's
// container (bcrypt_sha256.using(rounds=4).hash(password)), and one made
// here, must verify; other formats must not.
func TestCheckPassword(t *testing.T) {
	ours, err := hashPasswordCost("Password123!", 4)
	if err != nil {
		t.Fatal(err)
	}
	const v1Salt = "1B6fwBEwQN0YJnD1OpV2ke"
	sum, err := bcryptChecksum(sha256Key("Password123!", v1Salt, 1), v1Salt, 4)
	if err != nil {
		t.Fatal(err)
	}
	v1 := "$bcrypt-sha256$2b,4$" + v1Salt + "$" + sum
	cases := []struct {
		name, password, hash string
		want                 bool
	}{
		{"passlib hash", "correct horse battery", "$bcrypt-sha256$v=2,t=2b,r=4$1B6fwBEwQN0YJnD1OpV2ke$SpJgLd1TRxhgyU.lc/2UpOaP7bFhifi", true},
		{"passlib hash, wrong password", "correct horse batteryx", "$bcrypt-sha256$v=2,t=2b,r=4$1B6fwBEwQN0YJnD1OpV2ke$SpJgLd1TRxhgyU.lc/2UpOaP7bFhifi", false},
		{"passlib hash, unicode", "pässwörd-ünïcode", "$bcrypt-sha256$v=2,t=2b,r=4$dIMU4raatqlWYcWjG3cI8e$SRiRJ0O8TMOagEJ64SqQ4LEYgzGf0e.", true},
		{"passlib hash, unicode, wrong password", "pässwörd-ünïcodex", "$bcrypt-sha256$v=2,t=2b,r=4$dIMU4raatqlWYcWjG3cI8e$SRiRJ0O8TMOagEJ64SqQ4LEYgzGf0e.", false},
		{"our hash", "Password123!", ours, true},
		{"our hash, wrong password", "Password123", ours, false},
		// Computed with this package's own version 1 key: passlib's v1 hashes a
		// plain SHA-256 digest.
		{"version 1 hash", "Password123!", v1, true},
		{"version 1 hash, wrong password", "Password123", v1, false},
		{"empty hash", "anything", "", false},
		// passlib's context would reject plain bcrypt too.
		{"plain bcrypt", "anything", "$2b$12$abcdefghijklmnopqrstuuJ9oZ9pA8z7oQ5c3m1nYk2yq6f1b5h3a", false},
		{"cost out of range", "anything", "$bcrypt-sha256$v=2,t=2b,r=99$1B6fwBEwQN0YJnD1OpV2ke$SpJgLd1TRxhgyU.lc/2UpOaP7bFhifi", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CheckPassword(c.password, c.hash); got != c.want {
				t.Fatalf("CheckPassword = %v, want %v", got, c.want)
			}
		})
	}
}

// A new hash is in passlib's bcrypt_sha256 v2 format, with a salt passlib
// accepts.
func TestHashPasswordFormat(t *testing.T) {
	if _, err := hashPasswordCost("x", 3); err == nil {
		t.Fatal("a cost bcrypt has no form for was accepted")
	}
	cases := []struct {
		name     string
		password string
	}{
		{"ascii", "Password123!"},
		{"unicode", "pässwörd-ünïcode"},
		{"long", strings.Repeat("x", 100)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, err := hashPasswordCost(c.password, 4)
			if err != nil {
				t.Fatal(err)
			}
			if !bcryptSHA256V2.MatchString(h) {
				t.Fatalf("not a passlib bcrypt_sha256 v2 hash: %s", h)
			}
			if salt := strings.Split(h, "$")[3]; !strings.ContainsRune(".Oeu", rune(salt[21])) {
				t.Fatalf("salt %q ends in a character passlib rejects", salt)
			}
		})
	}
}

func TestBcryptChecksumRefuses(t *testing.T) {
	for _, c := range []struct {
		name, salt string
		cost       int
	}{
		{"a cost too low", "1B6fwBEwQN0YJnD1OpV2ke", 3},
		{"a cost too high", "1B6fwBEwQN0YJnD1OpV2ke", 32},
		{"a salt that is not base64", "!", 4},
		{"a short salt", "1B6f", 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, err := bcryptChecksum([]byte("key"), c.salt, c.cost); err == nil {
				t.Fatalf("got %q without an error", got)
			}
		})
	}
}

// bcrypt reads 72 bytes of the key, so what follows changes nothing.
func TestBcryptChecksumKeyLength(t *testing.T) {
	const salt = "1B6fwBEwQN0YJnD1OpV2ke"
	sum := func(key string) string {
		got, err := bcryptChecksum([]byte(key), salt, 4)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	base := strings.Repeat("k", 72)
	for _, c := range []struct {
		name, key string
		same      bool
	}{
		{"more than 72 bytes", base + "more", true},
		{"another byte within 72", "x" + base, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if same := sum(c.key) == sum(base); same != c.same {
				t.Fatalf("same checksum: %v", same)
			}
		})
	}
}
