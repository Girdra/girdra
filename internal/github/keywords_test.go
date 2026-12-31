package github

import "testing"

func TestIssueReferencesExtractsClosingKeywords(t *testing.T) {
	got := IssueReferences(
		"Improve the board",
		"Closes #353, fixes Acme/girdra#354 and RESOLVED: #355.",
	)

	if len(got) != 3 {
		t.Fatalf("got %d references, want 3: %#v", len(got), got)
	}

	if got[0].Keyword != "closes" || got[0].Number != 353 {
		t.Fatalf("first reference = %#v", got[0])
	}

	if got[1].Owner != "Acme" || got[1].Repo != "girdra" || got[1].Number != 354 {
		t.Fatalf("qualified reference = %#v", got[1])
	}
}

func TestIssueReferencesIgnoresUnqualifiedIssueMentions(t *testing.T) {
	got := IssueReferences("Relates to #12", "See #13 and closes #14.")

	if len(got) != 1 || got[0].Number != 14 {
		t.Fatalf("got %#v, want only closing reference #14", got)
	}
}

func TestIssueReferencesDeduplicatesReferences(t *testing.T) {
	got := IssueReferences("Closes #4", "Fixes: #4")

	if len(got) != 1 || got[0].Number != 4 {
		t.Fatalf("got %#v, want one reference", got)
	}
}
