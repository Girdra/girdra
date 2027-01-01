// Package listtransfer reads portable list bundles before any import writes.
package listtransfer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

const (
	Format         = "girdra.list"
	Version        = 1
	MaxBundleBytes = 16 << 20
)

// ListSettings contains list values omitted by OrganizationList's JSON.
type ListSettings struct {
	TagOptions              []string `json:"tagOptions"`
	StandardPriorityDefault string   `json:"standardPriorityDefault"`
	StandardTagsDefault     []string `json:"standardTagsDefault"`
}

// Bundle is a private source list and its configuration. Limitations must be
// addressed by the import workflow; decoding does not approve data loss.
type Bundle struct {
	Format      string                         `json:"format"`
	Version     int                            `json:"version"`
	List        productivity.OrganizationList  `json:"list"`
	Settings    ListSettings                   `json:"settings"`
	Space       *productivity.Space            `json:"space,omitempty"`
	Folder      *productivity.Folder           `json:"folder,omitempty"`
	Fields      []productivity.FieldDefinition `json:"fields"`
	Types       []productivity.TaskType        `json:"types"`
	Templates   []productivity.ItemTemplate    `json:"templates"`
	Views       []productivity.SavedView       `json:"views"`
	Items       []productivity.Item            `json:"items"`
	Limitations []string                       `json:"limitations"`
}

// Decode validates the envelope and item hierarchy without changing the
// destination. It preserves limitations for the caller to handle explicitly.
func Decode(input io.Reader) (Bundle, error) {
	data, err := io.ReadAll(io.LimitReader(input, MaxBundleBytes+1))
	if err != nil {
		return Bundle{}, err
	}

	if len(data) > MaxBundleBytes {
		return Bundle{}, fmt.Errorf("%w: list bundle exceeds 16 MiB", domain.ErrInvalid)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var bundle Bundle
	if err = decoder.Decode(&bundle); err != nil {
		return Bundle{}, fmt.Errorf("%w: invalid list bundle: %w", domain.ErrInvalid, err)
	}

	var extra any
	if err = decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Bundle{}, fmt.Errorf("%w: list bundle contains extra data", domain.ErrInvalid)
	}

	var members map[string]json.RawMessage
	if err = json.Unmarshal(data, &members); err != nil {
		return Bundle{}, fmt.Errorf("%w: invalid list bundle: %w", domain.ErrInvalid, err)
	}

	for _, name := range []string{"list", "settings", "fields", "types", "templates", "views", "items", "limitations"} {
		value, exists := members[name]
		if !exists || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return Bundle{}, fmt.Errorf("%w: list bundle is missing %s", domain.ErrInvalid, name)
		}
	}

	if bundle.Format != Format || bundle.Version != Version ||
		strings.TrimSpace(bundle.List.ID) == "" || strings.TrimSpace(bundle.List.OwnerID) == "" {
		return Bundle{}, fmt.Errorf("%w: unsupported list bundle", domain.ErrInvalid)
	}

	if err = productivity.ValidateItemPrefix(bundle.List.ItemPrefix); err != nil {
		return Bundle{}, err
	}

	for _, item := range bundle.Items {
		if item.OwnerID != bundle.List.OwnerID {
			return Bundle{}, fmt.Errorf("%w: item belongs to a different owner", domain.ErrInvalid)
		}
	}

	if _, err = productivity.PlanImportedItems(bundle.List.ID, bundle.Items, bundle.List.MaxItemDepth); err != nil {
		return Bundle{}, err
	}

	return bundle, nil
}
