package dsl

import (
	"fmt"
	"strings"
)

// ValidationError aggregates one or more DSL validation failures.
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	if len(e.Errors) == 1 {
		return e.Errors[0]
	}
	return fmt.Sprintf("%d validation errors:\n  - %s", len(e.Errors), strings.Join(e.Errors, "\n  - "))
}

// ParseError indicates YAML/JSON parsing failure.
type ParseError struct {
	Cause error
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("failed to parse workflow document: %v", e.Cause)
}

func (e *ParseError) Unwrap() error {
	return e.Cause
}

func newValidationError(messages ...string) error {
	return &ValidationError{Errors: messages}
}
