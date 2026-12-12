package main

import (
	"errors"
	"fmt"
)

type failureCode string

const (
	resourceConflict failureCode = "resource_conflict"
	migrationHistory failureCode = "migration_history"

	rollbackBlocked     failureCode = "rollback_blocked"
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

func failureCodeOf(err error) failureCode {
	var f *failure
	if errors.As(err, &f) {
		return f.code
	}
	return ""
}

func (r *result) fail(err error) {
	r.Code = 2
	r.Error = err.Error()
	r.ErrorCode = failureCodeOf(err)
	r.Retryable = r.ErrorCode == lockBusy
}
