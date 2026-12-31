package productivity

import (
	"fmt"
	"regexp"
	"strings"

	"girdra.dev/girdra/internal/domain"
)

const DefaultItemPrefix = "HS"

// Prefixes are ASCII, case canonical, and cannot contain a separator or look
// like an item number. The hyphen is reserved exclusively for public IDs.
var (
	itemPrefixPattern   = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
	itemPublicIDPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$`)
)

func ValidateItemPrefix(prefix string) error {
	if !itemPrefixPattern.MatchString(prefix) {
		return fmt.Errorf(
			"%w: préfixe requis (2 à 10 lettres/chiffres ASCII, première lettre obligatoire, majuscules)",
			domain.ErrInvalid,
		)
	}

	return nil
}

func NormalizeItemPublicID(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if itemPublicIDPattern.MatchString(value) {
		return value
	}

	return ""
}

// PublicIDPrefix returns the prefix only for a canonical public ID.
func PublicIDPrefix(value string) string {
	if NormalizeItemPublicID(value) != value {
		return ""
	}

	return value[:strings.IndexByte(value, '-')]
}

func ListItemPrefix(list OrganizationList) string {
	if list.ItemPrefix == "" {
		return DefaultItemPrefix
	}

	return list.ItemPrefix
}
