package app

import (
	"path/filepath"
	"strings"
)

type Activation struct {
	Name, Path  string
	Environment map[string]string
}

func (svc Service) ResolveActivation(selector string) (Activation, error) {
	var root, id string
	var err error
	switch {
	case selector == "":
		root, err = svc.resolveTarget(".")
		if err == nil {
			root, err = svc.enclosingRoot(root)
		}
	case explicitPath(selector):
		root, err = svc.resolveTarget(selector)
	case namePattern.MatchString(selector):
		id = selector
		root, err = svc.namedRoot(id)
	default:
		return Activation{}, SelectorError("invalid space ID %q; use ./ for a relative path", selector)
	}
	if err != nil {
		return Activation{}, err
	}
	m, err := loadManifest(root, execution{Service: svc})
	if err != nil {
		return Activation{}, err
	}
	if id != "" && m.Config.Name != id {
		return Activation{}, SelectorError("%s declares %q, expected %q", m.Source, m.Config.Name, id)
	}
	return Activation{
		Name: m.Config.Name, Path: root,
		Environment: m.Config.activationEnvironment(root),
	}, nil
}

func (c *config) activationEnvironment(root string) map[string]string {
	values := map[string]string{"SPACE_ROOT": root, "SPACE_NAME": c.Name}
	expand := strings.NewReplacer("${SPACE_ROOT}", root, "${SPACE_NAME}", c.Name)
	for key, value := range c.Environment {
		values[key] = expand.Replace(value)
	}
	return values
}

func (svc Service) namedRoot(id string) (string, error) {
	home, err := svc.Locations.SpacesHome()
	if err != nil {
		return "", err
	}
	base, err := svc.resolveTarget(home)
	if err != nil {
		return "", err
	}
	return svc.resolveTarget(filepath.Join(base, id))
}

func explicitPath(selector string) bool {
	return filepath.IsAbs(selector) || selector == "." || selector == ".." ||
		strings.HasPrefix(selector, "./") || strings.HasPrefix(selector, "../")
}
