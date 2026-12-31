package mongo

import (
	"bytes"
	"reflect"
	"testing"
)

func testSettingsCipher(t *testing.T) *settingsCipher {
	t.Helper()

	c, err := newSettingsCipher(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestSettingsCipherProtectsAndRestoresSecrets(t *testing.T) {
	c := testSettingsCipher(t)
	source := settingsDTO{
		SessionSecret:           "session",
		GoogleClientSecret:      "google",
		ConnectorEncryptionKeys: map[string]string{"1": "connector"},
		SMTPPassword:            "smtp",
	}

	sealed, err := c.seal(source)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(extractSettingsSecrets(sealed), settingsSecrets{}) || sealed.SealedSecrets == "" {
		t.Fatal("plaintext remains")
	}

	restored, err := c.open(sealed)
	if err != nil || !reflect.DeepEqual(extractSettingsSecrets(source), extractSettingsSecrets(restored)) {
		t.Fatal("round trip failed", err)
	}

	wrong, err := newSettingsCipher(bytes.Repeat([]byte{0x43}, 32))
	if err != nil {
		t.Fatal(err)
	}

	if _, err = wrong.open(sealed); err == nil {
		t.Fatal("accepted wrong key")
	}
}
