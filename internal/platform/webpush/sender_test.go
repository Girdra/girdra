package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/NyeKo-ItL/jwt"
)

func TestVAPIDSubject(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "mailto already prefixed",
			input: "mailto:notifications@example.com",
			want:  "mailto:notifications@example.com",
		},
		{
			name:  "https already prefixed",
			input: "https://example.com",
			want:  "https://example.com",
		},
		{
			name:  "email gets mailto prefix",
			input: "notifications@example.com",
			want:  "mailto:notifications@example.com",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := vapidSubject(test.input); got != test.want {
				t.Fatalf(
					"vapidSubject(%q) = %q, want %q",
					test.input,
					got,
					test.want,
				)
			}
		})
	}
}

// TestVAPIDHeadersProduceVerifiableJWT exercises the github.com/NyeKo-ItL/jwt
// signing path: vapidHeaders must emit an ES256 JWT that the same library
// verifies, with the RFC 8292 audience/subject claims.
func TestVAPIDHeadersProduceVerifiableJWT(t *testing.T) {
	edk, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	point := edk.PublicKey().Bytes() // 65-byte uncompressed P-256 point

	headers, err := vapidHeaders(
		"https://push.example.com/send/abc",
		"admin@example.com",
		base64.RawURLEncoding.EncodeToString(point),
		base64.RawURLEncoding.EncodeToString(edk.Bytes()),
	)
	if err != nil {
		t.Fatalf("vapidHeaders: %v", err)
	}

	authorization := headers["Authorization"]

	rawToken, ok := strings.CutPrefix(authorization, "vapid t=")
	if !ok {
		t.Fatalf("unexpected Authorization header: %q", authorization)
	}

	rawToken, _, ok = strings.Cut(rawToken, ", k=")
	if !ok {
		t.Fatalf("missing k= segment: %q", authorization)
	}

	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	if err != nil {
		t.Fatalf("parse public key: %v", err)
	}

	var claims jwt.RegisteredClaims
	if err := jwt.Parse(
		context.Background(),
		rawToken,
		&claims,
		jwt.StaticKeyProvider(jwt.FromECDSAPublicKey(pub)),
		jwt.WithAllowedAlgorithms(jwt.ES256),
		jwt.WithAudience("https://push.example.com"),
	); err != nil {
		t.Fatalf("verify VAPID JWT: %v", err)
	}

	if claims.Subject != "mailto:admin@example.com" {
		t.Fatalf("sub = %q, want mailto:admin@example.com", claims.Subject)
	}

	if claims.ExpiresAt == nil {
		t.Fatal("missing exp claim")
	}
}
