package app

import (
	"errors"
	"fmt"
)

type FailureCode string

const (
	ResourceConflict FailureCode = "resource_conflict"
	MigrationHistory FailureCode = "migration_history"

	RollbackBlocked   FailureCode = "rollback_blocked"
	ChildConflict     FailureCode = "child_conflict"
	MigrationEndpoint FailureCode = "migration_endpoint"
	InvalidSelector   FailureCode = "invalid_selector"
	LockBusy          FailureCode = "lock_busy"
)

type failure struct {
	code  FailureCode
	cause error
}

func (e *failure) Error() string { return e.cause.Error() }
func (e *failure) Unwrap() error { return e.cause }

func SelectorError(format string, args ...any) error { return fail(InvalidSelector, format, args...) }

func fail(code FailureCode, format string, args ...any) error {
	return &failure{code: code, cause: fmt.Errorf(format, args...)}
}

type PathConflict struct{ Path string }

func (e *PathConflict) Error() string { return "conflicting resource: " + e.Path }

type EndpointConflict struct {
	Move  operation
	cause error
}

func (e *EndpointConflict) Error() string {
	return fmt.Sprintf("%s -> %s: %v", e.Move.From, e.Move.To, e.cause)
}
func (e *EndpointConflict) Unwrap() error { return e.cause }

func FailureCodeOf(err error) FailureCode {
	var child *ChildLocationError
	if errors.As(err, &child) {
		return ChildConflict
	}
	var conflict *PathConflict
	if errors.As(err, &conflict) {
		return ResourceConflict
	}
	var endpoint *EndpointConflict
	if errors.As(err, &endpoint) {
		return MigrationEndpoint
	}
	var f *failure
	if errors.As(err, &f) {
		return f.code
	}
	return ""
}
