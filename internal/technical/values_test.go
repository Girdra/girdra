package technical

import "testing"

func TestTechnicalValuesValidateOnlyKnownWireValues(t *testing.T) {
	if !MCPScopeWrite.Valid() || MCPScope("girdra.admin").Valid() {
		t.Fatal("MCP scopes must accept only known wire values")
	}

	if !AttachmentOwnerItem.Valid() || AttachmentOwnerType("invoice").Valid() {
		t.Fatal("attachment owners must accept only known wire values")
	}
}
