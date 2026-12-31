package domain

import "errors"

// ErrNotFound is returned by repositories when the target row does not exist
// (or is soft-deleted). Callers should match it with errors.Is.
var ErrNotFound = errors.New("not found")

// ErrUnauthorized is returned when credentials are wrong or the account may not
// sign in. It never stands for an infrastructure failure.
var ErrUnauthorized = errors.New("unauthorized")

// ValidationError reports input that breaks a content rule. Message is safe to
// show to the client.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }
