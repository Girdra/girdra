package technical

// The values in this package are wire/storage contracts. They are deliberately
// separate from option.OptionType and workflow status values, which are
// user-configurable records stored in MongoDB.

type MCPScope string

const (
	MCPScopeRead    MCPScope = "girdra.read"
	MCPScopeWrite   MCPScope = "girdra.write"
	MCPScopeOffline MCPScope = "offline_access"
)

func (v MCPScope) Valid() bool {
	switch v {
	case MCPScopeRead, MCPScopeWrite, MCPScopeOffline:
		return true
	default:
		return false
	}
}

type AttachmentOwnerType string

const (
	AttachmentOwnerItem AttachmentOwnerType = "item"
)

func (v AttachmentOwnerType) Valid() bool {
	return v == AttachmentOwnerItem
}
