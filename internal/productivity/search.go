package productivity

// SearchResult is a result from the global, owner-scoped item search.
type SearchResult struct {
	Item      Item
	Excerpt   string
	Highlight string
	Fuzzy     bool
}
