package domain

import (
	"errors"
	"fmt"
	"testing"

	"girdra.dev/girdra/internal/message"
)

func TestDetailReturnsStableCodesAndEnglishMessages(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code string
		want string
	}{
		{"invalid cause", fmt.Errorf("%w: name is invalid", ErrInvalid), "invalid_data", "name is invalid"},
		{"invalid sentinel", ErrInvalid, "invalid_data", message.InvalidData.Text()},
		{"archived sentinel", ErrArchived, "archived", message.Archived.Text()},
		{"not found sentinel", ErrNotFound, "not_found", message.NotFound.Text()},
		{"foreign error", errors.New("request timed out"), "", "request timed out"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			detail := Detail(test.err)
			if detail.Code != test.code || detail.Message != test.want {
				t.Fatalf("Detail = %+v, want code %q and message %q", detail, test.code, test.want)
			}
		})
	}
}
