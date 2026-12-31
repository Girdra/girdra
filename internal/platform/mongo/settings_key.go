package mongo

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const settingsKeyLength = 32

// unlockSettings loads the key of the stored settings, or creates it for a
// database that holds no secret yet.
func (d *Database) unlockSettings(ctx context.Context, path string) error {
	key, err := readSettingsKey(path)
	if errors.Is(err, fs.ErrNotExist) {
		key, err = d.createSettingsKey(ctx, path)
	}

	if err != nil {
		return err
	}

	loaded, err := newSettingsCipher(key)
	if err != nil {
		return err
	}

	*d.settingsCipher = *loaded

	return nil
}

// createSettingsKey never replaces a lost key: the stored secrets would become
// unreadable for good, while the operator may still have a backup.
func (d *Database) createSettingsKey(ctx context.Context, path string) ([]byte, error) {
	count, err := d.DB.Collection("settings").CountDocuments(
		ctx, bson.M{"sealed_secrets": bson.M{"$exists": true}},
	)
	if err != nil {
		return nil, fmt.Errorf("look for encrypted settings: %w", err)
	}

	if count > 0 {
		return nil, fmt.Errorf(
			"the settings key %q is missing, but the database already holds secrets encrypted with it: "+
				"restore this file from your backup, or set GIRDRA_SETTINGS_KEY_FILE to its location", path,
		)
	}

	if err = writeSettingsKey(path); err != nil {
		return nil, fmt.Errorf("create the settings key %q: %w", path, err)
	}

	// Another process may have created the file first: always use what is stored.
	return readSettingsKey(path)
}

func readSettingsKey(path string) ([]byte, error) {
	raw, err := os.ReadFile(path) // #nosec G304 G703 -- path is supplied by the deployment operator.
	if err != nil {
		return nil, fmt.Errorf("read settings key: %w", err)
	}

	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != settingsKeyLength {
		return nil, fmt.Errorf("settings key %q must be 32 bytes encoded as base64", path)
	}

	return key, nil
}

// writeSettingsKey publishes a complete key file, readable by its owner only,
// and leaves an existing one untouched.
func writeSettingsKey(path string) (err error) {
	key := make([]byte, settingsKeyLength)
	if _, err = rand.Read(key); err != nil {
		return err
	}

	directory := filepath.Dir(path)
	if err = os.MkdirAll(directory, 0o700); err != nil {
		return err
	}

	// os.CreateTemp gives the file mode 0600.
	temporary, err := os.CreateTemp(directory, ".settings-key-*")
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, os.Remove(temporary.Name())) }()

	_, err = temporary.WriteString(base64.StdEncoding.EncodeToString(key) + "\n")
	if err = errors.Join(err, temporary.Sync(), temporary.Close()); err != nil {
		return err
	}

	// Unlike a rename, a link fails when the file already exists.
	if err = os.Link(temporary.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}

		return err
	}

	// The new entry must survive a power cut too.
	parent, err := os.Open(directory) // #nosec G304 -- directory of the configured path.
	if err != nil {
		return err
	}

	return errors.Join(parent.Sync(), parent.Close())
}
