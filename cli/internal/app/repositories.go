package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/itzcull/spaces/internal/repository"
)

type Checkout struct {
	Path   string
	URL    string
	Branch string
}

type CheckoutInspector interface {
	Inspect(Checkout) (repository.Observation, error)
}

type RepositoryFinding struct {
	Name string
	Checkout
	repository.Finding
}

func PlanRepositories(declared map[string]Checkout, inspector CheckoutInspector) ([]RepositoryFinding, error) {
	findings := make([]RepositoryFinding, 0, len(declared))
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		checkout := declared[name]
		observed, err := inspector.Inspect(checkout)
		if err != nil {
			return nil, err
		}
		findings = append(findings, RepositoryFinding{
			Name: name, Checkout: checkout, Finding: repository.Preview(observed),
		})
	}
	return findings, nil
}

type UpdateConflict struct {
	Path         string
	ConflictPath string
}

func (e *UpdateConflict) IsChildSpace() bool {
	return strings.EqualFold(e.ConflictPath, "space.json")
}

func (e *UpdateConflict) Error() string {
	if e.IsChildSpace() {
		return fmt.Sprintf("%s contains %s at the target revision; manage it as a separate space", e.Path, e.ConflictPath)
	}
	return fmt.Sprintf("%s: preserve ignored file %q outside the checkout before retrying", e.Path, e.ConflictPath)
}

type CloneError struct{ Cause error }

func (e *CloneError) Error() string { return e.Cause.Error() }
func (e *CloneError) Unwrap() error { return e.Cause }

type PreflightError struct{ Cause error }

func (e *PreflightError) Error() string { return e.Cause.Error() }
func (e *PreflightError) Unwrap() error { return e.Cause }

type CheckoutResult struct {
	Name string
	repository.Observation
	CreatedParent bool
	Skipped       bool
	Before, After string
}

func PreflightRepositories(declared map[string]Checkout, inspector CheckoutInspector) ([]CheckoutResult, error) {
	var plan []CheckoutResult
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		checkout := declared[name]
		observed, err := inspector.Inspect(checkout)
		if err != nil {
			return nil, &PreflightError{err}
		}
		if observed.ConflictPath != "" {
			return nil, &PreflightError{&UpdateConflict{checkout.Path, observed.ConflictPath}}
		}
		switch observed.Status {
		case "occupied", "unsafe", "wrong-remote", "inaccessible":
			return nil, fmt.Errorf("refusing %s checkout: %s", observed.Status, checkout.Path)
		}
		plan = append(plan, CheckoutResult{Name: name, Observation: observed})
	}
	return plan, nil
}
