package mcp

import (
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/mcpauth"
)

func TestAttachmentMCPMetadataOmitsObjectKeys(t *testing.T) {
	service, store, _, ownerID := newMCPAttachmentTestService()
	token := mcpauth.Token{
		Subject: ownerID,
		Scopes:  []string{mcpauth.ScopeRead, mcpauth.ScopeWrite},
	}
	assertSafeMetadata := func(tool, result string) {
		t.Helper()

		if strings.Contains(result, "ObjectKey") || strings.Contains(result, store.key) {
			t.Fatalf("%s exposed a storage key: %s", tool, result)
		}
	}

	listed := callMCPTool(
		t, service, token, "girdra_list_attachments",
		`{"ownerType":"item","itemId":"item-1"}`,
	)
	assertSafeMetadata("girdra_list_attachments", listed)

	if !strings.Contains(listed, "attachment-1") || !strings.Contains(listed, "OriginalFilename") {
		t.Fatalf("attachment metadata missing from MCP list: %s", listed)
	}

	uploaded := callMCPTool(
		t,
		service,
		token,
		"girdra_upload_attachment",
		`{"ownerType":"item","itemId":"item-1","parentVersion":1,"filename":"new.png","contentType":"image/png","dataBase64":"iVBORw0KGgo="}`,
	)
	assertSafeMetadata("girdra_upload_attachment", uploaded)

	if !strings.Contains(uploaded, "OriginalFilename") {
		t.Fatalf("uploaded metadata missing from MCP response: %s", uploaded)
	}

	renamed := callMCPTool(
		t, service, token, "girdra_rename_attachment",
		`{"attachmentId":"attachment-1","version":1,"filename":"renamed.png"}`,
	)
	assertSafeMetadata("girdra_rename_attachment", renamed)

	archived := callMCPTool(
		t, service, token, "girdra_archive_attachment",
		`{"attachmentId":"attachment-1","version":2}`,
	)
	assertSafeMetadata("girdra_archive_attachment", archived)

	restored := callMCPTool(
		t, service, token, "girdra_restore_attachment",
		`{"attachmentId":"attachment-1","version":3}`,
	)
	assertSafeMetadata("girdra_restore_attachment", restored)
}
