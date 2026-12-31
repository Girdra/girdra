package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"girdra.dev/girdra/internal/domain"
)

func TestProblemDetailsAreFrenchSentencesWithoutTechnicalSentinels(t *testing.T) {
	cases := map[error]int{
		fmt.Errorf("%w: nom invalide", domain.ErrInvalid): http.StatusUnprocessableEntity,
		domain.ErrArchived: http.StatusConflict,
		fmt.Errorf("%w: transition", domain.ErrInvalidTransition): http.StatusConflict,
	}

	for err, status := range cases {
		var model *huma.ErrorModel
		if !errors.As(problem(err), &model) {
			t.Fatalf("%v : pas un huma.ErrorModel", err)
		}

		if model.Status != status {
			t.Errorf("%v : statut %d, want %d", err, model.Status, status)
		}

		for _, leaked := range []string{"invalid entity", "entity is", "invalid status transition"} {
			if strings.Contains(model.Detail, leaked) {
				t.Errorf("%v : le détail %q laisse passer %q", err, model.Detail, leaked)
			}
		}
	}
}
