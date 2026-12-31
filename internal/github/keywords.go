// Package github contains provider-independent GitHub protocol helpers.
package github

import (
	"regexp"
	"strconv"
	"strings"
)

type IssueReference struct {
	Keyword string
	Owner   string
	Repo    string
	Number  int
}

var keywordReference = regexp.MustCompile(
	`(?i)\b(closes?|closed|fixes?|fixed|resolves?|resolved)\s*:?\s+(?:(` +
		`[A-Za-z0-9_.-]+` +
		`)/(` +
		`[A-Za-z0-9_.-]+` +
		`))?#([1-9][0-9]*)\b`,
)

// IssueReferences extracts only references introduced by GitHub's closing
// keywords. References in comments or commits are intentionally outside this
// parser: callers pass the PR title and body explicitly.
func IssueReferences(title, body string) []IssueReference {
	matches := keywordReference.FindAllStringSubmatch(title+"\n"+body, -1)
	result := make([]IssueReference, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))

	for _, match := range matches {
		number, err := strconv.Atoi(match[4])
		if err != nil {
			continue
		}

		reference := IssueReference{
			Keyword: strings.ToLower(match[1]),
			Owner:   match[2],
			Repo:    match[3],
			Number:  number,
		}

		key := strings.ToLower(reference.Owner) + "/" +
			strings.ToLower(reference.Repo) + "#" + strconv.Itoa(number)
		if reference.Owner == "" {
			key = "#" + strconv.Itoa(number)
		}

		if _, exists := seen[key]; exists {
			continue
		}

		seen[key] = struct{}{}

		result = append(result, reference)
	}

	return result
}
