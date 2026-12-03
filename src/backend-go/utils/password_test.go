package utils

import (
	"strings"
	"testing"
)

// Vectors produced by passlib 1.7.4 in the Python backend's container:
//
//	bcrypt_sha256.using(rounds=4).hash(password)
var passlibVectors = []struct{ password, hash string }{
	{"correct horse battery", "$bcrypt-sha256$v=2,t=2b,r=4$1B6fwBEwQN0YJnD1OpV2ke$SpJgLd1TRxhgyU.lc/2UpOaP7bFhifi"},
	{"pässwörd-ünïcode", "$bcrypt-sha256$v=2,t=2b,r=4$dIMU4raatqlWYcWjG3cI8e$SRiRJ0O8TMOagEJ64SqQ4LEYgzGf0e."},
}

func TestCheckPasswordAcceptsPasslibHashes(t *testing.T) {
	for _, v := range passlibVectors {
		if !CheckPassword(v.password, v.hash) {
			t.Errorf("passlib hash for %q was rejected", v.password)
		}
		if CheckPassword(v.password+"x", v.hash) {
			t.Errorf("wrong password accepted for %q", v.password)
		}
	}
}

func TestHashPasswordRoundTripsInPasslibFormat(t *testing.T) {
	h, err := hashPasswordCost("Password123!", 4)
	if err != nil {
		t.Fatal(err)
	}
	if !bcryptSHA256V2.MatchString(h) {
		t.Fatalf("not a passlib bcrypt_sha256 v2 hash: %s", h)
	}
	if salt := strings.Split(h, "$")[3]; !strings.ContainsRune(".Oeu", rune(salt[21])) {
		t.Fatalf("salt %q ends in a character passlib rejects", salt)
	}
	if !CheckPassword("Password123!", h) || CheckPassword("Password123", h) {
		t.Fatal("hash does not verify correctly")
	}
}

func TestCheckPasswordRejectsOtherFormats(t *testing.T) {
	for _, h := range []string{
		"",
		"$2b$12$abcdefghijklmnopqrstuuJ9oZ9pA8z7oQ5c3m1nYk2yq6f1b5h3a", // plain bcrypt: passlib's context would reject it too
		"$bcrypt-sha256$v=2,t=2b,r=99$1B6fwBEwQN0YJnD1OpV2ke$SpJgLd1TRxhgyU.lc/2UpOaP7bFhifi",
	} {
		if CheckPassword("anything", h) {
			t.Errorf("accepted %q", h)
		}
	}
}
