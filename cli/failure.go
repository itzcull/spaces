package main

import (
	"errors"
	"fmt"

	"github.com/itzcull/spaces/internal/app"
)

type failureCode string

const (
	resourceConflict failureCode = "resource_conflict"
	migrationHistory failureCode = "migration_history"

	rollbackBlocked     failureCode = "rollback_blocked"
	repoFetch           failureCode = "repo_fetch"
	childConflict       failureCode = "child_conflict"
	repoClone           failureCode = "repo_clone"
	repoIgnoredConflict failureCode = "repo_ignored_conflict"
	skillFetch          failureCode = "skill_fetch"
	migrationEndpoint   failureCode = "migration_endpoint"
	invalidDecision     failureCode = "invalid_decision"
	invalidDecisionLink failureCode = "invalid_decision_link"
	invalidSelector     failureCode = "invalid_selector"
	lockBusy            failureCode = "lock_busy"
)

type failure struct {
	code  failureCode
	cause error
}

func (e *failure) Error() string { return e.cause.Error() }
func (e *failure) Unwrap() error { return e.cause }

func fail(code failureCode, format string, args ...any) error {
	return &failure{code: code, cause: fmt.Errorf(format, args...)}
}

type pathConflict struct{ path string }

func (e *pathConflict) Error() string { return "conflicting resource: " + e.path }

type endpointConflict struct {
	move  operation
	cause error
}

func (e *endpointConflict) Error() string {
	return fmt.Sprintf("%s -> %s: %v", e.move.From, e.move.To, e.cause)
}
func (e *endpointConflict) Unwrap() error { return e.cause }

func failureCodeOf(err error) failureCode {
	var child *childLocationError
	if errors.As(err, &child) {
		return childConflict
	}
	var fetch *app.FetchError
	if errors.As(err, &fetch) {
		return repoFetch
	}
	var clone *app.CloneError
	if errors.As(err, &clone) {
		return repoClone
	}
	var update *app.UpdateConflict
	if errors.As(err, &update) {
		if update.IsChildSpace() {
			return childConflict
		}
		return repoIgnoredConflict
	}
	var conflict *pathConflict
	if errors.As(err, &conflict) {
		return resourceConflict
	}
	var endpoint *endpointConflict
	if errors.As(err, &endpoint) {
		return migrationEndpoint
	}
	var f *failure
	if errors.As(err, &f) {
		return f.code
	}
	return ""
}
