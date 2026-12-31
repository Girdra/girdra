package mongo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// settingsCipher keeps the deployment key outside MongoDB and its backups.
type settingsCipher struct{ aead cipher.AEAD }

type settingsSecrets struct {
	GoogleClientSecret        string
	SessionSecret             string
	ObjectStorageSecretKey    string
	ConnectorEncryptionSecret string
	ConnectorEncryptionKeys   map[string]string
	WebPushPrivateKey         string
	SMTPPassword              string
}

func loadSettingsCipher(path string) (*settingsCipher, error) {
	if path == "" {
		return nil, errors.New("GIRDRA_SETTINGS_KEY_FILE is required")
	}

	raw, err := os.ReadFile(path) // #nosec G304 G703 -- path is supplied by the deployment operator.
	if err != nil {
		return nil, fmt.Errorf("read settings key: %w", err)
	}

	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("settings key must be 32 bytes encoded as base64")
	}

	return newSettingsCipher(key)
}

func newSettingsCipher(key []byte) (*settingsCipher, error) {
	if len(key) != 32 {
		return nil, errors.New("settings key must contain 32 bytes")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &settingsCipher{aead: aead}, nil
}

func extractSettingsSecrets(d settingsDTO) settingsSecrets {
	return settingsSecrets{
		d.GoogleClientSecret, d.SessionSecret, d.ObjectStorageSecretKey,
		d.ConnectorEncryptionSecret,
		d.ConnectorEncryptionKeys, d.WebPushPrivateKey, d.SMTPPassword,
	}
}

func applySettingsSecrets(d *settingsDTO, s settingsSecrets) {
	d.GoogleClientSecret, d.SessionSecret = s.GoogleClientSecret, s.SessionSecret
	d.ObjectStorageSecretKey, d.ConnectorEncryptionSecret = s.ObjectStorageSecretKey, s.ConnectorEncryptionSecret
	d.ConnectorEncryptionKeys, d.WebPushPrivateKey, d.SMTPPassword = s.ConnectorEncryptionKeys, s.WebPushPrivateKey, s.SMTPPassword
}

func (c *settingsCipher) seal(d settingsDTO) (settingsDTO, error) {
	if c == nil {
		return settingsDTO{}, errors.New("settings encryption key unavailable")
	}

	raw, err := json.Marshal(extractSettingsSecrets(d)) // #nosec G117 -- immediately encrypted before persistence.
	if err != nil {
		return settingsDTO{}, err
	}

	nonce := make([]byte, c.aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return settingsDTO{}, err
	}

	sealed := c.aead.Seal(nonce, nonce, raw, []byte("house/runtime-settings/v1"))

	applySettingsSecrets(&d, settingsSecrets{})
	d.SealedSecrets = "v1:" + base64.RawStdEncoding.EncodeToString(sealed)

	return d, nil
}

func (c *settingsCipher) open(d settingsDTO) (settingsDTO, error) {
	if c == nil || !strings.HasPrefix(d.SealedSecrets, "v1:") {
		return settingsDTO{}, errors.New("encrypted settings unavailable")
	}

	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(d.SealedSecrets, "v1:"))
	if err != nil || len(raw) < c.aead.NonceSize() {
		return settingsDTO{}, errors.New("invalid encrypted settings")
	}

	plain, err := c.aead.Open(
		nil,
		raw[:c.aead.NonceSize()],
		raw[c.aead.NonceSize():],
		[]byte("house/runtime-settings/v1"),
	)
	if err != nil {
		return settingsDTO{}, errors.New("cannot decrypt settings")
	}

	var secrets settingsSecrets
	if err = json.Unmarshal(plain, &secrets); err != nil {
		return settingsDTO{}, errors.New("invalid encrypted settings payload")
	}

	applySettingsSecrets(&d, secrets)

	return d, nil
}
