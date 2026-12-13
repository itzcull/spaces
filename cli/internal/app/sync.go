package app

import (
	"errors"
	"fmt"

	"github.com/itzcull/spaces/internal/repository"
)

type CheckoutStore interface {
	CheckoutInspector
	Status(Checkout) repository.Observation
	Clone(Checkout) (createdParent bool, err error)
	Fetch(Checkout) error
	FastForward(Checkout) (before, after string, err error)
}

type FetchError struct {
	Path  string
	Cause error
}

func (e *FetchError) Error() string {
	return fmt.Sprintf("cannot fetch %s; check access to origin and the configured branch: %v", e.Path, e.Cause)
}
func (e *FetchError) Unwrap() error { return e.Cause }

func SyncRepositories(declared map[string]Checkout, store CheckoutStore) ([]CheckoutResult, error) {
	results, err := PreflightRepositories(declared, store)
	if err != nil {
		return nil, err
	}
	for i := range results {
		result := &results[i]
		checkout := declared[result.Name]
		if err := result.sync(checkout, store); err != nil {
			result.Status = "failed"
			for j := i + 1; j < len(results); j++ {
				results[j].Status = "not_processed"
			}
			return results, fmt.Errorf("%s: %w", checkout.Path, err)
		}
	}
	return results, nil
}

func (r *CheckoutResult) sync(c Checkout, store CheckoutStore) error {
	r.Observation = store.Status(c)
	switch r.Status {
	case "missing":
		created, err := store.Clone(c)
		r.CreatedParent = created
		if err != nil {
			return err
		}
		r.Status = "cloned"
		return nil
	case "clean", "behind", "unknown":
		if err := store.Fetch(c); err != nil {
			return &FetchError{Path: c.Path, Cause: err}
		}
		r.Observation = store.Status(c)
		if r.Status == "behind" {
			before, after, err := store.FastForward(c)
			if err != nil {
				var conflict *UpdateConflict
				if errors.As(err, &conflict) {
					r.ConflictPath = conflict.ConflictPath
				}
				return err
			}
			r.Status, r.Before, r.After = "advanced", before, after
			return nil
		}
	}
	r.Skipped = r.Status != "clean"
	return nil
}
