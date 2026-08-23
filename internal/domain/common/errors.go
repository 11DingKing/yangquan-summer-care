package common

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrForbidden     = errors.New("forbidden")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrInvalid       = errors.New("invalid input")
	ErrCapacity      = errors.New("capacity exceeded")
	ErrTransition    = errors.New("invalid transition")
	ErrVersion       = errors.New("version conflict")
	ErrLeaseLost     = errors.New("lease lost")
	ErrAlreadyExists = errors.New("already exists")
)

type FieldViolation struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ValidationError struct {
	Violations []FieldViolation `json:"violations"`
}

func (e *ValidationError) Error() string {
	if len(e.Violations) == 0 {
		return ErrInvalid.Error()
	}
	return fmt.Sprintf("%s: %s %s", ErrInvalid, e.Violations[0].Field, e.Violations[0].Message)
}

func (e *ValidationError) Unwrap() error { return ErrInvalid }

type OperationError struct {
	Operation string
	Entity    string
	ID        string
	Err       error
}

func (e *OperationError) Error() string {
	return fmt.Sprintf("%s %s %s: %v", e.Operation, e.Entity, e.ID, e.Err)
}

func (e *OperationError) Unwrap() error { return e.Err }

func Wrap(operation, entity, id string, err error) error {
	if err == nil {
		return nil
	}
	return &OperationError{Operation: operation, Entity: entity, ID: id, Err: err}
}
