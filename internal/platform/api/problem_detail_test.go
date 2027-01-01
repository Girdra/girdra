package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

func TestProblemDetailsCarryStableCodesAndEnglishMessages(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
		want   string
		params map[string]string
	}{
		{
			"invalid data",
			fmt.Errorf("%w: name is invalid", domain.ErrInvalid),
			http.StatusUnprocessableEntity,
			message.ServerDetail.ID(),
			"name is invalid",
			map[string]string{"detail": "name is invalid"},
		},
		{"archived item", domain.ErrArchived, http.StatusConflict, message.Archived.ID(), message.Archived.Text(), nil},
		{
			"invalid transition",
			fmt.Errorf("%w: this transition is not allowed", domain.ErrInvalidTransition),
			http.StatusConflict,
			message.ServerDetail.ID(),
			"this transition is not allowed",
			map[string]string{"detail": "this transition is not allowed"},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var model *httpproblem.ErrorModel
			if !errors.As(problem(test.err), &model) {
				t.Fatal("problem is not a coded Huma error")
			}

			if model.Status != test.status || model.Code != test.code || model.Detail != test.want {
				t.Fatalf("problem = status %d, code %q, detail %q", model.Status, model.Code, model.Detail)
			}

			if !reflect.DeepEqual(model.Params, test.params) {
				t.Fatalf("problem params = %#v, want %#v", model.Params, test.params)
			}
		})
	}
}

func TestHTTPProblemBodyKeepsTheExistingFieldsAndAddsCode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/invalid", func(c *gin.Context) {
		httpproblem.Abort(c, http.StatusUnprocessableEntity, message.InvalidData)
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/invalid", nil))

	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	for _, field := range []string{"type", "title", "status", "detail", "code"} {
		if _, ok := body[field]; !ok {
			t.Errorf("response is missing %q: %s", field, response.Body.String())
		}
	}

	if response.Code != http.StatusUnprocessableEntity || body["code"] != message.InvalidData.ID() {
		t.Fatalf("response = %d %v", response.Code, body)
	}
}

func TestUncodedValidationErrorKeepsItsSpecificDetailAndStableCode(t *testing.T) {
	var model *httpproblem.ErrorModel
	if !errors.As(httpproblem.From(http.StatusUnprocessableEntity, errors.New("Invalid checklist ID")), &model) {
		t.Fatal("problem is not a coded Huma error")
	}

	if model.Code != message.ServerDetail.ID() || model.Detail != "Invalid checklist ID" ||
		model.Params["detail"] != "Invalid checklist ID" {
		t.Fatalf("problem = code %q, detail %q, params %#v", model.Code, model.Detail, model.Params)
	}
}

func TestLegacyHumaValidationFailureUsesTheGenericCode(t *testing.T) {
	var model *httpproblem.ErrorModel
	if !errors.As(huma.NewError(http.StatusUnprocessableEntity, "Validation failed"), &model) {
		t.Fatal("problem is not a coded Huma error")
	}

	if model.Code != message.InvalidData.ID() || model.Detail != message.InvalidData.Text() {
		t.Fatalf("problem = code %q, detail %q", model.Code, model.Detail)
	}
}
