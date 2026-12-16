package app

import (
	"bytes"
	"fmt"
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/itzcull/spaces/internal/resource"
	"golang.org/x/text/unicode/norm"
)

const versionsDir = ".spaces/migrations"

type operation struct {
	Type     string `json:"type"`
	Resource string `json:"resource"`
	From     string `json:"from"`
	To       string `json:"to"`
}
type transition struct {
	Version    int               `json:"version"`
	Name       string            `json:"name"`
	Before     map[string]string `json:"before"`
	After      map[string]string `json:"after"`
	Operations []operation       `json:"operations"`
	Draft      bool              `json:"draft,omitempty"`
}

var separator = regexp.MustCompile(`[^\pL\pN\pM]+`)

func slug(title string) string {
	return strings.Trim(separator.ReplaceAllString(strings.ToLower(norm.NFC.String(title)), "-"), "-")
}

func (t transition) filename() string { return fmt.Sprintf("%03d-%s.json", t.Version, slug(t.Name)) }

func (t transition) carried(key string) bool {
	from, to := t.Before[key], t.After[key]
	for parent, base := range t.Before {
		if suffix, ok := strings.CutPrefix(from, base+"/"); ok && t.After[parent] != "" && t.After[parent] != base && to == t.After[parent]+"/"+suffix {
			return true
		}
	}
	return false
}

func (t transition) validate(previous map[string]string) error {
	if slug(t.Name) == "" || t.Version < 1 {
		return fmt.Errorf("invalid migration name or number")
	}
	for _, layout := range []map[string]string{t.Before, t.After} {
		if err := validateLayout(layout); err != nil {
			return fmt.Errorf("invalid migration layout v%d", t.Version)
		}
	}
	for key, path := range previous {
		if from, ok := t.Before[key]; ok && from != path {
			return fmt.Errorf("broken transition at %s", key)
		}
	}
	if t.Draft {
		return nil
	}
	if len(t.Operations) == 0 {
		return fmt.Errorf("no operations in v%d", t.Version)
	}
	seen := map[string]bool{}
	for _, op := range t.Operations {
		if op.From == "." || op.To == "." || op.Type != "move" || seen[op.Resource] || t.carried(op.Resource) || t.Before[op.Resource] != op.From || t.After[op.Resource] != op.To || op.From == "" || op.To == "" || op.From == op.To {
			return fmt.Errorf("invalid move for %s in v%d", op.Resource, t.Version)
		}
		seen[op.Resource] = true
		for key, old := range t.Before {
			if old == t.After[key] && strings.HasPrefix(op.To, old+"/") {
				continue
			}
			if strings.HasPrefix(resource.PathKey(old), resource.PathKey(op.From)+"/") && !t.carried(key) {
				return fmt.Errorf("move %s must preserve nested folder %s", op.Resource, key)
			}
			a, b := resource.PathKey(old), resource.PathKey(op.To)
			if containsPath(a, b) || containsPath(b, a) {
				return fmt.Errorf("overlapping move: %s and %s", old, op.To)
			}
		}
		for key, target := range t.After {
			if strings.HasPrefix(resource.PathKey(target), resource.PathKey(op.To)+"/") && t.Before[key] != "" && !t.carried(key) {
				return fmt.Errorf("overlapping move destinations: %s and %s", op.To, target)
			}
			if target == t.Before[key] && strings.HasPrefix(op.From, target+"/") {
				continue
			}
			a, b := resource.PathKey(target), resource.PathKey(op.From)
			if containsPath(a, b) || containsPath(b, a) {
				return fmt.Errorf("overlapping move: %s and %s", op.From, target)
			}
		}
	}
	for key, from := range t.Before {
		if to := t.After[key]; to != "" && to != from && !seen[key] && !t.carried(key) {
			return fmt.Errorf("missing move for %s", key)
		}
	}
	return nil
}

func (m *manifest) loadTransitions(store DocumentReader, root string) error {
	info, err := store.Checked(root, versionsDir)
	if err != nil || info == nil {
		return err
	}
	files, err := store.ReadDir(filepath.Join(root, versionsDir))
	if err != nil {
		return err
	}
	var versions []transition
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		if !file.Type().IsRegular() {
			return fmt.Errorf("unsafe migration: %s", file.Name())
		}
		b, err := store.ReadFile(filepath.Join(root, versionsDir, file.Name()))
		if err != nil {
			return err
		}
		var t transition
		if err := decode(b, &t); err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
		if t.filename() != file.Name() {
			return fmt.Errorf("incorrect migration filename %s", file.Name())
		}
		versions = append(versions, t)
	}
	slices.SortFunc(versions, func(a, b transition) int { return a.Version - b.Version })
	var previous map[string]string
	for i, t := range versions {
		if t.Version != i+1 || t.Draft && i != len(versions)-1 {
			return fmt.Errorf("missing, duplicate or unfinished migration v%d", i+1)
		}
		if err := t.validate(previous); err != nil {
			return err
		}
		m.addTransition(t)
		previous = t.After
	}
	if previous != nil && !m.draft() {
		// Rebuild the reviewed layout, independent of later optional folders.
		parents := map[string]bool{}
		for _, path := range previous {
			for dir := filepath.Dir(path); dir != "." && !parents[dir]; dir = filepath.Dir(dir) {
				parents[dir] = true
			}
		}
		snapshot, err := baseline(store, root, sortedKeys(parents))
		if err != nil {
			return err
		}
		if snapshot == nil || len(snapshot.paths) != len(previous) || !maps.Equal(previous, snapshot.layout(previous)) {
			return fmt.Errorf("migration target differs from %s; restore the reviewed version and snapshot", snapshotPath)
		}
	}
	return nil
}

func (m *manifest) addTransition(t transition) {
	var moves []move
	for _, op := range t.Operations {
		moves = append(moves, move{From: op.From, To: op.To, Definition: resource.Digest(pretty(t))})
	}
	m.Migrations = append(m.Migrations, moves)
	m.Versions = append(m.Versions, t)
}

// The first reviewed path identifies an instance through later renames.
// Never pair removed and added paths by type, even for a single match.
func (t *transition) bindMoves(moves []string) error {
	sources := map[string]string{}
	for id, path := range t.Before {
		sources[path] = id
	}
	for _, pair := range moves {
		from, to, ok := strings.Cut(pair, "=")
		id := sources[from]
		if !ok || id == "" || t.After[id] != "" || to == "" || t.After[to] != to || t.Before[to] != "" {
			return fmt.Errorf("expected --move FROM=TO from a removed to a new required folder, got %q", pair)
		}
		for key, old := range t.Before {
			if !containsPath(from, old) {
				continue
			}
			dest := to + strings.TrimPrefix(old, from)
			if t.After[dest] != dest || t.After[key] != "" {
				return fmt.Errorf("move %s must preserve nested folder %s", pair, old)
			}
			delete(t.After, dest)
			t.After[key] = dest
		}
		t.Operations = append(t.Operations, operation{"move", id, from, to})
	}
	added, removed := false, false
	for key := range t.Before {
		if t.After[key] == "" {
			// An empty former parent is left on disk, not moved.
			parent := false
			for _, op := range t.Operations {
				if containsPath(t.Before[key], op.From) {
					parent = true
				}
			}
			if !parent {
				removed = true
			}
		}
	}
	for key := range t.After {
		if t.Before[key] == "" {
			added = true
		}
	}
	if added && removed {
		return fmt.Errorf("ambiguous folder change; specify --move FROM=TO for each move")
	}
	return nil
}

func (o execution) generate(root string, m manifest, s *state) error {
	prior, err := s.baseline(o.Files, root, m)
	if err != nil {
		return err
	}
	if prior == nil {
		return fmt.Errorf("missing %s; establish a reviewed baseline first", snapshotPath)
	}
	if slug(o.Argument) == "" {
		return fmt.Errorf("provide a migration name")
	}
	var previous map[string]string
	if len(m.Versions) > 0 {
		previous = m.Versions[len(m.Versions)-1].After
	}
	t := transition{Version: len(m.Versions) + 1, Name: o.Argument, Before: prior.layout(previous), After: m.Config.layout(previous), Operations: []operation{}, Draft: o.Command == "migration create"}
	if !t.Draft {
		if err := t.bindMoves(o.Moves); err != nil {
			return err
		}
		if len(t.Operations) == 0 {
			return nil
		}
	}
	if err := t.validate(previous); err != nil {
		return err
	}
	if !t.Draft {
		// A proposal must pass the same checks as a plan before it can replace the baseline.
		m.addTransition(t)
		if err := o.protectChildren(root, m); err != nil {
			return err
		}
		pending, err := s.pendingVersions(o.Layouts, root, m)
		if err != nil {
			return fmt.Errorf("cannot generate migration: %w", err)
		}
		if len(pending) == 0 {
			return &EndpointConflict{t.Operations[0], fmt.Errorf("destination already occupied; restore the source before generating a move")}
		}
	}
	dir := filepath.Join(root, versionsDir)
	if err := o.Files.EnsureDir(dir); err != nil {
		return err
	}
	path := filepath.Join(dir, t.filename())
	if err := o.Files.CreateFile(path, pretty(t)); err != nil {
		return err
	}
	o.out.Changed = true
	if !t.Draft {
		if err := o.Files.Replace(filepath.Join(root, snapshotPath), pretty(m.Config), 0644); err != nil {
			return fmt.Errorf("snapshot not updated; review %s: %w", path, err)
		}
	}
	o.data(path)
	return nil
}

// A directory rename also changes the observed path of each declared
// descendant. Track these paths without issuing a second physical rename.
func (t transition) pathChanges() []operation {
	changes := slices.Clone(t.Operations)
	for key, from := range t.Before {
		if t.carried(key) {
			changes = append(changes, operation{"move", key, from, t.After[key]})
		}
	}
	return changes
}

// Match the entire layout at one version boundary. A later move can consume an earlier destination.
func matchingVersion(versions []transition, current, observed map[string]string, applied int, fresh bool) (int, error) {
	match := -1
	for i := 0; i <= len(versions); i++ {
		if i >= applied && maps.Equal(current, observed) {
			if match != -1 {
				return 0, fmt.Errorf("ambiguous migration state; inspect history")
			}
			match = i
		}
		if i == len(versions) {
			break
		}
		for _, op := range versions[i].pathChanges() {
			if current[op.Resource] != op.From {
				return 0, fmt.Errorf("discontinuous history for %s", op.Resource)
			}
			current[op.Resource] = op.To
		}
	}
	if fresh {
		for key, p := range observed {
			if current[key] != p {
				return 0, fail(MigrationEndpoint, "fresh checkout contains a historical source: %s", p)
			}
		}
		match = len(versions)
	}
	if match < 0 {
		return 0, fail(MigrationEndpoint, "incomplete or ambiguous layout; restore missing paths or use sync --fresh only for a new checkout")
	}
	return match, nil
}

func (s *state) pendingTransitions(store LayoutStore, root string, m manifest, fresh bool) ([][]move, error) {
	current := map[string]string{}
	type endpoint struct {
		op   operation
		path string
	}
	endpoints := map[string]endpoint{}
	for _, t := range m.Versions {
		for _, op := range t.pathChanges() {
			if _, seen := endpoints[resource.PathKey(op.To)]; seen {
				return nil, &EndpointConflict{op, fmt.Errorf("destination repeats an earlier migration path; choose a new path")}
			}
			if _, ok := current[op.Resource]; !ok {
				current[op.Resource] = op.From
			}
			for _, p := range []string{op.From, op.To} {
				if other, ok := endpoints[resource.PathKey(p)]; ok && (other.op.Resource != op.Resource || other.path != p) {
					return nil, fmt.Errorf("ambiguous ownership of %s", p)
				}
				endpoints[resource.PathKey(p)] = endpoint{op, p}
			}
		}
	}
	layout := m.Versions[len(m.Versions)-1].After
	for key, e := range endpoints {
		for _, p := range m.Directories {
			candidate := resource.PathKey(p)
			if key != candidate && containsPath(candidate, key) && p != layout[e.op.Resource] {
				continue
			}
			if key != candidate && containsPath(key, candidate) && layout[e.op.Resource] == e.path {
				continue
			}
			if key != candidate && (containsPath(key, candidate) || containsPath(candidate, key)) || key == candidate && layout[e.op.Resource] != p {
				return nil, &EndpointConflict{e.op, fmt.Errorf("layout %s overlaps historical path %s", p, e.path)}
			}
		}
	}
	observed := map[string]string{}
	for _, e := range endpoints {
		path, key := e.path, e.op.Resource
		info, err := store.Checked(root, path)
		if err != nil {
			return nil, &EndpointConflict{e.op, err}
		}
		if info == nil {
			continue
		}
		if !info.IsDir() {
			return nil, &EndpointConflict{e.op, fmt.Errorf("expected a directory at %s", path)}
		}
		if observed[key] != "" {
			return nil, &EndpointConflict{e.op, fmt.Errorf("conflicting migration endpoints: %s and %s", observed[key], path)}
		}
		observed[key] = path
	}
	match, err := matchingVersion(m.Versions, current, observed, len(s.History), fresh && len(s.History) == 0)
	if err != nil {
		return nil, err
	}
	for i := len(s.History); i < match; i++ {
		s.History = append(s.History, entry{Moves: m.Migrations[i]})
	}
	for _, t := range m.Versions[match:] {
		for _, op := range t.Operations {
			if _, err := store.Fingerprint(filepath.Join(root, observed[op.Resource])); err != nil {
				return nil, &EndpointConflict{op, err}
			}
		}
	}
	return m.Migrations[match:], nil
}

func (o execution) history(root string, m manifest, s *state) error {
	selected := 0
	if o.Command == "migration show" {
		selected, _ = strconv.Atoi(o.Argument)
		if selected < 1 || selected > len(m.Migrations) {
			return fmt.Errorf("unknown migration %s", o.Argument)
		}
	}
	if err := s.verifyHistory(m); err != nil {
		return err
	}
	interrupted := len(s.History) > 0 && s.History[len(s.History)-1].Incomplete
	if !interrupted {
		prefix := m
		if m.draft() {
			prefix.Migrations = m.Migrations[:len(m.Migrations)-1]
			prefix.Versions = m.Versions[:len(m.Versions)-1]
		}
		if _, err := s.pendingVersions(o.Layouts, root, prefix); err != nil {
			return err
		}
	}
	for i, t := range m.Versions {
		if selected != 0 && selected != i+1 {
			continue
		}
		status := "pending"
		undo := false
		var reason string
		if i < len(s.History) {
			h := s.History[i]
			status = "external"
			if len(h.Before) > 0 {
				status = "applied"
				if i == len(s.History)-1 {
					if m.draft() {
						reason = "unfinished migration draft"
					} else if h.Incomplete && len(m.Migrations) > len(s.History) {
						reason = "interrupted version has newer declarations"
					} else if _, err := h.reverseMoves(o.Layouts, root); err != nil {
						reason = err.Error()
					} else {
						undo = true
					}
				}
			}
			if h.Incomplete {
				status = "interrupted"
			}
		}
		if t.Draft {
			status = "draft"
		}
		item := MigrationStatus{Version: i + 1, Name: t.Name, Status: status, Rollback: undo, Reason: reason}
		if selected != 0 {
			item.Transition = t
		}
		o.emit(item)
	}
	return nil
}
func (m manifest) draft() bool { return len(m.Versions) > 0 && m.Versions[len(m.Versions)-1].Draft }

var markdownLink = regexp.MustCompile(`(?:\]\(|^ {0,3}\[[^\]\r\n]+\]:)[ \t]*(<[^>\r\n]+>|(?:\\[()]|[^<()\\\s]|\([^()\s]*\))+)`)

var codeFence = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
var backticks = regexp.MustCompile("`+")

func outsideCode(line []byte, fence *[]byte) bool {
	marker := codeFence.FindSubmatch(line)
	if len(*fence) > 0 {
		if marker != nil && bytes.HasPrefix(marker[1], *fence) && len(bytes.TrimSpace(line[len(marker[0]):])) == 0 {
			*fence = nil
		}
		return false
	}
	if marker != nil {
		*fence = marker[1]
		return false
	}
	return true
}

func insideCode(ticks [][]int, offset int) bool {
	for i := 0; i < len(ticks) && ticks[i][0] < offset; i++ {
		start := ticks[i]
		for j := i + 1; j < len(ticks); j++ {
			end := ticks[j]
			if end[1]-end[0] == start[1]-start[0] {
				if offset < end[0] {
					return true
				}
				i = j
				break
			}
		}
	}
	return false
}

func localLink(destination string) string {
	destination = strings.TrimSuffix(strings.TrimPrefix(destination, "<"), ">")
	if i := strings.IndexAny(destination, "?#"); i >= 0 {
		destination = destination[:i]
	}
	destination = strings.NewReplacer(`\(`, "(", `\)`, ")").Replace(destination)
	path, err := url.PathUnescape(destination)
	if err != nil || filepath.IsAbs(path) || strings.Contains(path, ":") {
		return ""
	}
	return path
}

func (o execution) references(root string, c *config, pending [][]move) error {
	moved := func(path string) string {
		for _, steps := range pending {
			for _, step := range steps {
				if containsPath(resource.PathKey(step.From), resource.PathKey(path)) {
					parts := strings.Split(path, "/")
					path = filepath.Join(append([]string{step.To}, parts[strings.Count(step.From, "/")+1:]...)...)
				}
			}
		}
		return path
	}
	return o.walkSpace(root, c, nil, func(e spaceEntry) error {
		path, rel := e.path, e.rel
		if e.dir || filepath.Ext(path) != ".md" {
			return nil
		}
		b, err := o.Files.ReadFile(path)
		if err != nil {
			return err
		}
		lineNumber := 0
		var fence []byte
		for line := range bytes.SplitSeq(b, []byte("\n")) {
			lineNumber++
			if !outsideCode(line, &fence) {
				continue
			}
			ticks := backticks.FindAllIndex(line, -1)
			for _, match := range markdownLink.FindAllSubmatchIndex(line, -1) {
				if insideCode(ticks, match[0]) {
					continue
				}
				link := localLink(string(line[match[2]:match[3]]))
				if link == "" {
					continue
				}
				target := filepath.Join(filepath.Dir(rel), link)
				if moved(target) != filepath.Join(filepath.Dir(moved(rel)), link) {
					column := utf8.RuneCount(line[:match[2]]) + 1
					o.emit(Reference{rel, target, lineNumber, column})
				}
			}
		}
		return nil
	})
}
