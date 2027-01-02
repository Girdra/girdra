package productivity

import "testing"

func TestViewsCanSortAndFilterByThePortalVotes(t *testing.T) {
	if !supportedListViewSort(portalVotesField) {
		t.Fatal("the votes of the portal are a sort criterion")
	}

	valid := ViewFilter{Field: portalVotesField, Operator: filterAtLeast, Values: []string{"3"}}
	if !supportedViewFilter(valid) {
		t.Fatal("at least 3 votes must be accepted")
	}

	for _, bad := range []ViewFilter{
		{Field: portalVotesField, Operator: filterEq, Values: []string{"3"}},
		{Field: portalVotesField, Operator: filterAtLeast, Values: []string{"-1"}},
		{Field: portalVotesField, Operator: filterAtLeast, Values: []string{"many"}},
		{Field: portalVotesField, Operator: filterAtLeast},
	} {
		if supportedViewFilter(bad) {
			t.Fatalf("%+v must be refused", bad)
		}
	}

	if !IsCompleteViewFilter(valid) {
		t.Fatal("a filter with a count is complete")
	}
}
