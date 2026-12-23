package domainerrors

import (
	"errors"
	"fmt"
)

// Typed domain error sentinels mapped centrally at the HTTP boundary.
var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
	ErrRateLimited  = errors.New("rate limited")
)

// DomainError wraps a sentinel with a safe, client-facing message.
type DomainError struct {
	Sentinel error
	Message  string
}

func (e DomainError) Error() string {
	if e.Message == "" {
		return e.Sentinel.Error()
	}
	return fmt.Sprintf("%s: %s", e.Sentinel.Error(), e.Message)
}

func (e DomainError) Unwrap() error {
	return e.Sentinel
}

// Wrap attaches a safe client-facing message to a domain sentinel.
func Wrap(sentinel error, message string) error {
	return DomainError{
		Sentinel: sentinel,
		Message:  message,
	}
}

// PublicMessage returns the safe message if err is a DomainError, or fallback otherwise.
func PublicMessage(err error, fallback string) string {
	var de DomainError
	if errors.As(err, &de) && de.Message != "" {
		return de.Message
	}
	return fallback
}
