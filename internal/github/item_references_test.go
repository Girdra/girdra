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
			name:  "mot-clé GitHub dans le titre",
			title: "fix(listes): champs (Closes HS-670)",
			want:  []ItemReference{{PublicID: "HS-670", Closing: true}},
		},
		{
			name: "mot-clé français, gras Markdown et casse",
			body: "Corrige **hs-670** (suivi dans Girdra).",
			want: []ItemReference{{PublicID: "HS-670"}},
		},
		{
			name: "Fixes et mentions simples ne déclenchent pas le fallback",
			body: "Fixes: HS-1, HS-2 et HS-3 & `HS-4`",
			want: []ItemReference{
				{PublicID: "HS-1"},
				{PublicID: "HS-2"},
				{PublicID: "HS-3"},
				{PublicID: "HS-4"},
			},
		},
		{
			name: "chaque Closes déclenche le fallback de son item",
			body: "Closes HS-1\nFixes HS-2\nCloses HS-3",
			want: []ItemReference{
				{PublicID: "HS-1", Closing: true},
				{PublicID: "HS-2"},
				{PublicID: "HS-3", Closing: true},
			},
		},
		{
			name: "Girdra-Items reste une référence",
			body: "Girdra-Items: HS-14",
			want: []ItemReference{{PublicID: "HS-14"}},
		},
		{
			name: "simple mention : liée sans clôture",
			body: "Sans lien avec HS-634/HS-635, voir aussi HS-12.",
			want: []ItemReference{
				{PublicID: "HS-634"}, {PublicID: "HS-635"}, {PublicID: "HS-12"},
			},
		},
		{
			name: "Resolves reste une référence seulement",
			body: "Voir HS-9.\n\nResolves HS-9",
			want: []ItemReference{{PublicID: "HS-9"}},
		},
		{
			name: "faux positifs ignorés",
			body: "1HS-12, HS-0, HS-012, _HS-3, HS-4a, prefix_HS-5",
			want: []ItemReference{},
		},
		{
			name: "préfixes configurables et références de clôture",
			body: "JWT-12 et closes `jwt-13`, THS-3 ; HS-12 inchangé",
			want: []ItemReference{
				{PublicID: "JWT-12"},
				{PublicID: "JWT-13", Closing: true},
				{PublicID: "THS-3"},
				{PublicID: "HS-12"},
			},
		},
		{
			name: "un mot-clé ne clôt pas une mention éloignée",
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
