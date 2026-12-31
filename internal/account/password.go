package account

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"girdra.dev/girdra/internal/domain"
	"golang.org/x/crypto/argon2"
)

const (
	// MinPasswordLength follows the current NIST and OWASP advice: length
	// matters, composition rules do not.
	MinPasswordLength = 12
	// MaxPasswordLength bounds the work done for one request.
	MaxPasswordLength = 256

	saltLength = 16
	keyLength  = 32
	// maxConcurrentHashes bounds the memory used by simultaneous sign-ins.
	maxConcurrentHashes = 4
)

// hashParameters are the argon2id costs. They are stored in every hash, so
// they can be raised later without invalidating the existing passwords.
type hashParameters struct {
	memory  uint32 // KiB
	time    uint32
	threads uint8
}

// currentParameters is the OWASP recommendation for argon2id.
var currentParameters = hashParameters{memory: 19 * 1024, time: 2, threads: 1}

// Upper bounds accepted when reading a stored hash.
var maxParameters = hashParameters{memory: 256 * 1024, time: 10, threads: 8}

var errMalformedHash = errors.New("malformed password hash")

type hasher struct{ slots chan struct{} }

func newHasher() *hasher { return &hasher{slots: make(chan struct{}, maxConcurrentHashes)} }

func (h *hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// hash returns password in the PHC string format.
func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}

	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-h.slots }()

	p := currentParameters
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, keyLength)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// verify compares in constant time. outdated is true when the password matches
// a hash made with other parameters than the current ones.
func (h *hasher) verify(ctx context.Context, password, encoded string) (matches, outdated bool, err error) {
	parameters, salt, expected, err := parseHash(encoded)
	if err != nil {
		return false, false, err
	}

	if err = h.acquire(ctx); err != nil {
		return false, false, err
	}
	defer func() { <-h.slots }()

	actual := argon2.IDKey(
		[]byte(password), salt, parameters.time, parameters.memory, parameters.threads, keyLength,
	)
	matches = subtle.ConstantTimeCompare(actual, expected) == 1

	return matches, matches && parameters != currentParameters, nil
}

func parseHash(encoded string) (hashParameters, []byte, []byte, error) {
	fail := func() (hashParameters, []byte, []byte, error) {
		return hashParameters{}, nil, nil, errMalformedHash
	}

	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" ||
		parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return fail()
	}

	var p hashParameters
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return fail()
	}

	if p.memory == 0 || p.time == 0 || p.threads == 0 ||
		p.memory > maxParameters.memory || p.time > maxParameters.time || p.threads > maxParameters.threads {
		return fail()
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return fail()
	}

	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) != keyLength {
		return fail()
	}

	return p, salt, key, nil
}

// ValidatePassword checks a new password chosen for email.
func ValidatePassword(email, password string) error {
	length := utf8.RuneCountInString(password)

	switch {
	case !utf8.ValidString(password) || length > MaxPasswordLength:
		return fmt.Errorf(
			"%w: le mot de passe ne peut pas dépasser %d caractères", domain.ErrInvalid, MaxPasswordLength,
		)
	case length < MinPasswordLength:
		return fmt.Errorf(
			"%w: le mot de passe doit contenir au moins %d caractères", domain.ErrInvalid, MinPasswordLength,
		)
	case strings.EqualFold(strings.TrimSpace(password), email):
		return fmt.Errorf("%w: le mot de passe doit être différent de l’adresse e-mail", domain.ErrInvalid)
	default:
		return nil
	}
}
