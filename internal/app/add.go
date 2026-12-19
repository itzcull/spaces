package app

import (
	"bytes"
	"fmt"
	"path/filepath"

	"github.com/itzcull/spaces/internal/resource"
)

func (o execution) addType(root string, m manifest) error {
	alias := o.Alias
	if alias == "" {
		alias = "registry"
	}
	if !namePattern.MatchString(alias) {
		return fmt.Errorf("invalid import alias %q", alias)
	}
	var local config
	if err := decode(m.declaration, &local); err != nil {
		return err
	}
	if _, ok := local.Imports[alias]; ok {
		return fmt.Errorf("imports.%s already exists; choose --alias", alias)
	}
	rel := ".spaces/types/" + alias + ".json"
	if info, err := o.Files.Checked(root, rel); err != nil || info != nil {
		return fmt.Errorf("unsafe or existing %s", rel)
	}
	var c catalogue
	data, err := c.item(o.Registry, o.Argument, "type")
	if err != nil {
		return err
	}
	pin := typeImport{Types: []string{o.Argument}, Release: c.Types[o.Argument], SHA256: resource.Digest(data)}
	bundle, err := pin.parse(data)
	if err != nil {
		return err
	}
	if err := bundle.register(m.Config, alias+"-", pin.Types, &ImportError{}); err != nil {
		return err
	}
	if local.Imports == nil {
		local.Imports = map[string]typeImport{}
	}
	local.Imports[alias] = pin

	// Never publish an import until the exact bundle is on disk.
	path := filepath.Join(root, rel)
	if err := o.Files.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	if err := o.Files.CreateFile(path, data); err != nil {
		return err
	}
	o.created(rel)
	info, err := o.Files.Lookup(m.Source)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("expected regular declaration: %s", m.Source)
	}
	current, err := o.Files.ReadFile(m.Source)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, m.declaration) {
		return fmt.Errorf("declaration changed during installation; review %s", rel)
	}
	if err := o.Files.Replace(m.Source, pretty(local), info.Mode().Perm()); err != nil {
		return err
	}
	o.data("Imported " + alias + "-" + o.Argument + "; reference it in spaces.json to enforce it")
	return nil
}
