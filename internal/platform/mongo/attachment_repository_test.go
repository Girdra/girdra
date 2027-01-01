package mongo

import (
	"testing"

	"go.girdra.dev/girdra/internal/attachment"
)

func TestAttachmentOwnerFilterScopesGenericItemsByItemID(t *testing.T) {
	filter := attachmentOwnerFilter(attachment.Owner{
		Type:   attachment.OwnerItem,
		ItemID: "item-1",
	})
	if got := filter["item_id"]; got != "item-1" {
		t.Fatalf("item_id filter = %v, want item-1", got)
	}
}
