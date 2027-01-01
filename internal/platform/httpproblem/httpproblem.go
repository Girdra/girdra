// Package httpproblem builds the RFC 7807 problem+json bodies returned by the HTTP layer.
//
// Each body has a stable code and the English text of the error. The interface shows the text of
// its own language file for the code.
package httpproblem

import (
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// TypeBlank is the RFC 7807 type used when no problem type URI is registered.
const TypeBlank = "about:blank"

// ErrorModel is the Huma error body with the code of the error.
type ErrorModel struct {
	huma.ErrorModel

	Code   string            `json:"code,omitempty"   doc:"Stable identifier of the error. docs/errors.md explains it."`
	Params map[string]string `json:"params,omitempty" doc:"Variables of the text."`
	Reason *message.Detail   `json:"reason,omitempty" doc:"Cause of the error, for the variable {reason}."`
}

// Unwrap lets callers read the standard Huma model.
func (e *ErrorModel) Unwrap() error { return &e.ErrorModel }

// AsDetail returns the error without its HTTP members.
func (e *ErrorModel) AsDetail() message.Detail {
	return message.Detail{Code: e.Code, Message: e.Detail, Params: e.Params, Reason: e.Reason}
}

// init gives a code to the errors that Huma creates itself, such as a failed validation.
func init() {
	huma.NewError = func(status int, text string, errs ...error) huma.StatusError {
		for _, err := range errs {
			if detail := domain.Detail(err); detail.Code != "" {
				return model(status, detail, errs...)
			}
		}

		if (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity) &&
			strings.EqualFold(strings.TrimSpace(text), "validation failed") {
			return model(status, message.DetailOf(message.InvalidData.New()), errs...)
		}

		return model(status, detailOf(status, errors.New(text)), errs...)
	}
}

func model(status int, detail message.Detail, errs ...error) *ErrorModel {
	result := &ErrorModel{
		ErrorModel: huma.ErrorModel{Status: status, Title: http.StatusText(status), Detail: detail.Message},
		Code:       detail.Code, Params: detail.Params, Reason: detail.Reason,
	}

	for _, err := range errs {
		if err != nil {
			result.Add(err)
		}
	}

	return result
}

// codeOf is the code of an error that only has a status.
func codeOf(status int) message.Code {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return message.ServerDetail
	case http.StatusUnauthorized:
		return message.Unauthenticated
	case http.StatusForbidden:
		return message.Forbidden
	case http.StatusNotFound:
		return message.NotFound
	case http.StatusConflict:
		return message.Conflict
	case http.StatusRequestEntityTooLarge:
		return message.RequestTooLarge
	case http.StatusTooManyRequests:
		return message.TooManyRequests
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return message.Unavailable
	case http.StatusInternalServerError:
		return message.InternalError
	default:
		return message.Code{}
	}
}

// New returns the error of a Huma operation.
func New(status int, code message.Code, params ...any) error {
	return From(status, code.New(params...))
}

// From returns the error of a Huma operation for a coded error. The causes are listed in the body.
func From(status int, err error, causes ...error) error {
	return model(status, detailOf(status, err), causes...)
}

// detailOf adds the code of the status to an error without a code.
func detailOf(status int, err error) message.Detail {
	detail := domain.Detail(err)
	if detail.Code == "" {
		code := codeOf(status)
		detail = message.Detail{
			Code: code.ID(), Message: detail.Message, Params: map[string]string{"detail": detail.Message},
		}
	}

	return detail
}

// Body returns the problem+json payload of an error.
func Body(status int, err error) gin.H {
	detail := detailOf(status, err)
	body := gin.H{
		"type": TypeBlank, "title": http.StatusText(status), "status": status,
		"code": detail.Code, "detail": detail.Message,
	}

	if len(detail.Params) > 0 {
		body["params"] = detail.Params
	}

	if detail.Reason != nil {
		body["reason"] = detail.Reason
	}

	return body
}

// Abort writes the problem+json payload and stops the handler chain.
func Abort(c *gin.Context, status int, code message.Code, params ...any) {
	AbortError(c, status, code.New(params...))
}

// AbortError is Abort for an existing error.
func AbortError(c *gin.Context, status int, err error) {
	c.AbortWithStatusJSON(status, Body(status, err))
}
