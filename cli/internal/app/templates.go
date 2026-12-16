package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

func (t fileTemplate) filename(date, titleSlug, number, extension string) string {
	stem := strings.NewReplacer("{date}", date, "{slug}", titleSlug, "{number}", number).Replace(t.Filename)
	return stem + "." + extension
}

func (o execution) readTemplate(root string, typ contentType, t fileTemplate) ([]byte, error) {
	info, err := o.Files.Checked(root, t.Source)
	if err != nil {
		return nil, err
	}
	if info == nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular template file: %s", t.Source)
	}
	data, err := o.Files.ReadFile(filepath.Join(root, t.Source))
	if err != nil {
		return nil, err
	}
	if issues := typ.Requires.check(t.Source, data); len(issues) > 0 {
		return nil, fmt.Errorf("%s: %s", t.Source, issues[0].Message())
	}
	return data, nil
}

func (o execution) validateTemplates(root string, c *config) error {
	for _, key := range sortedKeys(c.ContentTypes) {
		typ := c.ContentTypes[key]
		for _, name := range sortedKeys(typ.Templates) {
			t := typ.Templates[name]
			label := "contentTypes." + key + ".templates." + name
			if _, err := o.readTemplate(root, typ, t); err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			sample := t.filename("2006-01-02", "example", "1", typ.Extensions[0])
			if !resource.SafePath(sample) || !typ.matches(sample) {
				return fmt.Errorf("%s: filename %q generates %q outside the name rule", label, t.Filename, sample)
			}
		}
	}
	return nil
}
