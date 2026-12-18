package utils

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// WP-11 D-040 Q-1: every sign-in gets its own sid; a token issued before
// sid existed decodes with none.
func TestAccessTokenSid(t *testing.T) {
	j := NewJWT("secret", AccessTokenTTL)
	first, sid1, err := j.CreateAccessToken(uuid.NewString(), "student")
	if err != nil {
		t.Fatal(err)
	}
	_, sid2, err := j.CreateAccessToken(uuid.NewString(), "student")
	if err != nil {
		t.Fatal(err)
	}
	old, err := jwt.NewWithClaims(jwt.SigningMethodHS256, AccessClaims{Role: "student", RegisteredClaims: jwt.RegisteredClaims{
		Subject: uuid.NewString(), IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		token string
		want  *uuid.UUID
	}{
		{"a new token carries its sid", first, &sid1},
		{"a token from before sid has none", old, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			claims, err := j.DecodeAccessToken(c.token)
			if err != nil {
				t.Fatal(err)
			}
			got := claims.Sid()
			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Fatalf("sid = %v, want %v", got, c.want)
			}
		})
	}
	t.Run("two sign-ins differ", func(t *testing.T) {
		if sid1 == sid2 {
			t.Fatal("same sid twice")
		}
	})
}
