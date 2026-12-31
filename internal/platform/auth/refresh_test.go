package auth

import (
	"context"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
)

func TestAccessTokenValidation(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 8, 12, 0, 0, 0, time.UTC)

	signer, err := jwt.NewHMACSigner(jwt.HS256, jwtSigningKey("secret"))
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	claims := accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    accessTokenIssuer,
			Audience:  jwt.Audience{accessTokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
		Email: "owner@example.com",
	}

	token, err := jwt.Sign(claims, signer)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	value, err := validateAccessToken(ctx, token, "secret", now)
	if err != nil || value.Email != claims.Email {
		t.Fatalf("validate access token: %v", err)
	}

	if _, err := validateAccessToken(ctx, token, "secret", now.Add(2*time.Minute)); err == nil {
		t.Fatal("expected expired token")
	}

	if _, err := validateAccessToken(ctx, token, "other-secret", now); err == nil {
		t.Fatal("expected signature mismatch under a different secret")
	}
}
