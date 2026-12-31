package document

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// NewKey returns a unique, unguessable storage key. The date prefix keeps objects
// loosely grouped for inspection; the random suffix guarantees uniqueness.
func NewKey() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}

	return time.Now().
		UTC().
		Format("2006/01/02/") +
		hex.EncodeToString(
			buf[:],
		), nil
}
