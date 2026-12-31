package github

import (
	"regexp"
	"strings"
)

// ItemReference is a Girdra item named by its public identifier (TASK-12) in a
// Pull Request. A reference following `Closes` triggers the configured fallback.
type ItemReference struct {
	PublicID string
	Closing  bool
}

var (
	itemPublicIDPattern = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_-])([a-z][a-z0-9]{1,9}-[1-9][0-9]*)\b`)
	itemClosingPattern  = regexp.MustCompile(
		`(?i)(?:^|[^\p{L}\p{N}_])closes\s*:?\s+((?:\*\*|\x60)?[a-z][a-z0-9]{1,9}-[1-9][0-9]*(?:\*\*|\x60)?)`,
	)
)

// ItemReferences lists the identifiers of a Pull Request title and body,
// once each and in order of appearance. Every `Closes TASK-12` marks its item as a
// legacy fallback trigger; other references remain links only.
func ItemReferences(title, body string) []ItemReference {
	text := title + "\n" + body

	closing := make(map[string]struct{})

	for _, match := range itemClosingPattern.FindAllStringSubmatch(text, -1) {
		if id := itemPublicIDPattern.FindStringSubmatch(match[1]); len(id) > 1 {
			closing[strings.ToUpper(id[1])] = struct{}{}
		}
	}

	result := []ItemReference{}
	seen := map[string]struct{}{}

	for _, match := range itemPublicIDPattern.FindAllStringSubmatch(text, -1) {
		id := strings.ToUpper(match[1])
		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		_, isClosing := closing[id]
		result = append(result, ItemReference{PublicID: id, Closing: isClosing})
	}

	return result
}
