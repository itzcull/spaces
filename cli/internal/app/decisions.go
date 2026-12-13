package app

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/itzcull/spaces/internal/resource"
	"golang.org/x/text/unicode/norm"
)

type Decision struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Title       string `json:"title"`
	Date        string `json:"date"`
	Status      string `json:"status"`
	Supersedes  string `json:"supersedes,omitempty"`
	Replacement string `json:"supersededBy,omitempty"`
	Text        string `json:"text,omitempty"`
	mode        fs.FileMode
}

var header = regexp.MustCompile(`^---\r?\nDecision: ([0-9]+)\r?\nTitle: ([^\r\n]+)\r?\nDate: ([0-9-]+)\r?\nStatus: (Proposed|Accepted|Superseded)\r?\nSupersedes: ([0-9]*)\r?\nSuperseded by: ([0-9]*)\r?\n---\r?\n`)
var datedNote = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])-.+\.md$`)
var numberedMarkdown = regexp.MustCompile(`^([0-9]{3,})-.+\.md$`)
var separator = regexp.MustCompile(`[^\pL\pN\pM]+`)

func slug(title string) string {
	return strings.Trim(separator.ReplaceAllString(strings.ToLower(norm.NFC.String(title)), "-"), "-")
}

func (c *config) decisionTemplate(files ResourceReader, root string, templates Templates) (string, error) {
	source := c.Conventions.Decisions.Template
	if source == "builtin:decision" {
		return templates.Decision, nil
	}
	p := strings.TrimPrefix(source, "./")
	if !resource.SafePath(p) {
		return "", fmt.Errorf("unsafe decision template")
	}
	info, err := files.Checked(root, p)
	if err != nil || info == nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("missing or unsafe decision template: %s", p)
	}
	b, err := files.ReadFile(filepath.Join(root, p))
	if err != nil {
		return "", err
	}
	body := string(b)
	if !strings.Contains(body, "{number}") || !strings.Contains(body, "{title}") {
		return "", fmt.Errorf("template requires {number} and {title}")
	}
	return body, nil
}

func (d Decision) render(body string) string {
	metadata := fmt.Sprintf("---\nDecision: %s\nTitle: %s\nDate: %s\nStatus: %s\nSupersedes: %s\nSuperseded by: %s\n---\n", d.ID, d.Title, d.Date, d.Status, d.Supersedes, d.Replacement)
	if strings.HasPrefix(d.Text, "---\r\n") || d.Text == "" && strings.Contains(body, "\r\n") {
		metadata = strings.ReplaceAll(metadata, "\n", "\r\n")
	}
	return metadata + body
}

func (d Decision) substitutions() *strings.Replacer {
	return strings.NewReplacer("{title}", d.Title, "{number}", d.ID, "{date}", d.Date, "{slug}", slug(d.Title))
}

func decisionPattern(pattern string) (*regexp.Regexp, error) {
	tokens := strings.NewReplacer(
		regexp.QuoteMeta("{number}"), "([0-9]{3,})",
		regexp.QuoteMeta("{slug}"), ".+",
		regexp.QuoteMeta("{date}"), "[0-9]{4}-[0-9]{2}-[0-9]{2}",
	)
	return regexp.Compile("^" + tokens.Replace(regexp.QuoteMeta(pattern)) + "$")
}

func (c *config) decisions(files DocumentReader, root string) (map[int]Decision, error) {
	prior, err := baseline(files, root)
	if err != nil {
		return nil, err
	}
	return c.readDecisions(files, root, c.Layout["decisions"], prior)
}

// A snapshot replacement discards the previous filename pattern. Check both
// interpretations while the records still live at the old location.
func (c *config) validateDecisionChange(files DocumentReader, root string, prior *config) error {
	if prior == nil || prior.Conventions.Decisions == c.Conventions.Decisions {
		return nil
	}
	dir := prior.Layout["decisions"]
	before, err := prior.readDecisions(files, root, dir, nil)
	if err != nil {
		return err
	}
	after, err := c.readDecisions(files, root, dir, nil)
	if err != nil {
		return fail(InvalidDecision, "new filename rules cannot identify existing records; preserve the old rules or review filenames: %w", err)
	}
	for _, id := range sortedKeys(before) {
		if after[id].Path != before[id].Path {
			return fail(InvalidDecision, "new rules would hide or renumber %s; preserve the old rules or add a verified header", before[id].Path)
		}
	}
	_, err = c.readDecisions(files, root, dir, prior)
	return err
}

func (c *config) readDecisions(files DocumentReader, root, dir string, prior *config) (map[int]Decision, error) {
	filename := c.Conventions.Decisions.Filename
	pattern, err := decisionPattern(filename)
	if err != nil {
		return nil, fail(InvalidDecision, "invalid decision filename: %w", err)
	}
	previous := filename
	if prior != nil {
		previous = prior.Conventions.Decisions.Filename
	}
	oldPattern, err := decisionPattern(previous)
	if err != nil {
		return nil, err
	}
	records := map[int]Decision{}
	info, err := files.Checked(root, dir)
	if err != nil || info == nil {
		return records, err
	}
	entries, err := files.ReadDir(filepath.Join(root, dir))
	if err != nil {
		return nil, err
	}
	for _, item := range entries {
		if !strings.HasSuffix(item.Name(), ".md") || item.IsDir() {
			continue
		}
		p := filepath.Join(dir, item.Name())
		if prior != nil && prior.Conventions.Decisions.Template != c.Conventions.Decisions.Template && resource.PathKey("./"+p) == resource.PathKey(prior.Conventions.Decisions.Template) {
			return nil, fail(InvalidDecision, "move retired template %s outside the decision directory", p)
		}
		if resource.PathKey("./"+p) == resource.PathKey(c.Conventions.Decisions.Template) {
			continue
		}
		info, err := files.Checked(root, p)
		if err != nil || info == nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unsafe decision: %s", p)
		}
		data, err := files.ReadFile(filepath.Join(root, p))
		if err != nil {
			return nil, err
		}
		text := string(data)
		match := pattern.FindStringSubmatch(item.Name())
		if match == nil {
			match = numberedMarkdown.FindStringSubmatch(item.Name())
		}
		fields := header.FindStringSubmatch(text)
		d := Decision{Path: p, Text: text, mode: info.Mode().Perm()}
		if fields != nil {
			d.ID, d.Title, d.Date, d.Status, d.Supersedes, d.Replacement = fields[1], fields[2], fields[3], fields[4], fields[5], fields[6]
			if match != nil && match[1] != d.ID && d.substitutions().Replace(filename) != item.Name() && d.substitutions().Replace(previous) != item.Name() && !strings.HasPrefix(item.Name(), d.Date+"-"+d.ID+"-") {
				return nil, fail(InvalidDecision, "decision %s disagrees with filename: %s", d.ID, p)
			}
		} else {
			if strings.HasPrefix(text, "---\nDecision:") || strings.HasPrefix(text, "---\r\nDecision:") {
				return nil, fail(InvalidDecision, "invalid decision metadata: %s", p)
			}
			if previous != filename {
				old := oldPattern.FindStringSubmatch(item.Name())
				if old == nil {
					old = numberedMarkdown.FindStringSubmatch(item.Name())
				}
				if old != nil && old[1] != "000" && (match == nil || old[1] != match[1]) {
					return nil, fail(InvalidDecision, "filename change would hide or renumber decision %s at %s; restore the prior convention or add a decision header", old[1], p)
				}
			}
			if match == nil {
				continue
			}
			if datedNote.MatchString(item.Name()) && match[1] == item.Name()[:4] {
				return nil, fail(InvalidDecision, "ambiguous dated note: %s; move it outside decisions or confirm its ID with a decision header", p)
			}
			d.ID, d.Title, d.Status = match[1], item.Name(), "Legacy"
		}
		n, err := strconv.Atoi(d.ID)
		if err != nil || fields != nil && (n == 0 || d.ID != fmt.Sprintf("%03d", n)) {
			return nil, fail(InvalidDecision, "invalid decision ID: %s", p)
		}
		if n == 0 {
			continue
		}
		if other, ok := records[n]; ok {
			return nil, fail(InvalidDecision, "duplicate decision %d: %s and %s", n, p, other.Path)
		}
		records[n] = d
	}
	return records, nil
}

func verifyDecisionLinks(records map[int]Decision) error {
	visited := map[int]int{}
	for _, n := range sortedKeys(records) {
		for k := n; k != 0; {
			if visited[k] == n {
				return fail(InvalidDecisionLink, "circular replacement: %s", records[k].Path)
			}
			if visited[k] != 0 {
				break
			}
			visited[k] = n
			k, _ = strconv.Atoi(records[k].Replacement)
		}
		d := records[n]
		if (d.Status == "Superseded") != (d.Replacement != "") {
			return fail(InvalidDecisionLink, "status and replacement disagree: %s", d.Path)
		}
		if d.Supersedes != "" {
			id, _ := strconv.Atoi(d.Supersedes)
			prev := records[id]
			if id == n || prev.ID != d.Supersedes || prev.Replacement != d.ID {
				return fail(InvalidDecisionLink, "%s: inconsistent link to earlier decision %s", d.Path, d.Supersedes)
			}
		}
		if d.Replacement != "" {
			id, _ := strconv.Atoi(d.Replacement)
			next := records[id]
			if id == n || next.ID != d.Replacement || next.Supersedes != d.ID {
				return fail(InvalidDecisionLink, "%s: inconsistent link to replacement %s", d.Path, d.Replacement)
			}
		}
	}
	return nil
}

type decisionLink struct {
	Old    string    `json:"old"`
	New    string    `json:"new"`
	Before [2]string `json:"before"`
	After  [2]string `json:"after"`
}

func (l decisionLink) interrupted() error {
	return fail(InvalidDecisionLink, "interrupted decision update; inspect both records, then repeat spaces decision supersede %s --with %s", l.Old, l.New)
}

func (d Decision) linkedText() string {
	return d.render(d.Text[header.FindStringIndex(d.Text)[1]:])
}

// Bind recovery to the exact paths and intended bytes, without storing decision bodies.
func (d Decision) linkDigest(text string) string {
	return resource.Digest([]byte(d.Path + "\x00" + text))
}

func (o execution) decision(root string, c *config, journal *state) error {
	dir := c.Layout["decisions"]
	records, err := c.decisions(o.Files, root)
	if err != nil {
		return err
	}
	if journal != nil && journal.PendingLink == nil {
		if err := verifyDecisionLinks(records); err != nil {
			return err
		}
	}
	ids := sortedKeys(records)
	switch o.Command {
	case "decision list":
		for _, id := range ids {
			d := records[id]
			d.Text = ""
			o.emit(d)
		}
		return nil
	case "decision create":
		title := strings.TrimSpace(o.Argument)
		if strings.ContainsAny(title, "/\\") {
			return fmt.Errorf("decision title contains a slash; use a hyphen instead")
		}
		if slug(title) == "" || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return fmt.Errorf("invalid decision title")
		}
		next := 1
		if len(ids) > 0 {
			next = ids[len(ids)-1] + 1
		}
		if next <= 0 {
			return fmt.Errorf("decision number exhausted")
		}
		body, err := c.decisionTemplate(o.Files, root, o.Templates)
		if err != nil {
			return err
		}
		d := Decision{ID: fmt.Sprintf("%03d", next), Title: title, Date: o.Now().Format(time.DateOnly), Status: "Proposed"}
		render := d.substitutions()
		d.Path = filepath.Join(dir, render.Replace(c.Conventions.Decisions.Filename))
		if _, err := o.Files.Checked(root, d.Path); err != nil {
			return err
		}
		if err := o.Files.EnsureDir(filepath.Join(root, dir)); err != nil {
			return err
		}
		if err := o.Files.CreateFile(filepath.Join(root, d.Path), []byte(d.render(render.Replace(body)))); err != nil {
			return err
		}
		o.emit(d)
		o.out.Data = d
		return nil
	}
	n, err := strconv.Atoi(o.Argument)
	if err != nil {
		return fail(InvalidDecision, "invalid decision number")
	}
	old, ok := records[n]
	if !ok {
		return fail(InvalidDecision, "unknown decision: %s; use decision list to find its ID", o.Argument)
	}
	if o.Command == "decision show" {
		o.data(old)
		return nil
	}
	num, err := strconv.Atoi(o.With)
	if err != nil {
		return fail(InvalidDecision, "invalid replacement number")
	}
	pair, link, err := planLink(records, n, num, journal.PendingLink)
	if err != nil || link == nil {
		return err
	}
	if journal.PendingLink == nil {
		journal.PendingLink = link
		if err := journal.save(); err != nil {
			return err
		}
	}
	for _, d := range pair {
		path := filepath.Join(root, d.Path)
		data, err := o.Files.ReadFile(path)
		if err != nil || string(data) != d.Text {
			return fail(InvalidDecisionLink, "decision changed: %s; %w", d.Path, link.interrupted())
		}
		target := d.linkedText()
		if target == d.Text {
			continue
		}
		if err := o.Files.Replace(path, []byte(target), d.mode); err != nil {
			return fail(InvalidDecisionLink, "%s: %w; %w", d.Path, err, link.interrupted())
		}
		o.out.Changed = true
	}
	journal.PendingLink = nil
	if err := journal.save(); err != nil {
		return fail(InvalidDecisionLink, "%w; %w", err, link.interrupted())
	}
	o.data(link.Old + " superseded by " + link.New)
	return nil
}

func planLink(records map[int]Decision, n, num int, pending *decisionLink) ([2]Decision, *decisionLink, error) {
	old := records[n]
	next, ok := records[num]
	if !ok || num == n {
		return [2]Decision{}, nil, fmt.Errorf("specify a distinct existing decision with --with")
	}
	if old.Status == "Legacy" || next.Status == "Legacy" {
		return [2]Decision{}, nil, fmt.Errorf("preserve legacy decisions; review and add metadata before linking")
	}
	if pending == nil {
		if old.Replacement == next.ID && next.Supersedes == old.ID {
			return [2]Decision{}, nil, nil
		}
		if old.Status == "Superseded" || next.Status == "Superseded" || old.Replacement != "" || next.Supersedes != "" {
			return [2]Decision{}, nil, fail(InvalidDecisionLink, "conflicting or circular replacement")
		}
	} else if pending.Old != old.ID || pending.New != next.ID {
		return [2]Decision{}, nil, pending.interrupted()
	}
	old.Status = "Superseded"
	old.Replacement = next.ID
	next.Supersedes = old.ID
	records[n], records[num] = old, next
	if err := verifyDecisionLinks(records); err != nil {
		return [2]Decision{}, nil, err
	}
	link := decisionLink{Old: old.ID, New: next.ID}
	pair := [2]Decision{old, next}
	for i, d := range pair {
		link.Before[i] = d.linkDigest(d.Text)
		link.After[i] = d.linkDigest(d.linkedText())
		if saved := pending; saved != nil {
			if link.After[i] != saved.After[i] || link.Before[i] != saved.Before[i] && link.Before[i] != saved.After[i] {
				return [2]Decision{}, nil, fail(InvalidDecisionLink, "decision changed during recovery; preserve edits and compare %s to the backup", d.Path)
			}
		}
	}
	return pair, &link, nil
}
