package app

import (
	"maps"
	"slices"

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
