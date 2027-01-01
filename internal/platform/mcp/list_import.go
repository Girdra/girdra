package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"go.girdra.dev/girdra/internal/listtransfer"
)

func (s *Services) listImportTools() {
	add(s, "girdra_import_list",
		"Import a list exported by House: its configuration and its items, keeping the public item IDs. "+
			"Pass the JSON returned by house_export_list as bundle. Fails before writing when a public ID already exists. "+
			"A later failure names the list it created: archive it before a new attempt.",
		"girdra.write", false, false,
		func(ctx context.Context, in struct {
			Bundle map[string]any `json:"bundle" jsonschema:"The list bundle returned by house_export_list."`
		},
		) (any, error) {
			owner, err := organizationOwner(ctx)
			if err != nil {
				return nil, err
			}

			data, err := json.Marshal(in.Bundle)
			if err != nil {
				return nil, fmt.Errorf("invalid bundle: %w", err)
			}

			bundle, err := listtransfer.Decode(bytes.NewReader(data))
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
