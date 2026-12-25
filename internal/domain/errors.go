// Package domain holds MediumPilot's entities and rules. It performs no I/O and
// knows nothing about MCP, RSS, HTTP or files.
package domain

import "errors"

// Stable conditions that callers match with errors.Is.
var (
	ErrInvalid             = errors.New("invalid input")
	ErrArticleNotFound     = errors.New("article not found")
	ErrArticleNoContent    = errors.New("the feed has only an excerpt of the article")
	ErrDraftNotFound       = errors.New("draft not found")
	ErrDraftExists         = errors.New("draft already exists")
	ErrDraftCorrupt        = errors.New("draft file is not readable as a draft")
	ErrFeedNotConfigured   = errors.New("no feed configured")
	ErrFeedUnavailable     = errors.New("feed unavailable")
	ErrURLNotAllowed       = errors.New("url not allowed")
	ErrUnsupportedPlatform = errors.New("unsupported platform")
)

// ValidationError says which field broke a rule. Reason must never contain the
// rejected value: the message is shown to the client and written to the log.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string { return "invalid " + e.Field + ": " + e.Reason }

// Unwrap lets errors.Is(err, ErrInvalid) match every validation failure.
func (e *ValidationError) Unwrap() error { return ErrInvalid }

func invalid(field, reason string) error {
	return &ValidationError{Field: field, Reason: reason}
}
