package token

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestIssueAndParse(t *testing.T) {
	secret := []byte("test-secret")
	issuer := New(secret, time.Hour)
	raw, err := issuer.Issue(7, "ada@example.com", "user")
	if err != nil {
		t.Fatal(err)
	}
	id, err := Parse(raw, secret)
	if err != nil || id != 7 {
		t.Fatalf("id %d err %v", id, err)
	}
	if _, err := Parse(raw, []byte("other")); err == nil {
		t.Fatal("wrong secret accepted")
	}

	expired := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		Email: "ada@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "7",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	})
	signed, err := expired.SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(signed, secret); err == nil {
		t.Fatal("expired token accepted")
	}
}
