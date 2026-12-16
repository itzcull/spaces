package app

import (
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

type FileFinding struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Name   string `json:"name,omitempty"`
}

func (f FileFinding) Message() string {
	if f.Name == "" {
		return f.Reason
	}
	return f.Reason + ": " + f.Name
}

func (t contentType) matches(filename string) bool {
	for _, ext := range t.Extensions {
		if stem, ok := strings.CutSuffix(filename, "."+ext); ok && t.filename.MatchString(stem) {
			return true
		}
	}
	return false
}

func (c *config) classify(dir, filename string) (string, string) {
	parent := resource.PathKey(dir)
	nearest, ok := c.foldersByPath[parent]
	for !ok && parent != "." {
		parent = filepath.Dir(parent)
		nearest, ok = c.foldersByPath[parent]
	}
	if !ok || parent != resource.PathKey(dir) && !nearest.Subfolders {
		return "", "undeclared_folder"
	}
	match := ""
	for _, key := range nearest.Accepts {
		if c.ContentTypes[key].matches(filename) {
			if match != "" {
				return "", "ambiguous_type"
			}
			match = key
		}
	}
	if match == "" {
		return "", "no_matching_type"
	}
	return match, ""
}

func (o execution) checkFiles(root string, c *config) (bool, error) {
	drift := false
	err := o.walkSpace(root, c, nil, func(path, rel string, d fs.DirEntry) error {
		if rel == resource.Declaration || !d.Type().IsRegular() {
			return nil
		}
		key, reason := c.classify(filepath.Dir(rel), d.Name())
		if reason != "" {
			drift = true
			o.emit(FileFinding{Path: rel, Reason: reason})
			return nil
		}
		required := c.ContentTypes[key].Requires
		if required == nil {
			return nil
		}
		data, err := o.Files.ReadFile(path)
		if err != nil {
			return err
		}
		for _, issue := range required.check(rel, data) {
			drift = true
			o.emit(issue)
		}
		return nil
	})
	return drift, err
}
