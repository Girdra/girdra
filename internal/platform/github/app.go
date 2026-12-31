package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// AppJWT signs the short-lived token that authenticates the GitHub App itself
// (RS256, issued a minute in the past to absorb clock skew, valid 9 minutes).
func AppJWT(appID, privateKey string, now time.Time) (string, error) {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return "", errors.New("GitHub App id is required")
	}

	block, _ := pem.Decode([]byte(strings.TrimSpace(privateKey)))
	if block == nil {
		return "", errors.New("GitHub App private key is not PEM encoded")
	}

	key, err := parseRSAPrivateKey(block.Bytes)
	if err != nil {
		return "", err
	}

	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-time.Minute).Unix(),
		"exp": now.Add(9 * time.Minute).Unix(),
		"iss": appID,
	})

	encoding := base64.RawURLEncoding
	unsigned := encoding.EncodeToString(header) + "." + encoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))

	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign GitHub App JWT: %w", err)
	}

	return unsigned + "." + encoding.EncodeToString(signature), nil
}

func parseRSAPrivateKey(der []byte) (*rsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return key, nil
	}

	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, errors.New("GitHub App private key is not an RSA key")
	}

	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("GitHub App private key is not an RSA key")
	}

	return key, nil
}

// AppRegistration is what GitHub currently grants an App registration, or an
// installation of it: an installation keeps the previous grant until its
// owner accepts the permissions added to the App.
type AppRegistration struct {
	Slug        string            `json:"slug"`
	Permissions map[string]string `json:"permissions"`
	Events      []string          `json:"events"`
	// Account is set on an installation: the user or organization owning it.
	Account struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"account"`
}

// GetApp reads the App registration authenticated by its JWT.
func (c Client) GetApp(ctx context.Context, appJWT string) (AppRegistration, error) {
	var value AppRegistration
	if err := c.get(ctx, appJWT, "/app", &value); err != nil {
		return AppRegistration{}, err
	}

	return value, nil
}

// GetAppInstallation reads what one installation of the App accepted.
func (c Client) GetAppInstallation(ctx context.Context, appJWT string, installationID int64) (AppRegistration, error) {
	var value AppRegistration
	if err := c.get(ctx, appJWT, "/app/installations/"+strconv.FormatInt(installationID, 10), &value); err != nil {
		return AppRegistration{}, err
	}

	return value, nil
}
