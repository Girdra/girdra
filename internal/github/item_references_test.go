package github

import (
	"reflect"
	"testing"
)

func TestItemReferences(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		title, body string
		want        []ItemReference
	}{
		{
			name:  "GitHub keyword in the title",
			title: "fix(listes): champs (Closes HS-670)",
			want:  []ItemReference{{PublicID: "HS-670", Closing: true}},
		},
		{
			name: "French keyword, Markdown bold, and case",
			body: "Corrige **hs-670** (suivi dans Girdra).",
			want: []ItemReference{{PublicID: "HS-670"}},
		},
		{
			name: "Fixes and simple mentions do not trigger the fallback",
			body: "Fixes: HS-1, HS-2 et HS-3 & `HS-4`",
			want: []ItemReference{
				{PublicID: "HS-1"},
				{PublicID: "HS-2"},
				{PublicID: "HS-3"},
				{PublicID: "HS-4"},
			},
		},
		{
			name: "each Closes triggers its item's fallback",
			body: "Closes HS-1\nFixes HS-2\nCloses HS-3",
			want: []ItemReference{
				{PublicID: "HS-1", Closing: true},
				{PublicID: "HS-2"},
				{PublicID: "HS-3", Closing: true},
			},
		},
		{
			name: "Girdra-Items remains a reference",
			body: "Girdra-Items: HS-14",
			want: []ItemReference{{PublicID: "HS-14"}},
		},
		{
			name: "simple mention: linked without closing",
			body: "Sans lien avec HS-634/HS-635, voir aussi HS-12.",
			want: []ItemReference{
				{PublicID: "HS-634"}, {PublicID: "HS-635"}, {PublicID: "HS-12"},
			},
		},
		{
			name: "Resolves is only a reference",
			body: "Voir HS-9.\n\nResolves HS-9",
			want: []ItemReference{{PublicID: "HS-9"}},
		},
		{
			name: "false positives ignored",
			body: "1HS-12, HS-0, HS-012, _HS-3, HS-4a, prefix_HS-5",
			want: []ItemReference{},
		},
		{
			name: "configurable prefixes and closing references",
			body: "JWT-12 and closes `jwt-13`, THS-3; HS-12 unchanged",
			want: []ItemReference{
				{PublicID: "JWT-12"},
				{PublicID: "JWT-13", Closing: true},
				{PublicID: "THS-3"},
				{PublicID: "HS-12"},
			},
		},
		{
			name: "a keyword does not close a distant mention",
			body: "Closes #12 et voir HS-7",
			want: []ItemReference{{PublicID: "HS-7"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := ItemReferences(tc.title, tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ItemReferences() = %#v, want %#v", got, tc.want)
			}
		})
	}
}
