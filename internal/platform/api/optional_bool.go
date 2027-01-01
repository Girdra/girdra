package api

import (
	"go.girdra.dev/girdra/internal/domain"
)

const booleanTrue = "true"

func optionalBool(value string) (*bool, error) {
	switch value {
	case "":
		return nil, nil
	case booleanTrue:
		result := true

		return &result, nil
	case "false":
		result := false

		return &result, nil
	default:
		return nil, domain.ErrInvalid
	}
}
