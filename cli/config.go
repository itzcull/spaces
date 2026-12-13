package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Templates struct {
	Maintenance string
	Policy      string
	Decision    string
}

var namePattern = regexp.MustCompile("^[a-z][a-z0-9-]*$")

type legacy struct {
	Templates   []string          `json:"templates"`
	Directories []string          `json:"directories"`
	Files       map[string]string `json:"files"`
	Skills      map[string]string `json:"skills"`
	Policies    map[string]string `json:"policies"`
	Migrations  [][]struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"migrations"`
}

func sortedKeys[K ~int | ~string, T any](m map[K]T) []K { return slices.Sorted(maps.Keys(m)) }

// encoding/json accepts duplicate keys and silently converts null into zero values.
func scanValue(d *json.Decoder, field string, typ reflect.Type, depth int) error {
	if depth > 32 {
		return fmt.Errorf("JSON nesting exceeds schema depth")
	}
	token, err := d.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	switch token {
	case nil:
		return fmt.Errorf("%s: null is not allowed", field)
	case json.Delim('{'), json.Delim('['):
		seen := map[string]bool{}
		for i := 0; d.More(); i++ {
			key := fmt.Sprint(i)
			if token == json.Delim('{') {
				t, e := d.Token()
				if e != nil {
					return e
				}
				key = t.(string)
				if seen[key] {
					return fmt.Errorf("%s: duplicate key %q", field, key)
				}
				seen[key] = true
			}
			var child reflect.Type
			if typ != nil && typ != reflect.TypeFor[json.RawMessage]() {
				switch typ.Kind() {
				case reflect.Map, reflect.Slice:
					child = typ.Elem()
				case reflect.Struct:
					for j := 0; j < typ.NumField(); j++ {
						f := typ.Field(j)
						tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
						if tag == key {
							child = f.Type
							break
						}
					}
					if child == nil {
						return fmt.Errorf("%s: unknown field %q", field, key)
					}
				}
			}
			if err := scanValue(d, field+"."+key, child, depth+1); err != nil {
				return err
			}
		}
		_, err = d.Token()
	}
	return err
}

func decode(data []byte, v any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := scanValue(d, "$", reflect.TypeOf(v).Elem(), 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func safePath(p string) bool {
	if p == "." || !filepath.IsLocal(p) || filepath.Clean(p) != p || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(pathKey(p), "/") {
		switch part {
		case ".git", ".spaces", "space.json":
			return false
		}
	}
	return true
}

func (templates Templates) Resolve(data []byte) (manifest, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return manifest{}, err
	}
	if _, ok := fields["version"]; ok {
		return resolveConfig(data)
	}
	var l legacy
	m := manifest{Files: map[string]string{}}
	if err := decode(data, &l); err != nil {
		return m, err
	}
	for _, version := range l.Migrations {
		var moves []move
		for _, op := range version {
			moves = append(moves, move{From: op.From, To: op.To})
		}
		m.Migrations = append(m.Migrations, moves)
	}
	m.Directories = l.Directories
	if l.Templates == nil {
		l.Templates = []string{"base"}
	}
	for _, t := range l.Templates {
		switch t {
		case "base":
			m.Directories = append(m.Directories, "repos", "scratch")
		case "domain":
			m.Directories = append(m.Directories, "decisions", "documents", "meetings", "domains")
		case "knowledge":
			m.Directories = append(m.Directories, "knowledge/decisions", "knowledge/domain", "knowledge/meetings", "knowledge/journal")
		case "maintenance":
			m.Files[".agents/skills/space-maintenance/SKILL.md"] = templates.Maintenance
			m.Files["policies/space.md"] = templates.Policy
		default:
			return m, fmt.Errorf("unknown template: %s", t)
		}
	}
	slices.Sort(m.Directories)
	m.Directories = slices.Compact(m.Directories)
	for pattern, entries := range map[string]map[string]string{".agents/skills/%s/SKILL.md": l.Skills, "policies/%s.md": l.Policies, "%s": l.Files} {
		for key, text := range entries {
			if pattern != "%s" && !namePattern.MatchString(key) {
				return m, fmt.Errorf("invalid skill or policy name: %s", key)
			}
			path := fmt.Sprintf(pattern, key)
			if existing, ok := m.Files[path]; ok && existing != text {
				return m, fmt.Errorf("multiple owners of %s", path)
			}
			m.Files[path] = text
		}
	}
	return m, m.validate()
}
