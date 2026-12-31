package mcp

// Shared tool inputs; resource-specific contracts live with their registrations.
type idIn struct {
	ID string `json:"id"`
}

type versionIn struct {
	ID      string `json:"id"`
	Version uint64 `json:"version"`
}
