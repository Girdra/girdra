package domain

import (
	"errors"
	"fmt"
	"testing"
)

func TestUserMessageDropsTheTechnicalSentinelAndKeepsTheCause(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"sentinel préfixe": {fmt.Errorf("%w: nom invalide", ErrInvalid), "nom invalide"},
		"jointure marché": {
			errors.Join(ErrInvalid, errors.New("les données de marché ne sont pas activées")),
			"les données de marché ne sont pas activées",
		},
		"plusieurs causes": {
			errors.Join(ErrInvalid, errors.New("première"), errors.New("seconde")), "première ; seconde",
		},
		"sentinelle seule invalide":  {ErrInvalid, "Les données saisies sont invalides."},
		"sentinelle seule archivée":  {ErrArchived, "Cet élément est archivé."},
		"transition":                 {ErrInvalidTransition, "Ce changement de statut n’est pas possible."},
		"enveloppe sans message":     {fmt.Errorf("%w", ErrNotFound), "Élément introuvable."},
		"erreur étrangère inchangée": {errors.New("délai dépassé"), "délai dépassé"},
		"nil":                        {nil, ""},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := UserMessage(tc.err); got != tc.want {
				t.Fatalf("UserMessage = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUserMessageNeverLeaksEnglishSentinels(t *testing.T) {
	for _, entry := range sentinelMessages {
		if got := UserMessage(fmt.Errorf("%w: détail", entry.sentinel)); got != "détail" {
			t.Errorf("%v : %q", entry.sentinel, got)
		}

		if got := UserMessage(entry.sentinel); got != entry.fallback {
			t.Errorf("%v : %q, want %q", entry.sentinel, got, entry.fallback)
		}
	}
}
