// Package message holds what the server says to people.
//
// An error has a stable code: the interface shows the text of its own language
// file for that code, and the English text of the server is only a fallback.
// E-mails and notifications leave the interface, so their texts have a language
// resource here (see Text).
package message

import (
	"errors"
	"fmt"
	"strings"
)

// Code identifies one error that a person can see. Its identifier never
// changes; codes.go lists them all.
type Code struct{ id, text string }

// ID is the stable identifier sent by the API.
func (c Code) ID() string { return c.id }

// Text is the English text, with its {variables}.
func (c Code) Text() string { return c.text }

// Detail is an error as the API sends it.
type Detail struct {
	Code    string            `bson:"code,omitempty"   json:"code,omitempty"   doc:"Stable identifier of the error."`
	Message string            `bson:"message"          json:"message"          doc:"English text of the error."`
	Params  map[string]string `bson:"params,omitempty" json:"params,omitempty" doc:"Variables of the text."`
	Reason  *Detail           `bson:"reason,omitempty" json:"reason,omitempty" doc:"Cause of the error, for the variable {reason}."`
}

// Error is an error with a code. AsDetail gives its text for a person.
type Error struct {
	code   Code
	params map[string]string
	class  error
	reason error
}

// New returns an error with the variables given as name, value pairs.
func (c Code) New(params ...any) error { return c.As(nil, params...) }

// As returns an error that also matches class, such as domain.ErrInvalid.
func (c Code) As(class error, params ...any) error {
	return &Error{code: c, params: variables(params), class: class}
}

// Wrap returns an error caused by reason, which the text shows as {reason}.
func (c Code) Wrap(reason error, params ...any) error {
	return &Error{code: c, params: variables(params), reason: reason}
}

// WrapAs is Wrap for an error that also matches class.
func (c Code) WrapAs(class, reason error, params ...any) error {
	return &Error{code: c, params: variables(params), class: class, reason: reason}
}

func (e *Error) Error() string {
	text := e.AsDetail().Message
	if e.class != nil {
		return e.class.Error() + ": " + text
	}

	return text
}

// Unwrap exposes the class and the reason.
func (e *Error) Unwrap() []error {
	result := make([]error, 0, 2)

	for _, err := range []error{e.class, e.reason} {
		if err != nil {
			result = append(result, err)
		}
	}

	return result
}

// AsDetail returns the code, the variables and the English text.
func (e *Error) AsDetail() Detail {
	result := Detail{Code: e.code.id, Params: e.params}
	values := e.params

	if e.reason != nil {
		reason := DetailOf(e.reason)
		result.Reason = &reason
		values = map[string]string{"reason": reason.Message}

		for name, value := range e.params {
			values[name] = value
		}
	}

	result.Message = Render(e.code.text, values)

	return result
}

// DetailOf returns the code and the text of the first coded error of err. An
// error without a code only has its English text.
func DetailOf(err error) Detail {
	if err == nil {
		return Detail{}
	}

	if coded, ok := errors.AsType[interface {
		error
		AsDetail() Detail
	}](err); ok {
		return coded.AsDetail()
	}

	return Detail{Message: err.Error()}
}

// Render replaces the {variables} of a text.
func Render(text string, values map[string]string) string {
	pairs := make([]string, 0, 2*len(values))
	for name, value := range values {
		pairs = append(pairs, "{"+name+"}", value)
	}

	return strings.NewReplacer(pairs...).Replace(text)
}

func variables(pairs []any) map[string]string {
	if len(pairs) == 0 {
		return nil
	}

	result := make(map[string]string, len(pairs)/2)
	for index := 1; index < len(pairs); index += 2 {
		result[fmt.Sprint(pairs[index-1])] = fmt.Sprint(pairs[index])
	}

	return result
}
