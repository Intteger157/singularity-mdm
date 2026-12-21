package auth_test

import (
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/golang-jwt/jwt/v5"
)

// Simulates com.hmdm.security.jwt.JWTFilter#doFilter auth-token validation.
func TestSSOJWTMatchesJavaJWTFilterExpectations(t *testing.T) {
	secret := base64.StdEncoding.EncodeToString([]byte(rand.Text()))
	const login = "operator@example.com"
	authToken := rand.Text()

	signed, err := auth.MintConsoleJWTForUser(secret, auth.ConsoleJWTSubject{
		Login:     login,
		AuthToken: authToken,
	}, false)
	if err != nil {
		t.Fatalf("MintConsoleJWTForUser() error = %v", err)
	}

	key, err := base64.StdEncoding.DecodeString(secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}

	claims := jwt.MapClaims{}
	_, err = jwt.ParseWithClaims(signed, claims, func(*jwt.Token) (any, error) {
		return key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS512.Alg()}))
	if err != nil {
		t.Fatalf("parse token like Java TokenProvider.validateToken: %v", err)
	}

	if claims["sub"] != login {
		t.Fatalf("subject = %v, want %q", claims["sub"], login)
	}
	if claims["token"] != authToken {
		t.Fatalf("token claim = %v, want %q", claims["token"], authToken)
	}
}
