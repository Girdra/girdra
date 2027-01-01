package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/listtransfer"
)

func (s *Services) listImportTools() {
	add(s, "girdra_import_list",
		"Import a list exported by House: its configuration and its items, keeping the public item IDs. "+
			"Pass the JSON returned by house_export_list as bundle, or, for a large list, the https address of a "+
			"single-use export as url (with its sha256): Girdra downloads it itself. "+
			"Fails before writing when a public ID already exists. "+
			"A later failure names the list it created: archive it before a new attempt.",
		"girdra.write", false, false,
		func(ctx context.Context, in struct {
			Bundle map[string]any `json:"bundle,omitempty" jsonschema:"The list bundle returned by house_export_list. Use it or url."`
			URL    string         `json:"url,omitempty" jsonschema:"https address of the bundle, on a host allowed by IMPORT_URL_HOSTS. Use it or bundle."`
			SHA256 string         `json:"sha256,omitempty" jsonschema:"Hex SHA-256 of the bundle at url; the import stops when it differs."`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			bundle, err := s.importBundle(ctx, in.Bundle, in.URL, in.SHA256)
			if err != nil {
				return nil, err
			}

			var configuration listtransfer.Configuration
			if s.productivityConfiguration != nil {
				configuration = s.productivityConfiguration
			}

			return listtransfer.NewImporter(s.organization, configuration).Import(ctx, owner, bundle)
		},
	)
}

func (s *Services) importBundle(
	ctx context.Context,
	value map[string]any,
	address, digest string,
) (listtransfer.Bundle, error) {
	switch {
	case address != "" && value != nil:
		return listtransfer.Bundle{}, fmt.Errorf("%w: pass bundle or url, not both", domain.ErrInvalid)
	case address != "":
		return s.importFetcher.Fetch(ctx, address, digest)
	case value == nil:
		return listtransfer.Bundle{}, fmt.Errorf("%w: pass bundle or url", domain.ErrInvalid)
	}

	data, err := json.Marshal(value)
	if err != nil {
		return listtransfer.Bundle{}, fmt.Errorf("invalid bundle: %w", err)
	}

	return listtransfer.Decode(bytes.NewReader(data))
}
