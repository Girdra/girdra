package mongo

import (
	"reflect"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/attachment"

	"go.girdra.dev/girdra/internal/settings"
)

func TestSettingsMappingRoundTrip(t *testing.T) {
	value := settings.RuntimeSettings{
		GoogleClientID:            "client",
		GoogleClientSecret:        "secret",
		GoogleRedirectURL:         "https://girdra.example/callback",
		AllowedGoogleEmail:        "owner@example.com",
		SessionSecret:             "01234567890123456789012345678901",
		AppDomain:                 "girdra.example",
		MCPEnabled:                true,
		MCPPublicBaseURL:          "https://mcp.girdra.example",
		MCPAllowedOrigins:         []string{"https://claude.example"},
		MCPAccessTokenTTLSeconds:  900,
		MCPCodeTTLSeconds:         300,
		MCPRefreshTokenTTLSeconds: 86400,
		MCPSessionTimeoutSeconds:  1800,
		Version:                   3,
		UpdatedAt: time.Date(
			2026,
			7,
			27,
			12,
			0,
			0,
			0,
			time.FixedZone("test", 3600),
		),
	}
	dto := toSettingsDTO(value)

	got := fromSettingsDTO(dto)
	if dto.DocumentID != settings.DocumentID ||
		got.GoogleClientSecret != value.GoogleClientSecret ||
		got.Version != value.Version ||
		got.UpdatedAt.Location() != time.UTC ||
		!reflect.DeepEqual(got.MCPAllowedOrigins, value.MCPAllowedOrigins) ||
		got.MCPPublicBaseURL != value.MCPPublicBaseURL ||
		got.MCPAccessTokenTTLSeconds != 900 ||
		got.MCPCodeTTLSeconds != 300 ||
		got.MCPRefreshTokenTTLSeconds != 86400 ||
		got.MCPSessionTimeoutSeconds != 1800 ||
		!got.MCPEnabled {
		t.Fatalf("mapping mismatch: dto=%+v value=%+v", dto, got)
	}
}

// TestLegacyDocumentsWithoutCurrencyDefaultToEUR is the actual migration-safety test:
// documents written before Currency existed have no such field in Mongo at all, and must
// load as EUR rather than fail Validate() on the next write.
func TestAttachmentMappingRoundTrip(t *testing.T) {
	zone := time.FixedZone("test", 3600)
	archived := time.Date(2026, 7, 28, 12, 0, 0, 0, zone)
	value := attachment.Attachment{
		ID: "attachment",
		Owner: attachment.Owner{
			Type:   attachment.OwnerItem,
			ItemID: "item",
		},
		ObjectKey:        "opaque/key",
		OriginalFilename: "facture.pdf",
		ContentType:      "application/pdf",
		SizeBytes:        42,
		SHA256:           "hash",
		Version:          2,
		ArchivedAt:       &archived,
		CreatedAt:        archived,
		UpdatedAt:        archived,
	}

	got := fromAttachmentDTO(toAttachmentDTO(value))
	if !reflect.DeepEqual(value.Owner, got.Owner) ||
		got.ObjectKey != value.ObjectKey ||
		got.SizeBytes != value.SizeBytes ||
		got.ArchivedAt == nil ||
		!got.ArchivedAt.Equal(archived) ||
		got.CreatedAt.Location() != time.UTC ||
		got.UpdatedAt.Location() != time.UTC {
		t.Fatalf("mapping mismatch: %+v", got)
	}
}

func TestItemAttachmentMappingRetainsOwnerScope(t *testing.T) {
	value := attachment.Attachment{
		ID:      "attachment",
		OwnerID: "owner-1",
		Owner:   attachment.Owner{Type: attachment.OwnerItem, ItemID: "item-1"},
	}

	got := fromAttachmentDTO(toAttachmentDTO(value))
	if got.OwnerID != "owner-1" || !reflect.DeepEqual(value.Owner, got.Owner) {
		t.Fatalf("mapping mismatch: %+v", got)
	}
}
