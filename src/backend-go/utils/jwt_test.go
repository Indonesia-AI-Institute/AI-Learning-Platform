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
	first, sid1 := j.CreateAccessToken(uuid.NewString(), "student")
	_, sid2 := j.CreateAccessToken(uuid.NewString(), "student")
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

// A token is refused when it is not ours, has expired or never expires.
func TestDecodeAccessTokenRefuses(t *testing.T) {
	sign := func(method jwt.SigningMethod, key any, claims jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(method, AccessClaims{RegisteredClaims: claims}).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	later := jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	for _, c := range []struct{ name, token string }{
		{"not a token", "x"},
		{"another secret", sign(jwt.SigningMethodHS256, []byte("other"), later)},
		{"another algorithm", sign(jwt.SigningMethodHS512, []byte("secret"), later)},
		{"no signature", sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, later)},
		{"expired", sign(jwt.SigningMethodHS256, []byte("secret"), jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))})},
		{"without an expiry", sign(jwt.SigningMethodHS256, []byte("secret"), jwt.RegisteredClaims{})},
	} {
		t.Run(c.name, func(t *testing.T) {
			if claims, err := NewJWT("secret", AccessTokenTTL).DecodeAccessToken(c.token); err == nil {
				t.Fatalf("accepted: %+v", claims)
			}
		})
	}
}
