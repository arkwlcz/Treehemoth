// Package apperr defines translatable application errors.
//
// The backend never builds user-facing sentences. Instead every error carries
// a stable code (for example "json.syntax") plus parameters. The frontend looks
// the code up in its language files (errors.<code>) and interpolates params.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Error is a translatable error. Error() returns JSON so that it survives the
// Wails bridge (which transports errors as strings).
type Error struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func (e *Error) Error() string {
	b, err := json.Marshal(e)
	if err != nil {
		return fmt.Sprintf(`{"code":%q}`, e.Code)
	}
	return string(b)
}

// New creates an error with a code and key/value parameter pairs.
func New(code string, kv ...any) *Error {
	e := &Error{Code: code}
	if len(kv) > 1 {
		e.Params = make(map[string]any, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			e.Params[fmt.Sprint(kv[i])] = kv[i+1]
		}
	}
	return e
}

// Wrap converts any error into an *Error, keeping existing codes.
func Wrap(code string, err error) error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	return New(code, "detail", err.Error())
}
