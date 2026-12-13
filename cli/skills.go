package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/itzcull/spaces/internal/resource"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/itzcull/spaces/internal/git"
)

var revision = regexp.MustCompile("^[a-f0-9]{40}$")

const skillRoot = ".agents/skills/"

func protected(name string) bool {
	switch name {
	case "spaces-cli", "spaces-migrations", "spaces-decisions":
		return true
	}
	return false
}
func (c *config) sources() (map[string]skill, error) {
	all := map[string]skill{}
	for _, k := range []string{"spaces-cli", "spaces-migrations", "spaces-decisions"} {
		all[k] = skill{Source: "builtin:" + k}
	}
	all["spaces-decisions"] = skill{Source: c.Conventions.Decisions.Skill}
	for k, s := range c.Skills {
		if protected(k) || !namePattern.MatchString(k) {
			return nil, fmt.Errorf("reserved or invalid skill name: %s", k)
		}
		all[k] = s
	}
	names := map[skill]string{}
	for _, k := range sortedKeys(all) {
		s := all[k]
		if other, ok := names[s]; ok {
			return nil, fmt.Errorf("skills %s and %s use the same source", other, k)
		}
		names[s] = k
		local := strings.TrimPrefix(s.Source, "./")
		switch {
		case s.Source == "builtin:"+k && protected(k):
		case remoteOK(s.Source) && revision.MatchString(s.Ref) && (s.Path == "" || resource.SafePath(s.Path)):
		case strings.HasPrefix(s.Source, "./") && resource.SafePath(local) && !containsPath(".agents", resource.PathKey(local)) && s.Ref == "" && s.Path == "":
		default:
			return nil, fmt.Errorf("invalid source or missing Git pin for skill %s", k)
		}
	}
	return all, nil
}

func readBundle(tree fs.FS) (map[string]string, error) {
	files := map[string]string{}
	err := fs.WalkDir(tree, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if !resource.SafePath(p) || e.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("unsafe skill path %s", p)
		}
		if e.IsDir() {
			return nil
		}
		if !e.Type().IsRegular() {
			return fmt.Errorf("invalid asset %s", p)
		}
		b, err := fs.ReadFile(tree, p)
		if err != nil {
			return err
		}
		files[p] = string(b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(files["SKILL.md"]) == "" {
		return nil, fmt.Errorf("missing or empty SKILL.md")
	}
	return files, nil
}

func (s skill) local(root string, bundles fs.FS) (map[string]string, error) {
	if strings.HasPrefix(s.Source, "builtin:") {
		tree, err := fs.Sub(bundles, "skills/"+strings.TrimPrefix(s.Source, "builtin:"))
		if err != nil {
			return nil, err
		}
		return readBundle(tree)
	}
	path := strings.TrimPrefix(s.Source, "./")
	info, err := checked(root, path)
	if err != nil || info == nil || !info.IsDir() {
		return nil, fmt.Errorf("invalid local skill directory: %s", path)
	}
	return readBundle(os.DirFS(filepath.Join(root, path)))
}

func (s *skill) fetch() (files map[string]string, err error) {
	dir, err := os.MkdirTemp("", "spaces-skill-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, os.RemoveAll(dir))
	}()
	if _, err = git.Run(dir, "clone", "--bare", "--", s.Source, "."); err != nil {
		return nil, err
	}
	pin, err := git.Run(dir, "rev-parse", "--verify", "--end-of-options", s.Ref+"^{commit}")
	if err != nil {
		return nil, err
	}
	s.Ref = pin
	tree := pin
	if s.Path != "" {
		tree += ":" + s.Path
	}
	list, err := git.Run(dir, "ls-tree", "-rz", tree)
	if err != nil {
		return nil, err
	}
	files = map[string]string{}
	for _, entry := range strings.Split(list, "\x00") {
		if entry == "" {
			continue
		}
		meta, path, _ := strings.Cut(entry, "\t")
		parts := strings.Fields(meta)
		if !resource.SafePath(path) || len(parts) != 3 || parts[1] != "blob" || parts[0] == "120000" {
			return nil, fmt.Errorf("invalid Git skill asset %q", path)
		}
		body, err := git.Run(dir, "cat-file", "blob", parts[2])
		if err != nil {
			return nil, err
		}
		size, err := git.Run(dir, "cat-file", "-s", parts[2])
		if err != nil {
			return nil, err
		}
		if fmt.Sprint(len(body)) != size {
			body += "\n"
		}
		files[path] = body
	}
	if strings.TrimSpace(files["SKILL.md"]) == "" {
		return nil, fmt.Errorf("missing SKILL.md in Git skill")
	}
	return files, nil
}

func (o options) editDeclaration(m manifest, section, name string, value any) error {
	if m.Source == "" {
		return fmt.Errorf("edit the host declaration instead")
	}
	b, err := os.ReadFile(m.Source)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err = decode(b, &fields); err != nil {
		return err
	}
	entries := map[string]json.RawMessage{}
	if fields[section] != nil {
		if err = json.Unmarshal(fields[section], &entries); err != nil {
			return err
		}
	}
	existing, ok := entries[name]
	if value == nil {
		if !ok {
			return fmt.Errorf("unknown %s entry: %s; use %s list to see registered names", section, name, strings.TrimSuffix(section, "s"))
		}
		delete(entries, name)
	} else {
		if ok {
			if jsonEqual(existing, pretty(value)) {
				return nil
			}
			return fmt.Errorf("conflicting %s entry: %s; review the existing declaration, then edit it or remove and re-add the entry", section, name)
		}
		entries[name] = pretty(value)
	}
	fields[section] = pretty(entries)
	next := pretty(fields)
	if _, err := resolveConfig(next); err != nil {
		return err
	}
	info, err := os.Lstat(m.Source)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("cannot edit %s", m.Source)
	}
	if err = replace(m.Source, next, info.Mode().Perm()); err != nil {
		return err
	}
	line := "declared " + name
	if value == nil {
		line = "unmanaged " + name + "; local files remain and may still be discoverable"
	}
	o.data(line)
	return nil
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && string(pretty(x)) == string(pretty(y))
}

func (o options) skillEdit(root string, m manifest) error {
	source := o.args[0]
	if o.command == "skill remove" {
		if protected(source) {
			return fmt.Errorf("cannot remove built-in %s; only spaces-decisions can be replaced through conventions.decisions.skill", source)
		}
		return o.editDeclaration(m, "skills", source, nil)
	}
	s := skill{Source: source, Ref: o.ref, Path: o.skillPath}
	if !strings.HasPrefix(source, "./") && !remoteOK(source) {
		return fmt.Errorf("use ./path or a credential-free Git URL")
	}
	name := remoteName(source)
	if s.Path != "" {
		if !remoteOK(source) || !resource.SafePath(s.Path) {
			return fmt.Errorf("--path requires a safe relative directory in a Git source")
		}
		name = filepath.Base(s.Path)
	}
	if protected(name) || !namePattern.MatchString(name) {
		return fmt.Errorf("invalid or protected name %s", name)
	}
	var err error
	if remoteOK(source) {
		if o.ref == "" {
			return fmt.Errorf("skills from Git require --ref")
		}
		_, err = s.fetch()
	} else {
		if !strings.HasPrefix(source, "./") || !resource.SafePath(source[2:]) || containsPath(".agents", resource.PathKey(source[2:])) {
			return fmt.Errorf("use ./path or a Git URL")
		}
		_, err = s.local(root, o.Bundles)
		if err != nil {
			return fmt.Errorf("%s: %w", source, err)
		}
	}
	if err != nil {
		return err
	}
	return o.editDeclaration(m, "skills", name, s)
}

func (s *state) installedSkill(root, prefix string) (map[string]string, string, []change) {
	files := map[string]string{}
	var changes []change
	status := "installed"
	for _, path := range sortedKeys(s.Files) {
		rel, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		info, err := checked(root, path)
		if err == nil && info == nil {
			changes = append(changes, change{path: path, status: "skill-missing"})
			if status == "installed" {
				status = "missing"
			}
			continue
		}
		if err == nil && info.Mode().IsRegular() {
			b, e := os.ReadFile(filepath.Join(root, path))
			if e == nil && resource.Digest(b) == s.Files[path] {
				files[rel] = string(b)
				continue
			}
		}
		changes = append(changes, change{path: path, status: "conflict"})
		status = "modified"
	}
	if len(changes) > 0 {
		return nil, status, changes
	}
	if files["SKILL.md"] == "" {
		if info, err := checked(root, prefix+"SKILL.md"); err == nil && info != nil && info.Mode().IsRegular() {
			return nil, "unverified", nil
		}
		return nil, "missing", nil
	}
	return files, status, nil
}

func (o options) prepareSkills(root string, m *manifest, s *state) error {
	sources, err := m.Config.sources()
	if err != nil {
		return err
	}
	if s.Pins == nil {
		s.Pins = map[string]string{}
	}
	for name := range s.Pins {
		if _, ok := sources[name]; !ok {
			delete(s.Pins, name)
		}
	}
	for _, name := range sortedKeys(sources) {
		source := sources[name]
		prefix := skillRoot + name + "/"
		status := "installed"
		var files map[string]string
		if source.Ref != "" {
			pin := resource.Digest(pretty(source))
			var changes []change
			files, status, changes = s.installedSkill(root, prefix)
			if status == "installed" && s.Pins[name] != pin {
				status = "pending"
				files = nil
			}
			if status != "installed" {
				switch {
				case o.command == "skill list":
				case o.command == "doctor" && !gitAvailable():
					return fmt.Errorf("install Git to verify skill %s", name)
				case !o.directoriesOnly && (o.preflight || o.command == "sync" || o.command == "init" || o.command == "skill sync"):
					files, err = source.fetch()
					if err != nil {
						return fail(skillFetch, "cannot fetch skill %s at %s: %w", name, source.Ref, err)
					}
					s.Pins[name] = pin
				default:
					if len(changes) == 0 {
						changes = []change{{status: "skill-" + status, path: prefix}}
					}
					m.PendingSkills = append(m.PendingSkills, changes...)
				}
			}
		} else {
			files, err = source.local(root, o.Bundles)
			delete(s.Pins, name)
		}
		if err != nil {
			return fmt.Errorf("skill %s: %w", name, err)
		}
		for _, p := range sortedKeys(files) {
			text := files[p]
			path := prefix + p
			m.Files[path] = text
			if o.command == "skill list" && source.Ref == "" {
				info, e := checked(root, path)
				if e != nil || info != nil && !info.Mode().IsRegular() {
					status = "conflict"
					continue
				}
				if info == nil {
					if status == "installed" {
						status = "missing"
					}
					continue
				}
				b, e := os.ReadFile(filepath.Join(root, path))
				if (e != nil || string(b) != text) && status != "conflict" {
					status = "modified"
				}
			}
		}
		if files != nil && !o.directoriesOnly && (o.command == "sync" || o.command == "skill sync" || o.command == "plan") {
			for _, path := range sortedKeys(s.Files) {
				rel, owned := strings.CutPrefix(path, prefix)
				if _, wanted := files[rel]; !owned || wanted {
					continue
				}
				if info, e := checked(root, path); e == nil && info != nil {
					o.emit(map[string]string{"path": path, "status": "retained"}, "retained "+path+" (not in the selected skill; review manually)")
				}
			}
		}
		if o.command == "skill list" {
			o.emit(map[string]string{"name": name, "source": source.Source, "ref": source.Ref, "path": source.Path, "status": status}, name+" "+source.Source+" "+source.Ref+" "+status)
		}
	}
	return m.validate()
}
