package app

import (
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/itzcull/spaces/internal/resource"
)

func selectName(option, value string, choices []string) (string, error) {
	if value == "" && len(choices) == 1 {
		return choices[0], nil
	}
	if !slices.Contains(choices, value) {
		return "", fmt.Errorf("choose --%s from: %s", option, strings.Join(choices, ", "))
	}
	return value, nil
}

func (m manifest) destinations(key string) []string {
	var choices []string
	for _, path := range sortedKeys(m.folders) {
		t := m.Config.Types[m.folders[path]]
		if slices.Contains(t.Accepts, key) {
			choices = append(choices, path)
			continue
		}
		for name, child := range t.children {
			if child == key && !m.Config.excluded(filepath.Join(path, name)) {
				choices = append(choices, path)
				break
			}
		}
	}
	return choices
}

func nextNumber(entries []fs.DirEntry, t fileTemplate, extension string) (string, error) {
	pattern := regexp.QuoteMeta(t.Filename)
	pattern = strings.NewReplacer(`\{number\}`, `([0-9]+)`, `\{slug\}`, `.+`, `\{date\}`, `[0-9]{4}-[0-9]{2}-[0-9]{2}`).Replace(pattern)
	re, err := regexp.Compile(`\A` + pattern + `\.` + regexp.QuoteMeta(extension) + `\z`)
	if err != nil {
		return "", err
	}
	highest := 0
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		match := re.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		n, err := strconv.Atoi(match[1])
		if err != nil || n == math.MaxInt {
			return "", fmt.Errorf("number too large in %s", entry.Name())
		}
		highest = max(highest, n)
	}
	return strconv.Itoa(highest + 1), nil
}

func (o execution) createContent(root string, m manifest) error {
	c := m.Config
	key := o.Argument
	typ, ok := c.Types[key]
	if !ok || typ.Kind != "file" {
		return fmt.Errorf("unknown content type %q", key)
	}
	if len(typ.Templates) == 0 {
		return fmt.Errorf("content type %s has no templates", key)
	}
	name, err := selectName("template", o.Template, sortedKeys(typ.Templates))
	if err != nil {
		return err
	}
	folders := m.destinations(key)
	if len(folders) == 0 {
		return fmt.Errorf("no declared folder accepts %s", key)
	}
	dir, err := selectName("folder", o.Folder, folders)
	if err != nil {
		return err
	}

	if dir != "." {
		info, err := o.Files.Checked(root, dir)
		if err != nil {
			return err
		}
		if info == nil || !info.IsDir() {
			return fmt.Errorf("expected folder %s; review spaces plan and sync", dir)
		}
	}
	t := typ.Templates[name]
	titleSlug := slug(o.Title)
	if strings.TrimSpace(o.Title) == "" || titleSlug == "" && strings.Contains(t.Filename, "{slug}") {
		return fmt.Errorf("provide a title with letters or digits")
	}
	data, err := o.readTemplate(root, typ, t)
	if err != nil {
		return fmt.Errorf("types.%s.templates.%s: %w", key, name, err)
	}
	ext := typ.Extensions[0]
	number := ""
	if strings.Contains(t.Filename, "{number}") {
		entries, err := o.Files.ReadDir(filepath.Join(root, dir))
		if err != nil {
			return err
		}
		number, err = nextNumber(entries, t, ext)
		if err != nil {
			return err
		}
	}
	filename := t.filename(time.Now().Format(time.DateOnly), titleSlug, number, ext)
	rel := filepath.Join(dir, filename)
	if !resource.SafePath(rel) || c.excluded(rel) {
		return fmt.Errorf("unsafe or excluded filename: %s", rel)
	}
	if !typ.matches(filename) {
		return fmt.Errorf("filename %q does not match %s", filename, key)
	}
	if match, reason := c.classify(m.folders[dir], filename, false); match != key {
		return fmt.Errorf("%s must match only %s: %s", rel, key, reason)
	}
	if _, err := o.Files.Checked(root, rel); err != nil {
		return err
	}
	if err := o.Files.CreateFile(filepath.Join(root, rel), data); err != nil {
		return err
	}
	o.out.Changed = true
	o.data(rel)
	return nil
}
