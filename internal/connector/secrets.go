package connector

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const secretCiphertextVersion = "v1"

var ErrSecretEncryptionUnavailable = errors.New("connector secret encryption is unavailable")

// SecretBox encrypts connector credentials with a key supplied by the runtime
// settings controller. The key is deliberately not retained by the connector
// domain, so a settings rotation changes the active encryption key without
// changing the connector aggregate.
type SecretBox struct {
	keys func() []SecretKey
}

type SecretKey struct {
	Version uint64
	Value   string
}

func NewSecretBox(key func() string) *SecretBox {
	return NewVersionedSecretBox(func() []SecretKey {
		return []SecretKey{{Version: 1, Value: key()}}
	})
}

func NewVersionedSecretBox(keys func() []SecretKey) *SecretBox {
	return &SecretBox{keys: keys}
}

func (b *SecretBox) EncryptMap(id string, values map[string]string) (map[string]string, error) {
	if len(values) == 0 {
		return cloneMap(values), nil
	}

	result := make(map[string]string, len(values))
	for name, value := range values {
		encrypted, err := b.Encrypt(id, name, value)
		if err != nil {
			return nil, err
		}

		result[name] = encrypted
	}

	return result, nil
}

func (b *SecretBox) DecryptMap(id string, values map[string]string) (map[string]string, error) {
	result := make(map[string]string, len(values))
	for name, value := range values {
		decrypted, err := b.Decrypt(id, name, value)
		if err != nil {
			return nil, err
		}

		result[name] = decrypted
	}

	return result, nil
}

func (b *SecretBox) Encrypt(id, name, plaintext string) (string, error) {
	keys := b.keys()
	if len(keys) == 0 || keys[0].Version == 0 {
		return "", ErrSecretEncryptionUnavailable
	}

	aead, err := b.aead(keys[0].Value)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := aead.Seal(nil, nonce, []byte(plaintext), []byte(id+"\x00"+name))
	raw := make([]byte, 0, len(nonce)+len(ciphertext))
	raw = append(raw, nonce...)
	raw = append(raw, ciphertext...)

	return secretCiphertextVersion + ":" +
		strconv.FormatUint(keys[0].Version, 10) + ":" +
		base64.RawURLEncoding.EncodeToString(raw), nil
}

func (b *SecretBox) Decrypt(id, name, value string) (string, error) {
	parts := strings.SplitN(value, ":", 3)
	if len(parts) != 3 || parts[0] != secretCiphertextVersion {
		return "", errors.New("invalid connector secret version")
	}

	version, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil {
		return "", errors.New("invalid connector secret version")
	}

	var master string

	for _, candidate := range b.keys() {
		if candidate.Version == version {
			master = candidate.Value

			break
		}
	}

	if master == "" {
		return "", errors.New("connector secret key version unavailable")
	}

	aead, err := b.aead(master)
	if err != nil {
		return "", err
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(raw) < aead.NonceSize() {
		return "", errors.New("invalid connector secret")
	}

	plaintext, err := aead.Open(
		nil,
		raw[:aead.NonceSize()],
		raw[aead.NonceSize():],
		[]byte(id+"\x00"+name),
	)
	if err != nil {
		return "", errors.New("invalid connector secret")
	}

	return string(plaintext), nil
}

func (b *SecretBox) aead(master string) (cipher.AEAD, error) {
	if b == nil || b.keys == nil {
		return nil, ErrSecretEncryptionUnavailable
	}

	master = strings.TrimSpace(master)
	if len(master) < 32 {
		return nil, ErrSecretEncryptionUnavailable
	}

	key, err := hkdf.Key(sha256.New, []byte(master), nil, "house/connectors/v1", 32)
	if err != nil {
		return nil, fmt.Errorf("derive connector secret key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create connector cipher: %w", err)
	}

	return cipher.NewGCM(block)
}
