package app

import (
	"path/filepath"
	"strings"
)

func (svc Service) ResolveActivation(selector string) (SpaceNode, error) {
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
		return SpaceNode{}, SelectorError("invalid space ID %q; use ./ for a relative path", selector)
	}
	if err != nil {
		return SpaceNode{}, err
	}
	m, err := loadManifest(root, execution{Service: svc})
	if err != nil {
		return SpaceNode{}, err
	}
	if id != "" && m.Config.Name != id {
		return SpaceNode{}, SelectorError("%s declares %q, expected %q", m.Source, m.Config.Name, id)
	}
	return SpaceNode{Name: m.Config.Name, Path: root}, nil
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
