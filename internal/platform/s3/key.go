package s3

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// newKey returns a unique, unguessable object key. The date prefix keeps objects
// loosely grouped for inspection; the random suffix guarantees uniqueness.
func newKey() (string, error) {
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
