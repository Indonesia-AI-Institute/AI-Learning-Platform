package utils

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// AccessTokenTTL matches ACCESS_TOKEN_EXPIRE_MINUTES in the Python backend.
// Tokens are interchangeable between the two backends when they share
// SECRET_KEY.
const AccessTokenTTL = 60 * time.Minute

type AccessClaims struct {
	Role string `json:"role"`
	// SessionID is one sign-in (sid, WP-11 D-040 Q-1): every analytics
	// event made with this token carries it. Tokens issued before it
	// existed have none.
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// Sid is the token's sign-in ID, nil when it has none or it is malformed.
func (c *AccessClaims) Sid() *uuid.UUID {
	id, err := uuid.Parse(c.SessionID)
	if err != nil {
		return nil
	}
	return &id
}

type JWT struct {
	secret []byte
	ttl    time.Duration
}

func NewJWT(secret string, ttl time.Duration) *JWT {
	return &JWT{secret: []byte(secret), ttl: ttl}
}

// CreateAccessToken issues an HS256 token with the Python backend's
// claims (sub = user id, role, iat, exp) and a new sign-in ID, sid, which
// it also returns.
func (j *JWT) CreateAccessToken(userID, role string) (string, uuid.UUID) {
	now := time.Now()
	sid := uuid.New()
	claims := AccessClaims{
		Role: role, SessionID: sid.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.ttl)),
		},
	}
	// Signing fails only with a key that is not bytes or claims that are not
	// JSON.
	token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(j.secret)
	return token, sid
}

// DecodeAccessToken verifies the signature (HS256 only, as pinned in the
// Python backend) and expiry.
func (j *JWT) DecodeAccessToken(token string) (*AccessClaims, error) {
	claims := &AccessClaims{}
	// An error is returned whenever the token is not valid.
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return j.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	return claims, nil
}
