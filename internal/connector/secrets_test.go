package connector

import (
	"strings"
	"testing"
)

func TestSecretBoxEncryptsWithAADAndRoundTrips(t *testing.T) {
	box := NewSecretBox(func() string {
		return "01234567890123456789012345678901"
	})

	encrypted, err := box.Encrypt("connector", "accessToken", "secret")
	if err != nil {
		t.Fatal(err)
	}

	if encrypted == "secret" || encrypted[:3] != "v1:" {
		t.Fatalf("ciphertext = %q", encrypted)
	}

	decrypted, err := box.Decrypt("connector", "accessToken", encrypted)
	if err != nil {
		t.Fatal(err)
	}

	if decrypted != "secret" {
		t.Fatalf("decrypted = %q", decrypted)
	}

	if _, err = box.Decrypt("other", "accessToken", encrypted); err == nil {
		t.Fatal("ciphertext accepted with another AAD")
	}
}

func TestSecretBoxRejectsPlaintextCredentials(t *testing.T) {
	box := NewSecretBox(func() string {
		return "01234567890123456789012345678901"
	})

	if _, err := box.Decrypt("connector", "token", "legacy"); err == nil {
		t.Fatal("plaintext credential was accepted")
	}
}

func TestVersionedSecretBoxReadsPreviousKeyAndEncryptsWithCurrent(t *testing.T) {
	keys := []SecretKey{{Version: 1, Value: "old-key-012345678901234567890123456"}}
	box := NewVersionedSecretBox(func() []SecretKey {
		return keys
	})

	encrypted, err := box.Encrypt("connector", "token", "secret")
	if err != nil {
		t.Fatal(err)
	}

	keys = []SecretKey{
		{Version: 2, Value: "new-key-012345678901234567890123456"},
		{Version: 1, Value: "old-key-012345678901234567890123456"},
	}

	if decrypted, err := box.Decrypt("connector", "token", encrypted); err != nil || decrypted != "secret" {
		t.Fatalf("previous key decrypt = %q, err=%v", decrypted, err)
	}

	rotated, err := box.Encrypt("connector", "token", "secret")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(rotated, "v1:2:") {
		t.Fatalf("rotated ciphertext = %q", rotated)
	}
}
