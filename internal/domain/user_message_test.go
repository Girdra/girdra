package domain

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"go.girdra.dev/girdra/internal/message"
)

func TestDetailReturnsStableCodesAndEnglishMessages(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		code   string
		want   string
		params map[string]string
	}{
		{
			"invalid cause",
			fmt.Errorf("%w: invalid or duplicate checklist ID", ErrInvalid),
			message.ServerDetail.ID(),
			"invalid or duplicate checklist ID",
			map[string]string{"detail": "invalid or duplicate checklist ID"},
		},
		{"invalid sentinel", ErrInvalid, "invalid_data", message.InvalidData.Text(), nil},
		{"archived sentinel", ErrArchived, "archived", message.Archived.Text(), nil},
		{"not found sentinel", ErrNotFound, "not_found", message.NotFound.Text(), nil},
		{"foreign error", errors.New("request timed out"), "", "request timed out", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			detail := Detail(test.err)
			if detail.Code != test.code || detail.Message != test.want ||
				!reflect.DeepEqual(detail.Params, test.params) {
				t.Fatalf(
					"Detail = %+v, want code %q, message %q, params %#v",
					detail,
					test.code,
					test.want,
					test.params,
				)
			}
		})
	}
}
