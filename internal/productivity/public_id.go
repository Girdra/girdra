package productivity

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

const (
	// DefaultItemPrefix numbers the items of a new instance. An instance may
	// record another one: see ListDefaults.ItemPrefix.
	DefaultItemPrefix = "TASK"
	// LegacyItemPrefix was the only prefix, then the implicit default, up to
	// schema version 45. Stored identifiers and links still use it.
	LegacyItemPrefix = "HS"
)

// Prefixes are ASCII, case canonical, and cannot contain a separator or look
// like an item number. The hyphen is reserved exclusively for public IDs.
var (
	itemPrefixPattern   = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
	itemPublicIDPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$`)
)

func ValidateItemPrefix(prefix string) error {
	if !itemPrefixPattern.MatchString(prefix) {
		return message.PrefixInvalid.As(domain.ErrInvalid)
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
	if value == "" || NormalizeItemPublicID(value) != value {
		return ""
	}

	return value[:strings.IndexByte(value, '-')]
}

// ParseItemPublicID separates a canonical public ID into its prefix and sequence number.
// The sequence must fit in the signed 64-bit counter used to allocate future IDs.
func ParseItemPublicID(value string) (string, int64, error) {
	prefix := PublicIDPrefix(value)
	if prefix == "" {
		return "", 0, fmt.Errorf("%w: invalid public item ID", domain.ErrInvalid)
	}

	number, err := strconv.ParseInt(value[len(prefix)+1:], 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("%w: invalid public item ID", domain.ErrInvalid)
	}

	return prefix, number, nil
}

// ItemPath is the stable address of an item in the interface. The router also
// keeps the former /hs/ addresses, already written in messages and calendars.
func ItemPath(publicID string) string { return "/items/" + publicID }

func ListItemPrefix(list OrganizationList) string {
	if list.ItemPrefix == "" {
		return DefaultItemPrefix
	}

	return list.ItemPrefix
}
